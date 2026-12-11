package main

// Leitor mínimo de VPK (Valve Pak) somente leitura, para extrair
// arquivos do pak01_dir.vpk da instalação do CS2 do usuário
// (overview e radar do mapa). Nenhum asset da Valve é redistribuído:
// tudo é lido em runtime do disco do usuário.
//
// Formato: header (magic 0x55aa1234, version, treeSize; v2 tem mais
// 16 bytes), árvore ext→path→name com entradas
// crc/preloadBytes/archiveIndex/offset/length/terminator(0xffff).
// archiveIndex 0x7fff = dados embutidos no próprio _dir.vpk, depois
// do header+árvore; senão pak01_NNN.vpk no mesmo diretório.

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

type vpkEntry struct {
	crc        uint32
	preload    []byte
	archiveIdx uint16
	offset     uint32
	length     uint32
}

type vpkArchive struct {
	dirPath   string
	dataStart int64 // início da área embutida no _dir.vpk
	entries   map[string]vpkEntry
}

func openVPK(dirPath string) (*vpkArchive, error) {
	f, err := os.Open(dirPath)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	head := make([]byte, 28)
	if _, err := io.ReadFull(f, head); err != nil {
		return nil, fmt.Errorf("vpk: header truncado")
	}
	magic := binary.LittleEndian.Uint32(head[0:4])
	if magic != 0x55aa1234 {
		return nil, fmt.Errorf("vpk: magic inválido")
	}
	version := binary.LittleEndian.Uint32(head[4:8])
	treeSize := int64(binary.LittleEndian.Uint32(head[8:12]))
	headerSize := int64(12)
	if version == 2 {
		headerSize = 28
	} else if version != 1 {
		return nil, fmt.Errorf("vpk: versão %d não suportada", version)
	}
	if _, err := f.Seek(headerSize, io.SeekStart); err != nil {
		return nil, err
	}
	tree := make([]byte, treeSize)
	if _, err := io.ReadFull(f, tree); err != nil {
		return nil, fmt.Errorf("vpk: árvore truncada")
	}
	a := &vpkArchive{dirPath: dirPath, dataStart: headerSize + treeSize, entries: map[string]vpkEntry{}}
	r := &vpkReader{b: tree}
	for {
		ext := r.cstr()
		if ext == "" {
			break
		}
		for {
			path := r.cstr()
			if path == "" {
				break
			}
			for {
				name := r.cstr()
				if name == "" {
					break
				}
				e := vpkEntry{
					crc:        r.u32(),
					archiveIdx: 0,
				}
				preloadLen := int(r.u16())
				e.archiveIdx = r.u16()
				e.offset = r.u32()
				e.length = r.u32()
				if term := r.u16(); term != 0xffff {
					return nil, fmt.Errorf("vpk: terminador inválido em %s/%s.%s", path, name, ext)
				}
				if preloadLen > 0 {
					e.preload = r.bytes(preloadLen)
				}
				full := name + "." + ext
				if path != " " {
					full = path + "/" + full
				}
				a.entries[strings.ToLower(full)] = e
			}
		}
	}
	if r.err != nil {
		return nil, r.err
	}
	return a, nil
}

// read devolve o conteúdo de um arquivo do VPK (path com /).
func (a *vpkArchive) read(path string) ([]byte, error) {
	e, ok := a.entries[strings.ToLower(path)]
	if !ok {
		return nil, fmt.Errorf("vpk: %s não encontrado", path)
	}
	out := make([]byte, 0, len(e.preload)+int(e.length))
	out = append(out, e.preload...)
	if e.length == 0 {
		return out, nil
	}
	var src string
	var base int64
	if e.archiveIdx == 0x7fff {
		src, base = a.dirPath, a.dataStart
	} else {
		dir := filepath.Dir(a.dirPath)
		baseName := filepath.Base(a.dirPath)
		prefix := strings.TrimSuffix(baseName, "_dir.vpk")
		src = filepath.Join(dir, fmt.Sprintf("%s_%03d.vpk", prefix, e.archiveIdx))
	}
	f, err := os.Open(src)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	buf := make([]byte, e.length)
	if _, err := f.ReadAt(buf, base+int64(e.offset)); err != nil {
		return nil, fmt.Errorf("vpk: ler %s: %w", path, err)
	}
	return append(out, buf...), nil
}

func (a *vpkArchive) has(path string) bool {
	_, ok := a.entries[strings.ToLower(path)]
	return ok
}

type vpkReader struct {
	b   []byte
	pos int
	err error
}

func (r *vpkReader) cstr() string {
	if r.err != nil {
		return ""
	}
	i := bytes.IndexByte(r.b[r.pos:], 0)
	if i < 0 {
		r.err = fmt.Errorf("vpk: string sem terminador")
		return ""
	}
	s := string(r.b[r.pos : r.pos+i])
	r.pos += i + 1
	return s
}

func (r *vpkReader) bytes(n int) []byte {
	if r.err != nil || r.pos+n > len(r.b) {
		r.err = fmt.Errorf("vpk: leitura além da árvore")
		return nil
	}
	out := make([]byte, n)
	copy(out, r.b[r.pos:r.pos+n])
	r.pos += n
	return out
}

func (r *vpkReader) u16() uint16 {
	b := r.bytes(2)
	if b == nil {
		return 0
	}
	return binary.LittleEndian.Uint16(b)
}

func (r *vpkReader) u32() uint32 {
	b := r.bytes(4)
	if b == nil {
		return 0
	}
	return binary.LittleEndian.Uint32(b)
}
