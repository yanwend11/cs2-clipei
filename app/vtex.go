// Decodificador puro (somente stdlib) de texturas .vtex_c do Source 2,
// suficiente para exibir o radar panorama/images/overheadmaps/<map>_radar_psd.vtex_c.
//
// Layout (ValveResourceFormat, Texture.cs / Resource.cs):
//   - Header do resource: fileSize u32, headerVersion u16 (=12), version u16,
//     blockOffset u32 (relativo ao próprio campo, em 0x08), blockCount u32.
//     Tabela de blocos em 8+blockOffset; cada entrada tem 12 bytes:
//     tipo FourCC, offset u32 (relativo ao campo offset), size u32.
//   - Bloco DATA: version u16 (=1), flags u16, reflectivity 4×f32,
//     width/height/depth u16, format u8, numMipLevels u8, picmip0Res u32,
//     extraDataOffset u32 (relativo ao próprio campo), extraDataCount u32.
//     Cada extra-data: type u32, offset u32 (relativo ao campo offset), size u32.
//     Tipos: 3=METADATA (u16 ?, nonPow2Width u16, nonPow2Height u16, ...),
//     4=COMPRESSED_MIP_SIZE (u32 método 0=nenhum/1=LZ4/2=Zstd,
//     u32 mipsOffset relativo ao próprio campo, u32 numMips; o array
//     numMips × i32 fica em payload+4+mipsOffset e pode passar do
//     size declarado do extra-data — o VRF atual lê assim, sem
//     validar contra o size; foi isso que quebrou o radar real).
//   - Os pixels NÃO ficam dentro do DATA: começam em DATA.offset+DATA.size
//     (DataOffset no VRF), após todos os blocos do resource. Mips são
//     armazenados do menor para o maior (nível numMipLevels-1 ... 1, 0).
//   - Mip LZ4: bloco LZ4 cru (sem header/frame), tamanho comprimido vindo do
//     COMPRESSED_MIP_SIZE e tamanho descomprimido calculado do formato.
//     Se o tamanho armazenado >= descomprimido, o mip está cru.
package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"math/bits"

	"github.com/klauspost/compress/zstd"
)

// VTexFormat (valores do enum do ValveResourceFormat).
const (
	vtexDXT1        = 1
	vtexDXT5        = 2
	vtexI8          = 3
	vtexRGBA8888    = 4
	vtexJPEGRGBA    = 15
	vtexPNGRGBA     = 16
	vtexJPEGDXT5    = 17
	vtexPNGDXT5     = 18
	vtexBC6H        = 19
	vtexBC7         = 20
	vtexATI2N       = 21 // BC5
	vtexIA88        = 22
	vtexATI1N       = 27 // BC4
	vtexBGRA8888    = 28
	vtexWebPRGBA    = 29
	vtexWebPDXT5    = 30
	extraMetadata   = 3
	extraCompressed = 4
)

// decodeVTex decodifica um .vtex_c inteiro e devolve PNG do maior mip (nível 0),
// já recortado para as dimensões reais (nonPow2) quando houver METADATA.
// decodeVTexPNG é o nome usado pelo radar (radar.go).
func decodeVTexPNG(data []byte) ([]byte, error) {
	png, _, _, err := decodeVTex(data)
	return png, err
}

