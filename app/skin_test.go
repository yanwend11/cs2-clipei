package main

import "testing"

func TestParseSkinCatalog(t *testing.T) {
	b := []byte(`[
		{"name":"AK-47 | Slate","weapon":{"name":"AK-47"},"paint_index":"1035","min_float":0,"max_float":1},
		{"name":"Karambit | Doppler","weapon":{"name":"Karambit"},"paint_index":"415","min_float":0,"max_float":0.08},
		{"name":"Agent X","weapon":{"name":"Agent"},"paint_index":"1"},
		{"name":"AK-47 | Quebrada","weapon":{"name":"AK-47"},"paint_index":"abc"}
	]`)
	out, err := parseSkinCatalog(b)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 2 {
		t.Fatalf("catálogo filtrado = %d, want 2: %+v", len(out), out)
	}
	if out[0].DefIndex != 7 || out[0].Paint != 1035 {
		t.Fatalf("AK errada: %+v", out[0])
	}
	if out[1].DefIndex != 507 {
		t.Fatalf("karambit def = %d", out[1].DefIndex)
	}
}

func TestSkinNormalizeClamps(t *testing.T) {
	s := normalizeSettings(Settings{SkinSwap: true, SkinDefIndex: 7, SkinPaint: 1035,
		SkinSeed: 5000, SkinWear: 2})
	if s.SkinSeed != 1000 || s.SkinWear != 1 {
		t.Fatalf("clamp seed/wear: %d/%v", s.SkinSeed, s.SkinWear)
	}
	if got := skinSummary(s); got == "" {
		t.Fatal("skinSummary vazio")
	}
	off := normalizeSettings(Settings{})
	if off.SkinSwap {
		t.Fatal("skin devia vir desligada por padrão")
	}
}
