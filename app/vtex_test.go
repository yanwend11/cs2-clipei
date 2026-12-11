package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"

	"github.com/klauspost/compress/zstd"
)

type extra struct {
	typ     uint32
	payload []byte
}

// buildVTex monta um resource mínimo: header + tabela (RERL dummy, DATA) +
// DATA (header vtex + extra-data) + pixels após o DATA.
func buildVTex(format, w, h, numMips int, extras []extra, pixels []byte) []byte {
	le := binary.LittleEndian
	dataSize := 40 + len(extras)*12
	for _, e := range extras {
		dataSize += len(e.payload)
	}
	// header 16 + tabela 2*12=24 -> blocos em 40; RERL 4 bytes; DATA em 44.
	dataOff := 44
	buf := make([]byte, dataOff+dataSize)
	le.PutUint32(buf[0:], uint32(dataOff+dataSize)) // fileSize (sem os pixels)
	le.PutUint16(buf[4:], 12)
	le.PutUint32(buf[8:], 8) // tabela em 8+8=16
	le.PutUint32(buf[12:], 2)
	copy(buf[16:], "RERL")
	le.PutUint32(buf[20:], uint32(40-20)) // relativo ao campo offset
	le.PutUint32(buf[24:], 4)
	copy(buf[28:], "DATA")
	le.PutUint32(buf[32:], uint32(dataOff-32))
	le.PutUint32(buf[36:], uint32(dataSize))

	d := buf[dataOff:]
	le.PutUint16(d[0:], 1)
	le.PutUint16(d[20:], uint16(w))
	le.PutUint16(d[22:], uint16(h))
	le.PutUint16(d[24:], 1)
	d[26] = byte(format)
	d[27] = byte(numMips)
	le.PutUint32(d[32:], 8) // tabela extra em d[40]
	le.PutUint32(d[36:], uint32(len(extras)))
	payloadAt := 40 + len(extras)*12
	for i, e := range extras {
		entry := 40 + i*12
		le.PutUint32(d[entry:], e.typ)
		le.PutUint32(d[entry+4:], uint32(payloadAt-(entry+4)))
		le.PutUint32(d[entry+8:], uint32(len(e.payload)))
		copy(d[payloadAt:], e.payload)
		payloadAt += len(e.payload)
	}
	return append(buf, pixels...)
}

func decodePNG(t *testing.T, b []byte) image.Image {
	t.Helper()
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		t.Fatalf("PNG de saída inválido: %v", err)
	}
	return img
}

func pixel(img image.Image, x, y int) color.NRGBA {
	return color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
}