func decodeVTex(data []byte) (pngBytes []byte, width, height int, err error) {
	dataOff, dataSize, err := findDataBlock(data)
	if err != nil {
		return nil, 0, 0, err
	}
	if dataSize < 40 || dataOff+dataSize > len(data) {
		return nil, 0, 0, fmt.Errorf("vtex: bloco DATA truncado (off=%d size=%d arquivo=%d)", dataOff, dataSize, len(data))
	}
	d := data[dataOff : dataOff+dataSize]
	le := binary.LittleEndian
	if v := le.Uint16(d[0:]); v != 1 {
		return nil, 0, 0, fmt.Errorf("vtex: versão do DATA desconhecida: %d", v)
	}
	// d[2:4]=flags, d[4:20]=reflectivity (ignorados)
	w := int(le.Uint16(d[20:]))
	h := int(le.Uint16(d[22:]))
	depth := int(le.Uint16(d[24:]))
	format := int(d[26])
	numMips := int(d[27])
	// d[28:32]=picmip0Res (ignorado)
	extraOff := int(le.Uint32(d[32:]))
	extraCount := int(le.Uint32(d[36:]))
	if w <= 0 || h <= 0 {
		return nil, 0, 0, fmt.Errorf("vtex: dimensões inválidas %dx%d", w, h)
	}
	if depth < 1 {
		depth = 1
	}
	if numMips < 1 {
		numMips = 1
	}

	nonPow2W, nonPow2H := 0, 0
	var compressedMips []int
	mipMethod := 0 // 0=nenhum, 1=LZ4, 2=Zstd
	if extraCount > 0 {
		table := 32 + extraOff // extraOff é relativo ao campo em d[32]
		for i := 0; i < extraCount; i++ {
			e := table + i*12
			if e < 0 || e+12 > len(d) {
				return nil, 0, 0, fmt.Errorf("vtex: tabela extra-data fora do DATA")
			}
			typ := le.Uint32(d[e:])
			payload := e + 4 + int(le.Uint32(d[e+4:])) // relativo ao campo offset
			size := int(le.Uint32(d[e+8:]))
			if payload < 0 || payload > len(d) || size < 0 {
				return nil, 0, 0, fmt.Errorf("vtex: extra-data %d fora do DATA", typ)
			}
			// O size declarado pode ser menor que o conteúdo real
			// (COMPRESSED_MIP_SIZE: struct de 12 bytes + array depois).
			// Limita ao DATA, não ao size.
			end := payload + size
			if end > len(d) {
				end = len(d)
			}
			p := d[payload:end]
			switch typ {
			case extraMetadata:
				if size >= 6 {
					nw, nh := int(le.Uint16(p[2:])), int(le.Uint16(p[4:]))
					if nw > 0 && nh > 0 && nw <= w && nh <= h && !(nw == 1 && nh == 1 && (w > 4 || h > 4)) {
						nonPow2W, nonPow2H = nw, nh
					}
				}
			case extraCompressed:
				if payload+12 > len(d) {
					return nil, 0, 0, fmt.Errorf("vtex: COMPRESSED_MIP_SIZE curto demais")
				}
				mipMethod = int(le.Uint32(d[payload:]))
				mipsOffset := int(le.Uint32(d[payload+4:]))
				n := int(le.Uint32(d[payload+8:]))
				// Array em payload+4+mipsOffset (mipsOffset relativo
				// ao próprio campo; 8 = logo após o header de 12).
				arrayAt := payload + 4 + mipsOffset
				if mipMethod < 0 || mipMethod > 2 || n < 0 || n > 64 ||
					arrayAt < payload+12 || arrayAt+4*n > len(d) {
					return nil, 0, 0, fmt.Errorf("vtex: COMPRESSED_MIP_SIZE inconsistente (método=%d offset=%d mips=%d size=%d)", mipMethod, mipsOffset, n, size)
				}
				compressedMips = make([]int, n)
				for m := 0; m < n; m++ {
					v := int(int32(le.Uint32(d[arrayAt+4*m:])))
					if v < 0 || v > len(data) {
						return nil, 0, 0, fmt.Errorf("vtex: tamanho de mip comprimido fora da faixa (%d)", v)
					}
					compressedMips[m] = v
				}
			}
		}
	}

	pixels := data[dataOff+dataSize:] // DataOffset do VRF

	// Formatos com imagem embutida: o restante do arquivo é a imagem
	// (o VRF faz ReadBuffer() lendo até o EOF, sem pular mips de forma útil).
	switch format {
	case vtexPNGRGBA, vtexPNGDXT5:
		img := trimPNG(pixels)
		if img == nil {
			return nil, 0, 0, fmt.Errorf("vtex: formato PNG mas sem assinatura PNG após o DATA")
		}
		cfg, err := png.DecodeConfig(bytes.NewReader(img))
		if err != nil {
			return nil, 0, 0, fmt.Errorf("vtex: PNG embutido inválido: %w", err)
		}
		if nonPow2W > 0 && (cfg.Width != nonPow2W || cfg.Height != nonPow2H) {
			return cropPNG(img, nonPow2W, nonPow2H)
		}
		return img, cfg.Width, cfg.Height, nil
	case vtexJPEGRGBA, vtexJPEGDXT5:
		img := trimJPEG(pixels)
		if img == nil {
			return nil, 0, 0, fmt.Errorf("vtex: formato JPEG mas sem assinatura JPEG após o DATA")
		}
		decoded, err := jpeg.Decode(bytes.NewReader(img))
		if err != nil {
			return nil, 0, 0, fmt.Errorf("vtex: JPEG embutido inválido: %w", err)
		}
		return encodePNG(decoded, nonPow2W, nonPow2H)
	case vtexWebPRGBA, vtexWebPDXT5:
		return nil, 0, 0, fmt.Errorf("vtex: formato WEBP (%d) sem decodificador na stdlib", format)
	case vtexBC6H:
		return nil, 0, 0, fmt.Errorf("vtex: BC6H (HDR) não suportado")
	}

	// Pula os mips menores (armazenados primeiro) até o nível 0.
	pos := 0
	for level := numMips - 1; level >= 1; level-- {
		pos += storedMipSize(format, w, h, depth, level, compressedMips)
	}
	rawSize := mipSize(format, w, h, depth, 0)
	if rawSize <= 0 {
		return nil, 0, 0, fmt.Errorf("vtex: formato não suportado: %d", format)
	}
	stored := storedMipSize(format, w, h, depth, 0, compressedMips)
	if pos < 0 || pos+min(stored, rawSize) > len(pixels) {
		return nil, 0, 0, fmt.Errorf("vtex: dados de pixel truncados (pos=%d stored=%d raw=%d disponível=%d)", pos, stored, rawSize, len(pixels))
	}
	mip := pixels[pos:]
	var raw []byte
	if mipMethod != 0 && stored < rawSize {
		if pos+stored > len(pixels) {
			return nil, 0, 0, fmt.Errorf("vtex: mip comprimido truncado")
		}
		switch mipMethod {
		case 1:
			raw, err = lz4BlockDecode(mip[:stored], rawSize)
		case 2:
			raw, err = zstdDecode(mip[:stored], rawSize)
		}
		if err != nil {
			return nil, 0, 0, err
		}
	} else {
		raw = mip[:rawSize]
	}

	rgba, err := decodePixels(format, raw, w, h)
	if err != nil {
		return nil, 0, 0, err
	}
	outW, outH := w, h
	if nonPow2W > 0 {
		outW, outH = nonPow2W, nonPow2H
	}
	img := &image.NRGBA{Pix: rgba, Stride: w * 4, Rect: image.Rect(0, 0, outW, outH)}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, 0, 0, err
	}
	return buf.Bytes(), outW, outH, nil
}

