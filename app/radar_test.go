package main

import (
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"testing"
)

const sampleOverview = `"de_exemplo"
{
	"material"	"overviews/de_exemplo"
	"pos_x"		"-2476"
	"pos_y"		"3239"
	"scale"		"4.4"
	"rotate"	"0"
	"zoom"		"1.1"
}
`

const sampleOverviewTwoLevels = `"de_exemplo2"
{
	"pos_x"		"-3453"
	"pos_y"		"2887"
	"scale"		"7"
	"rotate"	"1"
	"verticalsections"
	{
		"default"
		{
			"AltitudeMax"	"10000"
			"AltitudeMin"	"-495"
		}
		"lower"
		{
			"AltitudeMax"	"-495"
			"AltitudeMin"	"-10000"
		}
	}
}
`

func TestParseOverview(t *testing.T) {
	ov := parseOverview(sampleOverview)
	if ov.PosX != -2476 || ov.PosY != 3239 || ov.Scale != 4.4 || ov.Rotate != 0 {
		t.Fatalf("overview errado: %+v", ov)
	}
	if len(ov.Sections) != 0 {
		t.Fatalf("seções inesperadas: %+v", ov.Sections)
	}

	ov2 := parseOverview(sampleOverviewTwoLevels)
	if ov2.Scale != 7 || ov2.Rotate != 1 || len(ov2.Sections) != 2 {
		t.Fatalf("overview dois níveis errado: %+v", ov2)
	}
	if ov2.Sections[0].Name != "default" || ov2.Sections[0].MinZ != -495 || ov2.Sections[0].MaxZ != 10000 {
		t.Fatalf("seção default errada: %+v", ov2.Sections[0])
	}
	if ov2.Sections[1].Name != "lower" || ov2.Sections[1].MaxZ != -495 {
		t.Fatalf("seção lower errada: %+v", ov2.Sections[1])
	}
}

func TestWorldToRadar(t *testing.T) {
	ov := overview{PosX: -2476, PosY: 3239, Scale: 4.4}
	// Canto superior esquerdo do radar = (pos_x, pos_y).
	x, y := worldToRadar(ov, -2476, 3239)
	if x != 0 || y != 0 {
		t.Fatalf("canto: %v %v", x, y)
	}
	// Centro da imagem: pos + scale*512.
	x, y = worldToRadar(ov, -2476+4.4*512, 3239-4.4*512)
	if math.Abs(x-0.5) > 1e-9 || math.Abs(y-0.5) > 1e-9 {
		t.Fatalf("centro: %v %v", x, y)
	}
	// Sem scale não explode.
	if x, y := worldToRadar(overview{}, 100, 100); x != 0 || y != 0 {
		t.Fatalf("sem scale: %v %v", x, y)
	}
}

// Regressão v0.12.0: de_dust2 tem rotate=1 e os pontos eram
// rotacionados para a margem preta. As frações dos ícones de
// loading do overview real (bombA/bombB/spawns) têm que sair da
// fórmula direta, sem rotação.
func TestWorldToRadarRotateNaoRotaciona(t *testing.T) {
	ov := overview{PosX: -2476, PosY: 3239, Scale: 4.4, Rotate: 1}
	cases := []struct {
		name   string
		fx, fy float64 // fração do ícone no overview
	}{
		{"bombA", 0.80, 0.16},
		{"bombB", 0.21, 0.12},
		{"CTSpawn", 0.62, 0.21},
		{"TSpawn", 0.39, 0.91},
	}
	for _, c := range cases {
		// Mundo correspondente à fração do ícone.
		wx := ov.PosX + c.fx*ov.Scale*1024
		wy := ov.PosY - c.fy*ov.Scale*1024
		x, y := worldToRadar(ov, wx, wy)
		if math.Abs(x-c.fx) > 1e-9 || math.Abs(y-c.fy) > 1e-9 {
			t.Fatalf("%s: projeção (%v,%v), esperado (%v,%v)", c.name, x, y, c.fx, c.fy)
		}
	}
	// Kill real do round 15 da demo do Yan (vítima em x=1272,
	// y=2939, área do A/cat): tem que cair no lado direito do
	// radar, não na borda esquerda.
	x, y := worldToRadar(ov, 1272, 2939)
	if math.Abs(x-0.832) > 0.001 || math.Abs(y-0.067) > 0.001 {
		t.Fatalf("kill round 15: (%v,%v), esperado ~(0.832,0.067)", x, y)
	}
}