func TestPNGPassthrough(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	src.SetNRGBA(1, 0, color.NRGBA{10, 20, 30, 40})
	var buf bytes.Buffer
	if err := png.Encode(&buf, src); err != nil {
		t.Fatal(err)
	}
	out, w, h, err := decodeVTex(buildVTex(vtexPNGRGBA, 2, 2, 1, nil, buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if w != 2 || h != 2 || !bytes.Equal(out, buf.Bytes()) {
		t.Fatalf("passthrough falhou: %dx%d igual=%v", w, h, bytes.Equal(out, buf.Bytes()))
	}
}

func TestJPEGToPNG(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, src, nil); err != nil {
		t.Fatal(err)
	}
	out, w, h, err := decodeVTex(buildVTex(vtexJPEGRGBA, 4, 4, 1, nil, buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if w != 4 || h != 4 {
		t.Fatalf("dimensões %dx%d", w, h)
	}
	decodePNG(t, out)
}

func TestRGBAWithSmallerMipFirst(t *testing.T) {
	// mip1 (1x1) primeiro, depois mip0 (2x2).
	pixels := []byte{
		255, 0, 0, 255, // mip1
		0, 255, 0, 255, 0, 0, 255, 255, // mip0 linha 0
		255, 255, 0, 255, 0, 0, 0, 255, // mip0 linha 1
	}
	out, w, h, err := decodeVTex(buildVTex(vtexRGBA8888, 2, 2, 2, nil, pixels))
	if err != nil {
		t.Fatal(err)
	}
	img := decodePNG(t, out)
	if w != 2 || h != 2 || pixel(img, 0, 0) != (color.NRGBA{0, 255, 0, 255}) || pixel(img, 1, 1) != (color.NRGBA{0, 0, 0, 255}) {
		t.Fatalf("mip errado: %v %v", pixel(img, 0, 0), pixel(img, 1, 1))
	}
}

func TestBGRAAndMetadataCrop(t *testing.T) {
	meta := make([]byte, 6)
	binary.LittleEndian.PutUint16(meta[2:], 3)
	binary.LittleEndian.PutUint16(meta[4:], 2)
	pixels := make([]byte, 4*4*4)
	for i := 0; i < 16; i++ { // BGRA = azul 255, verde 0, vermelho 0, alfa 255
		pixels[i*4+0] = 255
		pixels[i*4+3] = 255
	}
	out, w, h, err := decodeVTex(buildVTex(vtexBGRA8888, 4, 4, 1, []extra{{extraMetadata, meta}}, pixels))
	if err != nil {
		t.Fatal(err)
	}
	if w != 3 || h != 2 {
		t.Fatalf("crop falhou: %dx%d", w, h)
	}
	if p := pixel(decodePNG(t, out), 2, 1); p != (color.NRGBA{0, 0, 255, 255}) {
		t.Fatalf("BGRA trocado errado: %v", p)
	}
}

func TestDXT1AndDXT5(t *testing.T) {
	// DXT1: c0=vermelho (0xF800), c1=0, índices 0.
	blk := []byte{0x00, 0xF8, 0x00, 0x00, 0, 0, 0, 0}
	out, _, _, err := decodeVTex(buildVTex(vtexDXT1, 4, 4, 1, nil, blk))
	if err != nil {
		t.Fatal(err)
	}
	if p := pixel(decodePNG(t, out), 3, 3); p != (color.NRGBA{255, 0, 0, 255}) {
		t.Fatalf("DXT1: %v", p)
	}
	// DXT1 transparente: c0<c1, índice 3 em tudo.
	blk = []byte{0x00, 0x00, 0x00, 0xF8, 0xFF, 0xFF, 0xFF, 0xFF}
	out, _, _, err = decodeVTex(buildVTex(vtexDXT1, 4, 4, 1, nil, blk))
	if err != nil {
		t.Fatal(err)
	}
	if p := pixel(decodePNG(t, out), 0, 0); p.A != 0 {
		t.Fatalf("DXT1 transparente: %v", p)
	}
	// DXT5: alfa a0=255 a1=0 índices 1 (segundo endpoint) => alfa 0; cor verde.
	blk5 := make([]byte, 16)
	blk5[0], blk5[1] = 255, 0
	for j := 0; j < 6; j++ {
		blk5[2+j] = 0x49 // 001001001... índices de 3 bits = 1
	}
	blk5[8], blk5[9] = 0xE0, 0x07 // c0 = verde 565 (0x07E0)
	out, _, _, err = decodeVTex(buildVTex(vtexDXT5, 4, 4, 1, nil, blk5))
	if err != nil {
		t.Fatal(err)
	}
	if p := pixel(decodePNG(t, out), 0, 0); p.G != 255 || p.A != 0 {
		t.Fatalf("DXT5: %v", p)
	}
}

// bitWriter LSB-first para montar blocos BC7 de teste.
type bitWriter struct {
	buf []byte
	pos int
}

func (bw *bitWriter) write(v, n int) {
	for i := 0; i < n; i++ {
		p := bw.pos + i
		for p/8 >= len(bw.buf) {
			bw.buf = append(bw.buf, 0)
		}
		if (v>>i)&1 == 1 {
			bw.buf[p/8] |= 1 << (p % 8)
		}
	}
	bw.pos += n
}

func TestBC7Mode6Solid(t *testing.T) {
	// Modo 6: 1 subset, cor 7 bits, alfa 7 bits, p-bit por endpoint, índice 4 bits.
	bw := &bitWriter{}
	bw.write(1<<6, 7) // modo: seis zeros + um
	// Endpoints agrupados por canal: R0,R1,G0,G1,B0,B1,A0,A1 (7 bits cada).
	for _, v := range []int{127, 127, 0, 0, 0, 0, 127, 127} {
		bw.write(v, 7)
	}
	bw.write(1, 1) // p-bit endpoint 0
	bw.write(1, 1) // p-bit endpoint 1
	bw.write(0, 3) // âncora (pixel 0): índice com 3 bits
	for i := 1; i < 16; i++ {
		bw.write(0, 4)
	}
	if bw.pos != 128 {
		t.Fatalf("bloco BC7 modo 6 tem %d bits, esperado 128", bw.pos)
	}
	out, _, _, err := decodeVTex(buildVTex(vtexBC7, 4, 4, 1, nil, bw.buf))
	if err != nil {
		t.Fatal(err)
	}
	img := decodePNG(t, out)
	// (127<<1|1)=255; (0<<1|1)=1 com precisão 8 => 1.
	want := color.NRGBA{255, 1, 1, 255}
	for y := 0; y < 4; y++ {
		for x := 0; x < 4; x++ {
			if p := pixel(img, x, y); p != want {
				t.Fatalf("BC7 modo6 (%d,%d)=%v esperado %v", x, y, p, want)
			}
		}
	}
}

func TestBC7Mode0Partitions(t *testing.T) {
	// Modo 0: 3 subsets, partição 4 bits, cor 4 bits, p-bit/endpoint, índice 3 bits.
	// Partição 0 do P3: subsets por pixel (raster) conhecidos da tabela.
	bw := &bitWriter{}
	bw.write(1, 1) // modo 0
	bw.write(0, 4) // partição 0
	// 6 endpoints × RGB agrupado por canal. Endpoint0 de cada subset:
	// subset0=vermelho, subset1=verde, subset2=azul (4 bits, p-bit 1 => 31 => 255; 0=>1).
	r := []int{15, 15, 0, 0, 0, 0}
	g := []int{0, 0, 15, 15, 0, 0}
	b := []int{0, 0, 0, 0, 15, 15}
	for _, ch := range [][]int{r, g, b} {
		for _, v := range ch {
			bw.write(v, 4)
		}
	}
	for e := 0; e < 6; e++ {
		bw.write(1, 1)
	}
	anchors := map[int]bool{0: true, int(bc7Anchor3Second[0]): true, int(bc7Anchor3Third[0]): true}
	for i := 0; i < 16; i++ {
		if anchors[i] {
			bw.write(0, 2)
		} else {
			bw.write(0, 3)
		}
	}
	if bw.pos != 128 {
		t.Fatalf("bloco BC7 modo 0 tem %d bits, esperado 128", bw.pos)
	}
	out, _, _, err := decodeVTex(buildVTex(vtexBC7, 4, 4, 1, nil, bw.buf))
	if err != nil {
		t.Fatal(err)
	}
	img := decodePNG(t, out)
	// Precisão 5: (15<<1|1)=31 -> 255; (0<<1|1)=1 -> (1<<3)|(1>>2)=8.
	colors := []color.NRGBA{{255, 8, 8, 255}, {8, 255, 8, 255}, {8, 8, 255, 255}}
	for i := 0; i < 16; i++ {
		subset := int((bc7Partition3[0] >> (2 * i)) & 3)
		if p := pixel(img, i%4, i/4); p != colors[subset] {
			t.Fatalf("BC7 modo0 pixel %d subset %d: %v esperado %v", i, subset, p, colors[subset])
		}
	}
	// Pixel 0 é subset 0; âncoras pertencem ao seu subset (valida as tabelas).
	if bc7Partition3[0]&3 != 0 {
		t.Fatal("pixel 0 deveria ser subset 0")
	}
}

func TestBC7TablesConsistent(t *testing.T) {
	// Toda partição: pixel 0 no subset 0, âncoras no subset certo, subsets não vazios,
	// e o layout de bits de cada modo soma exatamente 128.
	for part := 0; part < 64; part++ {
		if bc7Partition2[part]&1 != 0 {
			t.Fatalf("P2[%d] pixel0 != subset0", part)
		}
		if (bc7Partition2[part]>>bc7Anchor2[part])&1 != 1 {
			t.Fatalf("P2[%d] âncora fora do subset 1", part)
		}
		if bc7Partition3[part]&3 != 0 {
			t.Fatalf("P3[%d] pixel0 != subset0", part)
		}
		if (bc7Partition3[part]>>(2*bc7Anchor3Second[part]))&3 != 1 {
			t.Fatalf("P3[%d] âncora 2 fora do subset 1", part)
		}
		if (bc7Partition3[part]>>(2*bc7Anchor3Third[part]))&3 != 2 {
			t.Fatalf("P3[%d] âncora 3 fora do subset 2", part)
		}
		seen := [3]bool{}
		for i := 0; i < 16; i++ {
			seen[(bc7Partition3[part]>>(2*i))&3] = true
		}
		if !seen[0] || !seen[1] || !seen[2] {
			t.Fatalf("P3[%d] com subset vazio: %v", part, seen)
		}
	}
	for mode, m := range bc7Modes {
		total := mode + 1 + m.partBits + m.rotBits + m.indexSelBit
		total += m.subsets * 2 * (3*m.colorBits + m.alphaBits)
		if m.pBits == 1 {
			total += m.subsets * 2
		} else if m.pBits == 2 {
			total += m.subsets
		}
		total += 16*m.indexBits - m.subsets // âncoras omitem 1 bit
		if m.index2Bits > 0 {
			total += 16*m.index2Bits - 1
		}
		if total != 128 {
			t.Fatalf("modo %d soma %d bits, esperado 128", mode, total)
		}
	}
	// Bloco reservado (byte0=0) => transparente.
	var px [64]byte
	decodeBC7Block(make([]byte, 16), &px)
	for _, v := range px {
		if v != 0 {
			t.Fatal("BC7 reservado deveria ser transparente")
		}
	}
}

func TestLZ4CompressedMip(t *testing.T) {
	// RGBA 4x4 todo (10,20,30,255): LZ4 = 4 literais + match offset 4 len 60.
	comp := []byte{0x4F, 10, 20, 30, 255, 4, 0, 60 - 4 - 15} // token lit=4, matchNibble=15
	extraPayload := make([]byte, 12+4)
	le := binary.LittleEndian
	le.PutUint32(extraPayload[0:], 1) // actuallyCompressed
	le.PutUint32(extraPayload[4:], 8)
	le.PutUint32(extraPayload[8:], 1)
	le.PutUint32(extraPayload[12:], uint32(len(comp)))
	out, w, h, err := decodeVTex(buildVTex(vtexRGBA8888, 4, 4, 1,
		[]extra{{extraCompressed, extraPayload}}, comp))
	if err != nil {
		t.Fatal(err)
	}
	if w != 4 || h != 4 {
		t.Fatalf("dimensões %dx%d", w, h)
	}
	if p := pixel(decodePNG(t, out), 3, 3); p != (color.NRGBA{10, 20, 30, 255}) {
		t.Fatalf("LZ4: %v", p)
	}
}

func TestLZ4RawBlockUnit(t *testing.T) {
	// "abcd" + match offset4 len8 + literais finais "XYZ" => "abcdabcdabcdXYZ"
	src := []byte{0x44, 'a', 'b', 'c', 'd', 4, 0, 0x30, 'X', 'Y', 'Z'}
	got, err := lz4BlockDecode(src, 15)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "abcdabcdabcdXYZ" {
		t.Fatalf("LZ4 unit: %q", got)
	}
	if _, err := lz4BlockDecode([]byte{0x10, 'a', 5, 0}, 10); err == nil {
		t.Fatal("LZ4 com offset inválido deveria falhar")
	}
}

func TestErrors(t *testing.T) {
	if _, _, _, err := decodeVTex([]byte{1, 2, 3}); err == nil {
		t.Fatal("arquivo curto deveria falhar")
	}
	if _, _, _, err := decodeVTex(buildVTex(vtexBC6H, 4, 4, 1, nil, make([]byte, 16))); err == nil {
		t.Fatal("BC6H deveria falhar")
	}
	if _, _, _, err := decodeVTex(buildVTex(vtexWebPRGBA, 4, 4, 1, nil, []byte("RIFF....WEBP"))); err == nil {
		t.Fatal("WEBP deveria falhar")
	}
	if _, _, _, err := decodeVTex(buildVTex(vtexRGBA8888, 4, 4, 1, nil, []byte{1, 2})); err == nil {
		t.Fatal("pixel truncado deveria falhar")
	}
}

func TestBC7AllModesSolidWhiteAndRotation(t *testing.T) {
	for mode := 0; mode < 8; mode++ {
		m := bc7Modes[mode]
		bw := &bitWriter{}
		bw.write(1<<mode, mode+1)
		bw.write(0, m.partBits)
		bw.write(0, m.rotBits)
		bw.write(0, m.indexSelBit)
		nEP := m.subsets * 2
		for ch := 0; ch < 3; ch++ {
			for e := 0; e < nEP; e++ {
				bw.write((1<<m.colorBits)-1, m.colorBits)
			}
		}
		if m.alphaBits > 0 {
			for e := 0; e < nEP; e++ {
				bw.write((1<<m.alphaBits)-1, m.alphaBits)
			}
		}
		if m.pBits == 1 {
			for e := 0; e < nEP; e++ {
				bw.write(1, 1)
			}
		} else if m.pBits == 2 {
			for s := 0; s < m.subsets; s++ {
				bw.write(1, 1)
			}
		}
		// Índices zero; âncoras têm 1 bit a menos (subset count = nº de âncoras).
		// Posições exatas das âncoras dependem da partição 0; para índices zero
		// basta escrever o total de bits: 16*indexBits - subsets.
		bw.write(0, 16*m.indexBits-m.subsets)
		if m.index2Bits > 0 {
			bw.write(0, 16*m.index2Bits-1)
		}
		if bw.pos != 128 {
			t.Fatalf("modo %d: %d bits", mode, bw.pos)
		}
		var px [64]byte
		decodeBC7Block(bw.buf, &px)
		for i := 0; i < 16; i++ {
			if px[i*4] != 255 || px[i*4+1] != 255 || px[i*4+2] != 255 || px[i*4+3] != 255 {
				t.Fatalf("modo %d pixel %d: %v", mode, i, px[i*4:i*4+4])
			}
		}
	}
	// Modo 5 com rotação 1 (troca A<->R): endpoints R=max, resto 0
	// => antes (255,0,0,0), depois (0,0,0,255).
	bw := &bitWriter{}
	bw.write(1<<5, 6)
	bw.write(1, 2)                                  // rotação
	for _, v := range []int{127, 127, 0, 0, 0, 0} { // R0,R1,G0,G1,B0,B1 (7 bits)
		bw.write(v, 7)
	}
	bw.write(0, 8) // A0
	bw.write(0, 8) // A1
	bw.write(0, 16*2-1)
	bw.write(0, 16*2-1)
	if bw.pos != 128 {
		t.Fatalf("modo5 rotação: %d bits", bw.pos)
	}
	var px [64]byte
	decodeBC7Block(bw.buf, &px)
	if px[0] != 0 || px[1] != 0 || px[2] != 0 || px[3] != 255 {
		t.Fatalf("modo5 rotação: %v", px[:4])
	}
}

// Regressão do radar real (v0.9.0 no PC do Yan): o size declarado do
// COMPRESSED_MIP_SIZE é só o header de 12 bytes e o array de tamanhos
// vem depois, fora do size. O parser antigo rejeitava com
// "COMPRESSED_MIP_SIZE inconsistente".
func TestCompressedMipSizeDeclaredSizeExcludesArray(t *testing.T) {
	comp := []byte{0x4F, 10, 20, 30, 255, 4, 0, 60 - 4 - 15}
	le := binary.LittleEndian
	// Payload físico: header 12 + array 4, mas buildVTex declara
	// size=len(payload); simulamos o arquivo real truncando o size
	// via payload com padding extra e ajuste manual abaixo.
	payload := make([]byte, 12+4)
	le.PutUint32(payload[0:], 1)
	le.PutUint32(payload[4:], 8)
	le.PutUint32(payload[8:], 1)
	le.PutUint32(payload[12:], uint32(len(comp)))
	data := buildVTex(vtexRGBA8888, 4, 4, 1, []extra{{extraCompressed, payload}}, comp)
	// DATA em 44; tabela extra em 44+40; size do 1º extra em +8.
	le.PutUint32(data[44+40+8:], 12)
	out, _, _, err := decodeVTex(data)
	if err != nil {
		t.Fatal(err)
	}
	if p := pixel(decodePNG(t, out), 3, 3); p != (color.NRGBA{10, 20, 30, 255}) {
		t.Fatalf("size curto: %v", p)
	}
}

// mipsOffset maior que 8 (padding entre header e array) e método Zstd.
func TestCompressedMipZstdWithOffset(t *testing.T) {
	raw := make([]byte, 64*64*4)
	for i := range raw {
		raw[i] = byte(i)
		if i%4 == 3 {
			raw[i] = 255
		}
	}
	enc, err := zstd.NewWriter(nil)
	if err != nil {
		t.Fatal(err)
	}
	comp := enc.EncodeAll(raw, nil)
	enc.Close()
	le := binary.LittleEndian
	payload := make([]byte, 12+8+4) // header + padding 8 + array
	le.PutUint32(payload[0:], 2)    // Zstd
	le.PutUint32(payload[4:], 16)   // array em payload+4+16 = +20
	le.PutUint32(payload[8:], 1)
	le.PutUint32(payload[20:], uint32(len(comp)))
	out, _, _, err := decodeVTex(buildVTex(vtexRGBA8888, 64, 64, 1,
		[]extra{{extraCompressed, payload}}, comp))
	if err != nil {
		t.Fatal(err)
	}
	if p := pixel(decodePNG(t, out), 1, 0); p != (color.NRGBA{4, 5, 6, 255}) {
		t.Fatalf("zstd: %v", p)
	}
}

// Auditoria 2026-12-11: tamanho de mip comprimido fora da faixa
// (negativo via int32) deve ser rejeitado, não virar slice estranho.
func TestCompressedMipSizeOutOfRange(t *testing.T) {
	extraPayload := make([]byte, 12+4)
	le := binary.LittleEndian
	le.PutUint32(extraPayload[0:], 1)
	le.PutUint32(extraPayload[4:], 8)
	le.PutUint32(extraPayload[8:], 1)
	le.PutUint32(extraPayload[12:], 0xFFFFFFFF) // -1 em int32
	if _, _, _, err := decodeVTex(buildVTex(vtexRGBA8888, 4, 4, 1,
		[]extra{{extraCompressed, extraPayload}}, []byte{1, 2, 3, 4})); err == nil {
		t.Error("mip com tamanho negativo deveria ser rejeitado")
	}
}