func findDataBlock(data []byte) (off, size int, err error) {
	if len(data) < 16 {
		return 0, 0, fmt.Errorf("vtex: arquivo curto demais (%d bytes)", len(data))
	}
	le := binary.LittleEndian
	// data[0:4]=fileSize (pode ser menor que o arquivo: pixels são "streaming")
	if hv := le.Uint16(data[4:]); hv != 12 {
		return 0, 0, fmt.Errorf("vtex: headerVersion desconhecida: %d (esperado 12)", hv)
	}
	table := 8 + int(le.Uint32(data[8:])) // blockOffset relativo ao campo em 0x08
	count := int(le.Uint32(data[12:]))
	if table < 0 || count < 0 || count > 1024 || table+count*12 > len(data) {
		return 0, 0, fmt.Errorf("vtex: tabela de blocos inválida")
	}
	for i := 0; i < count; i++ {
		e := table + i*12
		if string(data[e:e+4]) == "DATA" {
			off = e + 4 + int(le.Uint32(data[e+4:])) // relativo ao campo offset
			size = int(le.Uint32(data[e+8:]))
			if off < 0 || size < 0 {
				return 0, 0, fmt.Errorf("vtex: bloco DATA com offset/size negativos")
			}
			return off, size, nil
		}
	}
	return 0, 0, fmt.Errorf("vtex: bloco DATA não encontrado")
}

