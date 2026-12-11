package main

import "testing"

func TestParseSkinCatalog(t *testing.T) {
	b := []byte(`[
		{"name":"AK-47 | Slate","weapon":{"name":"AK-47"},"paint_index":"1035","min_float":0,"max_float":1,"image":"https://example.invalid/ak.png"},
		{"name":"Karambit | Doppler","weapon":{"name":"Karambit"},"paint_index":"415","min_float":0,"max_float":0.08},
		{"name":"Hydra Gloves | Emerald","weapon":{"name":"Hydra Gloves"},"paint_index":"10057","min_float":0.06,"max_float":0.8},
		{"name":"Agent X","weapon":{"name":"Agent"},"paint_index":"1"},
		{"name":"AK-47 | Quebrada","weapon":{"name":"AK-47"},"paint_index":"abc"}
	]`)
	out, err := parseSkinCatalog(b)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 3 {
		t.Fatalf("catálogo filtrado = %d, want 3: %+v", len(out), out)
	}
	if out[0].DefIndex != 7 || out[0].Paint != 1035 || out[0].Slot != "arma" || out[0].Image == "" {
		t.Fatalf("AK errada: %+v", out[0])
	}
	if out[1].DefIndex != 5035 || out[1].Slot != "luva" {
		t.Fatalf("luva errada: %+v", out[1])
	}
	if out[2].DefIndex != 507 || out[2].Slot != "faca" {
		t.Fatalf("karambit errada: %+v", out[2])
	}
}

func TestSkinNormalizeClamps(t *testing.T) {
	s := normalizeSettings(Settings{SkinSwap: true, SkinDefIndex: 7, SkinPaint: 1035,
		SkinSeed: 5000, SkinWear: 2})
	if s.SkinSeed != 1000 || s.SkinWear != 1 {
		t.Fatalf("clamp seed/wear: %d/%v", s.SkinSeed, s.SkinWear)
	}
	if len(s.SkinSlots) != 1 || s.SkinSlots[0].Slot != "arma" {
		t.Fatalf("migração p/ slot falhou: %+v", s.SkinSlots)
	}
	if got := skinSlotSummary(s.SkinSlots[0]); got == "" {
		t.Fatal("skinSlotSummary vazio")
	}
	off := normalizeSettings(Settings{})
	if off.SkinSwap {
		t.Fatal("skin devia vir desligada por padrão")
	}
}

func TestActiveSkinSlotsMultiple(t *testing.T) {
	// Várias armas ao mesmo tempo (AK + AWP + Deagle), faca e luva
	// únicas, duplicado da mesma arma ignorado, vazio fora.
	s := normalizeSettings(Settings{SkinSwap: true, SkinSlots: []SkinSlot{
		{Slot: "luva", DefIndex: 5035, Paint: 10057, Seed: 1, Wear: 0.2},
		{Slot: "arma", DefIndex: 9, Paint: 344},   // AWP
		{Slot: "arma", DefIndex: 7, Paint: 1035, Seed: 42, Wear: 0.01}, // AK
		{Slot: "arma", DefIndex: 7, Paint: 801},   // AK duplicada: ignorada
		{Slot: "arma", DefIndex: 1, Paint: 37},    // Desert Eagle
		{Slot: "arma", DefIndex: 60, Paint: 430},  // M4A1-S
		{Slot: "faca", DefIndex: 515, Paint: 415}, // Butterfly
		{Slot: "faca", DefIndex: 507, Paint: 415}, // segunda faca: ignorada
	}})
	got := activeSkinSlots(s)
	want := []int{1, 7, 9, 60, 515, 5035}
	if len(got) != len(want) {
		t.Fatalf("slots ativos = %+v", got)
	}
	for i, def := range want {
		if got[i].DefIndex != def {
			t.Fatalf("slot %d def = %d, want %d (%+v)", i, got[i].DefIndex, def, got)
		}
	}
	if got[1].Paint != 1035 {
		t.Fatalf("AK duplicada sobrescreveu a primeira: %+v", got[1])
	}
	off := normalizeSettings(Settings{})
	if len(activeSkinSlots(off)) != 0 {
		t.Fatal("sem slots devia ser vazio")
	}
}