func TestClampRadarPoint(t *testing.T) {
	if x, y, clamped := clampRadarPoint(0.5, 0.5); x != 0.5 || y != 0.5 || clamped {
		t.Fatalf("dentro: %v %v %v", x, y, clamped)
	}
	if x, y, clamped := clampRadarPoint(-0.03, 1.12); x != 0 || y != 1 || !clamped {
		t.Fatalf("fora: %v %v %v", x, y, clamped)
	}
	if x, y, clamped := clampRadarPoint(0, 1); x != 0 || y != 1 || clamped {
		t.Fatalf("borda exata não é clamp: %v %v %v", x, y, clamped)
	}
}

// buildTestVPK monta um pak01_dir.vpk v2 sintético com um arquivo
// embutido (overview) e um externo (pak01_000.vpk).
func buildTestVPK(t *testing.T, dir string) {
	t.Helper()
	embedded := []byte(sampleOverview)
	external := []byte("dados-externos")

	var tree bytes.Buffer
	cstr := func(s string) { tree.WriteString(s); tree.WriteByte(0) }
	entry := func(name string, archiveIdx uint16, offset, length uint32, preload []byte) {
		cstr(name)
		binary.Write(&tree, binary.LittleEndian, uint32(0)) // crc
		binary.Write(&tree, binary.LittleEndian, uint16(len(preload)))
		binary.Write(&tree, binary.LittleEndian, archiveIdx)
		binary.Write(&tree, binary.LittleEndian, offset)
		binary.Write(&tree, binary.LittleEndian, length)
		binary.Write(&tree, binary.LittleEndian, uint16(0xffff))
		tree.Write(preload)
	}
	cstr("txt")
	cstr("resource/overviews")
	entry("de_exemplo", 0x7fff, 0, uint32(len(embedded)), nil)
	cstr("")
	cstr("")
	cstr("vtex_c")
	cstr("panorama/images/overheadmaps")
	entry("de_exemplo_radar_psd", 0, 0, uint32(len(external)), []byte("pre"))
	cstr("")
	cstr("")
	cstr("")

	var pak bytes.Buffer
	binary.Write(&pak, binary.LittleEndian, uint32(0x55aa1234))
	binary.Write(&pak, binary.LittleEndian, uint32(2))
	binary.Write(&pak, binary.LittleEndian, uint32(tree.Len()))
	binary.Write(&pak, binary.LittleEndian, uint32(len(embedded))) // embedded chunk
	binary.Write(&pak, binary.LittleEndian, uint32(0))             // chunk hashes
	binary.Write(&pak, binary.LittleEndian, uint32(48))            // self hashes
	binary.Write(&pak, binary.LittleEndian, uint32(0))             // signature
	pak.Write(tree.Bytes())
	pak.Write(embedded)
	if err := os.WriteFile(filepath.Join(dir, "pak01_dir.vpk"), pak.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "pak01_000.vpk"), external, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestVPKRead(t *testing.T) {
	dir := t.TempDir()
	buildTestVPK(t, dir)
	pak, err := openVPK(filepath.Join(dir, "pak01_dir.vpk"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := pak.read("resource/overviews/de_exemplo.txt")
	if err != nil || string(got) != sampleOverview {
		t.Fatalf("embutido: %q %v", got, err)
	}
	got, err = pak.read("panorama/images/overheadmaps/de_exemplo_radar_psd.vtex_c")
	if err != nil || string(got) != "predados-externos" {
		t.Fatalf("externo+preload: %q %v", got, err)
	}
	if _, err := pak.read("nao/existe.txt"); err == nil {
		t.Fatal("arquivo inexistente deveria falhar")
	}
}

func TestLoadMapRadarFallback(t *testing.T) {
	// Sem CS2 detectável neste ambiente de teste: fallback honesto,
	// sem imagem e sem quebrar.
	a := &App{store: &store{}}
	r := a.loadMapRadar("de_exemplo")
	if r.HasGeo || len(r.Sections) != 0 || r.Detail == "" {
		t.Fatalf("fallback inesperado: %+v", r)
	}
	// Nome de mapa inválido não vira path traversal.
	if r := a.GetMapRadar("../etc"); r.HasGeo {
		t.Fatalf("mapa inválido aceito: %+v", r)
	}
}