// mipSize: bytes descomprimidos de um nível (fórmula do CalculateBufferSizeForMipLevel do VRF).
func mipSize(format, w, h, depth, level int) int {
	mw, mh, md := w>>level, h>>level, depth>>level
	if md < 1 {
		md = 1
	}
	switch format {
	case vtexDXT1, vtexATI1N:
		return blocks(mw) * blocks(mh) * md * 8
	case vtexDXT5, vtexBC7, vtexATI2N:
		return blocks(mw) * blocks(mh) * md * 16
	case vtexI8:
		return mw * mh * md
	case vtexIA88:
		return mw * mh * md * 2
	case vtexRGBA8888, vtexBGRA8888:
		return mw * mh * md * 4
	}
	return -1
}

func blocks(n int) int {
	if n < 1 {
		n = 1
	}
	return (n + 3) / 4
}

func storedMipSize(format, w, h, depth, level int, compressedMips []int) int {
	raw := mipSize(format, w, h, depth, level)
	if level < len(compressedMips) && compressedMips[level] >= 0 {
		// Como o SkipMipmaps do VRF: mip "comprimido" maior ou igual
		// ao cru está armazenado cru, no tamanho cru.
		if raw > 0 && compressedMips[level] > raw {
			return raw
		}
		return compressedMips[level]
	}
	if raw > 0 {
		return raw
	}
	return 0
}

func decodePixels(format int, raw []byte, w, h int) ([]byte, error) {
	out := make([]byte, w*h*4)
	switch format {
	case vtexRGBA8888:
		copy(out, raw)
	case vtexBGRA8888:
		for i := 0; i+3 < len(out) && i+3 < len(raw); i += 4 {
			out[i], out[i+1], out[i+2], out[i+3] = raw[i+2], raw[i+1], raw[i], raw[i+3]
		}
	case vtexI8:
		for i := 0; i < w*h && i < len(raw); i++ {
			out[i*4], out[i*4+1], out[i*4+2], out[i*4+3] = raw[i], raw[i], raw[i], 255
		}
	case vtexIA88:
		for i := 0; i < w*h && 2*i+1 < len(raw); i++ {
			out[i*4], out[i*4+1], out[i*4+2], out[i*4+3] = raw[2*i], raw[2*i], raw[2*i], raw[2*i+1]
		}
	case vtexDXT1, vtexDXT5, vtexBC7, vtexATI1N, vtexATI2N:
		blockBytes := 16
		if format == vtexDXT1 || format == vtexATI1N {
			blockBytes = 8
		}
		var px [64]byte
		for by := 0; by < blocks(h); by++ {
			for bx := 0; bx < blocks(w); bx++ {
				at := (by*blocks(w) + bx) * blockBytes
				if at+blockBytes > len(raw) {
					return nil, fmt.Errorf("vtex: bloco comprimido truncado")
				}
				blk := raw[at : at+blockBytes]
				switch format {
				case vtexDXT1:
					decodeDXTColorBlock(blk, false, &px)
				case vtexDXT5:
					decodeDXTColorBlock(blk[8:], true, &px)
					decodeAlphaBlock(blk, &px, 3)
				case vtexATI1N: // BC4: um canal
					for i := range px {
						px[i] = 0
					}
					decodeAlphaBlock(blk, &px, 0)
					for i := 0; i < 16; i++ {
						px[i*4+3] = 255
					}
				case vtexATI2N: // BC5: dois canais
					for i := range px {
						px[i] = 0
					}
					decodeAlphaBlock(blk, &px, 0)
					decodeAlphaBlock(blk[8:], &px, 1)
					for i := 0; i < 16; i++ {
						px[i*4+3] = 255
					}
				case vtexBC7:
					decodeBC7Block(blk, &px)
				}
				for ty := 0; ty < 4; ty++ {
					for tx := 0; tx < 4; tx++ {
						x, y := bx*4+tx, by*4+ty
						if x < w && y < h {
							copy(out[(y*w+x)*4:], px[(ty*4+tx)*4:(ty*4+tx)*4+4])
						}
					}
				}
			}
		}
	default:
		return nil, fmt.Errorf("vtex: formato não suportado: %d", format)
	}
	return out, nil
}

// --- DXT1/DXT5 (BC1/BC3) ---

func expand565(c uint16) (r, g, b int) {
	r5, g6, b5 := int(c>>11)&31, int(c>>5)&63, int(c)&31
	return (r5 << 3) | (r5 >> 2), (g6 << 2) | (g6 >> 4), (b5 << 3) | (b5 >> 2)
}

func decodeDXTColorBlock(blk []byte, fourColor bool, px *[64]byte) {
	le := binary.LittleEndian
	c0, c1 := le.Uint16(blk), le.Uint16(blk[2:])
	var pal [4][4]byte
	r0, g0, b0 := expand565(c0)
	r1, g1, b1 := expand565(c1)
	pal[0] = [4]byte{byte(r0), byte(g0), byte(b0), 255}
	pal[1] = [4]byte{byte(r1), byte(g1), byte(b1), 255}
	if fourColor || c0 > c1 {
		pal[2] = [4]byte{byte((2*r0 + r1 + 1) / 3), byte((2*g0 + g1 + 1) / 3), byte((2*b0 + b1 + 1) / 3), 255}
		pal[3] = [4]byte{byte((r0 + 2*r1 + 1) / 3), byte((g0 + 2*g1 + 1) / 3), byte((b0 + 2*b1 + 1) / 3), 255}
	} else {
		pal[2] = [4]byte{byte((r0 + r1 + 1) / 2), byte((g0 + g1 + 1) / 2), byte((b0 + b1 + 1) / 2), 255}
		pal[3] = [4]byte{0, 0, 0, 0}
	}
	for i := 0; i < 16; i++ {
		idx := (blk[4+i/4] >> (2 * (i % 4))) & 3
		copy(px[i*4:], pal[idx][:])
	}
}

// Bloco alfa do DXT5/BC4/BC5: 2 endpoints + 16 índices de 3 bits.
func decodeAlphaBlock(blk []byte, px *[64]byte, channel int) {
	a0, a1 := int(blk[0]), int(blk[1])
	var pal [8]byte
	pal[0], pal[1] = byte(a0), byte(a1)
	if a0 > a1 {
		for k := 1; k <= 6; k++ {
			pal[k+1] = byte(((7-k)*a0 + k*a1 + 3) / 7)
		}
	} else {
		for k := 1; k <= 4; k++ {
			pal[k+1] = byte(((5-k)*a0 + k*a1 + 2) / 5)
		}
		pal[6], pal[7] = 0, 255
	}
	var v uint64
	for j := 0; j < 6; j++ {
		v |= uint64(blk[2+j]) << (8 * j)
	}
	for i := 0; i < 16; i++ {
		px[i*4+channel] = pal[(v>>(3*i))&7]
	}
}

// --- LZ4 block cru (sem frame/header) ---

func lz4BlockDecode(src []byte, dstSize int) ([]byte, error) {
	dst := make([]byte, 0, dstSize)
	i := 0
	for i < len(src) {
		token := src[i]
		i++
		litLen := int(token >> 4)
		if litLen == 15 {
			for {
				if i >= len(src) {
					return nil, fmt.Errorf("vtex: LZ4 truncado (literal length)")
				}
				b := int(src[i])
				i++
				litLen += b
				if b != 255 {
					break
				}
			}
		}
		if i+litLen > len(src) || len(dst)+litLen > dstSize {
			return nil, fmt.Errorf("vtex: LZ4 literal fora dos limites")
		}
		dst = append(dst, src[i:i+litLen]...)
		i += litLen
		if i == len(src) {
			break // última sequência: só literais
		}
		if i+2 > len(src) {
			return nil, fmt.Errorf("vtex: LZ4 truncado (offset)")
		}
		offset := int(binary.LittleEndian.Uint16(src[i:]))
		i += 2
		if offset == 0 || offset > len(dst) {
			return nil, fmt.Errorf("vtex: LZ4 offset inválido %d", offset)
		}
		matchLen := int(token&15) + 4
		if token&15 == 15 {
			for {
				if i >= len(src) {
					return nil, fmt.Errorf("vtex: LZ4 truncado (match length)")
				}
				b := int(src[i])
				i++
				matchLen += b
				if b != 255 {
					break
				}
			}
		}
		if len(dst)+matchLen > dstSize {
			return nil, fmt.Errorf("vtex: LZ4 match excede o tamanho esperado")
		}
		start := len(dst) - offset
		for j := 0; j < matchLen; j++ { // cópia byte a byte: overlap é permitido
			dst = append(dst, dst[start+j])
		}
	}
	if len(dst) != dstSize {
		return nil, fmt.Errorf("vtex: LZ4 produziu %d bytes, esperado %d", len(dst), dstSize)
	}
	return dst, nil
}

// --- PNG/JPEG embutidos ---

var pngMagic = []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}

func trimPNG(b []byte) []byte {
	at := bytes.Index(b, pngMagic)
	if at < 0 {
		return nil
	}
	b = b[at:]
	pos := len(pngMagic)
	for pos+8 <= len(b) {
		n := int(binary.BigEndian.Uint32(b[pos:]))
		typ := string(b[pos+4 : pos+8])
		if n < 0 || pos+12+n > len(b) {
			return b // deixa o png.DecodeConfig reclamar
		}
		pos += 12 + n
		if typ == "IEND" {
			return b[:pos]
		}
	}
	return b
}

func trimJPEG(b []byte) []byte {
	at := bytes.Index(b, []byte{0xFF, 0xD8})
	if at < 0 {
		return nil
	}
	b = b[at:]
	if end := bytes.LastIndex(b, []byte{0xFF, 0xD9}); end >= 0 {
		return b[:end+2]
	}
	return b
}

func cropPNG(img []byte, w, h int) ([]byte, int, int, error) {
	decoded, err := png.Decode(bytes.NewReader(img))
	if err != nil {
		return nil, 0, 0, err
	}
	return encodePNG(decoded, w, h)
}

func encodePNG(img image.Image, cropW, cropH int) ([]byte, int, int, error) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if cropW > 0 && cropW < w {
		w = cropW
	}
	if cropH > 0 && cropH < h {
		h = cropH
	}
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			out.Set(x, y, color.NRGBAModel.Convert(img.At(b.Min.X+x, b.Min.Y+y)))
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, out); err != nil {
		return nil, 0, 0, err
	}
	return buf.Bytes(), w, h, nil
}

// --- BC7 (BPTC), modos 0-7 ---
// Tabelas de partição/âncora da especificação (Khronos DFS §20.1 / D3D11 BC7).
// P2: 1 bit/pixel (subset 0/1). P3: 2 bits/pixel (subset 0/1/2), pixel i nos bits 2i.

var bc7Partition2 = [64]uint16{
	52428, 34952, 61166, 60616, 51328, 65260, 65224, 60544, 51200, 65516, 65152, 59392, 65512, 65280, 65520, 61440,
	63248, 142, 28928, 2254, 140, 29456, 12544, 36046, 2188, 12560, 26214, 13932, 6120, 4080, 29070, 14748,
	43690, 61680, 23130, 13260, 15420, 21930, 38550, 42330, 29646, 5064, 12876, 15324, 27030, 49980, 39270, 1632,
	626, 1252, 20032, 10016, 51510, 37740, 14790, 25500, 37686, 40134, 33150, 59160, 52464, 4044, 30532, 60962,
}

var bc7Partition3 = [64]uint32{
	2858963024, 1784303680, 1515864576, 1414570152, 2779054080, 2694860880, 1431675040, 1515868240,
	2857697280, 2857719040, 2863289600, 2425393296, 2492765332, 2762253476, 2846200912, 705315408,
	2777960512, 172118100, 2779096320, 1436590240, 2829603924, 1785348160, 2762231808, 437912832,
	5285028, 2862977168, 342452500, 1768494080, 2693105056, 2860651540, 1352967248, 1784283648,
	2846195712, 1351655592, 2829094992, 606348324, 11162880, 613566756, 608801316, 1352993360,
	1342874960, 2863285316, 1717960704, 2778768800, 1352683680, 1764256040, 1152035396, 1717986816,
	2856600644, 1420317864, 2508232064, 2526451200, 2824098984, 2157286784, 2853442580, 2526412800,
	2863272980, 2689618080, 2695210400, 2516582400, 1082146944, 2846402984, 2863311428, 709513812,
}

var bc7Anchor2 = [64]uint8{
	15, 15, 15, 15, 15, 15, 15, 15, 15, 15, 15, 15, 15, 15, 15, 15,
	15, 2, 8, 2, 2, 8, 8, 15, 2, 8, 2, 2, 8, 8, 2, 2,
	15, 15, 6, 8, 2, 8, 15, 15, 2, 8, 2, 2, 2, 15, 15, 6,
	6, 2, 6, 8, 15, 15, 2, 2, 15, 15, 15, 15, 15, 2, 2, 15,
}

var bc7Anchor3Second = [64]uint8{
	3, 3, 15, 15, 8, 3, 15, 15, 8, 8, 6, 6, 6, 5, 3, 3,
	3, 3, 8, 15, 3, 3, 6, 10, 5, 8, 8, 6, 8, 5, 15, 15,
	8, 15, 3, 5, 6, 10, 8, 15, 15, 3, 15, 5, 15, 15, 15, 15,
	3, 15, 5, 5, 5, 8, 5, 10, 5, 10, 8, 13, 15, 12, 3, 3,
}

var bc7Anchor3Third = [64]uint8{
	15, 8, 8, 3, 15, 15, 3, 8, 15, 15, 15, 15, 15, 15, 15, 8,
	15, 8, 15, 3, 15, 8, 15, 8, 3, 15, 6, 10, 15, 15, 10, 8,
	15, 3, 15, 10, 10, 8, 9, 10, 6, 15, 8, 15, 3, 6, 6, 8,
	15, 3, 15, 15, 15, 15, 15, 15, 15, 15, 15, 15, 3, 15, 15, 8,
}

type bc7Mode struct {
	subsets     int
	partBits    int
	rotBits     int
	indexSelBit int
	colorBits   int
	alphaBits   int
	pBits       int // 0=nenhum, 1=por endpoint, 2=compartilhado por subset
	indexBits   int
	index2Bits  int
}

var bc7Modes = [8]bc7Mode{
	{3, 4, 0, 0, 4, 0, 1, 3, 0}, // 0
	{2, 6, 0, 0, 6, 0, 2, 3, 0}, // 1
	{3, 6, 0, 0, 5, 0, 0, 2, 0}, // 2
	{2, 6, 0, 0, 7, 0, 1, 2, 0}, // 3
	{1, 0, 2, 1, 5, 6, 0, 2, 3}, // 4
	{1, 0, 2, 0, 7, 8, 0, 2, 2}, // 5
	{1, 0, 0, 0, 7, 7, 1, 4, 0}, // 6
	{2, 6, 0, 0, 5, 5, 1, 2, 0}, // 7
}

var bc7Weights = map[int][]int{
	2: {0, 21, 43, 64},
	3: {0, 9, 18, 27, 37, 46, 55, 64},
	4: {0, 4, 9, 13, 17, 21, 26, 30, 34, 38, 43, 47, 51, 55, 60, 64},
}

func decodeBC7Block(blk []byte, px *[64]byte) {
	for i := range px {
		px[i] = 0
	}
	if blk[0] == 0 {
		return // modo reservado: transparente
	}
	mode := bits.TrailingZeros8(blk[0])
	m := bc7Modes[mode]
	pos := mode + 1
	read := func(n int) int {
		v := 0
		for i := 0; i < n; i++ {
			p := pos + i
			v |= int((blk[p/8]>>(p%8))&1) << i
		}
		pos += n
		return v
	}

	part := read(m.partBits)
	rotation := read(m.rotBits)
	indexSelect := read(m.indexSelBit) != 0

	nEP := m.subsets * 2
	var ep [6][4]int
	for ch := 0; ch < 3; ch++ { // endpoints agrupados por canal
		for e := 0; e < nEP; e++ {
			ep[e][ch] = read(m.colorBits)
		}
	}
	if m.alphaBits > 0 {
		for e := 0; e < nEP; e++ {
			ep[e][3] = read(m.alphaBits)
		}
	}

	colorPrec, alphaPrec := m.colorBits, m.alphaBits
	if m.pBits > 0 {
		var pbit [6]int
		if m.pBits == 1 {
			for e := 0; e < nEP; e++ {
				pbit[e] = read(1)
			}
		} else {
			for s := 0; s < m.subsets; s++ {
				p := read(1)
				pbit[2*s], pbit[2*s+1] = p, p
			}
		}
		colorPrec++
		if m.alphaBits > 0 {
			alphaPrec++
		}
		for e := 0; e < nEP; e++ {
			for ch := 0; ch < 3; ch++ {
				ep[e][ch] = (ep[e][ch] << 1) | pbit[e]
			}
			if m.alphaBits > 0 {
				ep[e][3] = (ep[e][3] << 1) | pbit[e]
			}
		}
	}
	expand := func(v, prec int) int {
		return (v << (8 - prec)) | (v >> (2*prec - 8))
	}
	for e := 0; e < nEP; e++ {
		for ch := 0; ch < 3; ch++ {
			ep[e][ch] = expand(ep[e][ch], colorPrec)
		}
		if m.alphaBits > 0 {
			ep[e][3] = expand(ep[e][3], alphaPrec)
		} else {
			ep[e][3] = 255
		}
	}

	subsetOf := func(i int) int {
		switch m.subsets {
		case 2:
			return int((bc7Partition2[part] >> i) & 1)
		case 3:
			return int((bc7Partition3[part] >> (2 * i)) & 3)
		}
		return 0
	}
	anchors := [3]int{0, -1, -1}
	if m.subsets == 2 {
		anchors[1] = int(bc7Anchor2[part])
	} else if m.subsets == 3 {
		anchors[1] = int(bc7Anchor3Second[part])
		anchors[2] = int(bc7Anchor3Third[part])
	}

	// Índices: o pixel âncora de cada subset omite o bit mais significativo (0 implícito).
	var primary, secondary [16]int
	for i := 0; i < 16; i++ {
		n := m.indexBits
		if i == anchors[subsetOf(i)] {
			n--
		}
		primary[i] = read(n)
	}
	if m.index2Bits > 0 {
		for i := 0; i < 16; i++ {
			n := m.index2Bits
			if i == 0 {
				n--
			}
			secondary[i] = read(n)
		}
	}

	interp := func(e0, e1, idx, idxBits int) int {
		w := bc7Weights[idxBits][idx]
		return ((64-w)*e0 + w*e1 + 32) >> 6
	}
	for i := 0; i < 16; i++ {
		s := subsetOf(i)
		e0, e1 := ep[2*s], ep[2*s+1]
		cIdx, cBits, aIdx, aBits := primary[i], m.indexBits, primary[i], m.indexBits
		if m.index2Bits > 0 {
			if indexSelect {
				cIdx, cBits, aIdx, aBits = secondary[i], m.index2Bits, primary[i], m.indexBits
			} else {
				aIdx, aBits = secondary[i], m.index2Bits
			}
		}
		var c [4]int
		for ch := 0; ch < 3; ch++ {
			c[ch] = interp(e0[ch], e1[ch], cIdx, cBits)
		}
		c[3] = interp(e0[3], e1[3], aIdx, aBits)
		if rotation != 0 {
			c[3], c[rotation-1] = c[rotation-1], c[3]
		}
		for ch := 0; ch < 4; ch++ {
			px[i*4+ch] = byte(c[ch])
		}
	}
}

// --- Zstd (método 2 de compressão de mip, builds recentes do CS2) ---

func zstdDecode(src []byte, dstSize int) ([]byte, error) {
	dec, err := zstd.NewReader(bytes.NewReader(src),
		zstd.WithDecoderMaxMemory(uint64(dstSize)+1<<20))
	if err != nil {
		return nil, fmt.Errorf("vtex: Zstd inválido: %w", err)
	}
	defer dec.Close()
	out := make([]byte, 0, dstSize)
	buf := make([]byte, 64<<10)
	for {
		n, rerr := dec.Read(buf)
		out = append(out, buf[:n]...)
		if len(out) > dstSize {
			return nil, fmt.Errorf("vtex: Zstd produziu mais que %d bytes", dstSize)
		}
		if rerr != nil {
			if rerr == io.EOF {
				break
			}
			return nil, fmt.Errorf("vtex: Zstd: %w", rerr)
		}
	}
	if len(out) != dstSize {
		return nil, fmt.Errorf("vtex: Zstd produziu %d bytes, esperado %d", len(out), dstSize)
	}
	return out, nil
}
