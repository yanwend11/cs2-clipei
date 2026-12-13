package main

import (
	"os"
	"testing"
)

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
		{Slot: "arma", DefIndex: 9, Paint: 344},                        // AWP
		{Slot: "arma", DefIndex: 7, Paint: 1035, Seed: 42, Wear: 0.01}, // AK
		{Slot: "arma", DefIndex: 7, Paint: 801},                        // AK duplicada: ignorada
		{Slot: "arma", DefIndex: 1, Paint: 37},                         // Desert Eagle
		{Slot: "arma", DefIndex: 60, Paint: 430},                       // M4A1-S
		{Slot: "faca", DefIndex: 515, Paint: 415},                      // Butterfly
		{Slot: "faca", DefIndex: 507, Paint: 415},                      // segunda faca: ignorada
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

func TestParseDecorCatalog(t *testing.T) {
	// Formato real do ByMykel/CSGO-API: def_index como string.
	b := []byte(`[
		{"name":"Sticker | Shooter","def_index":"1","image":"https://example.invalid/s1.png"},
		{"name":"Charm | Lil' Ava","def_index":"1","image":"https://example.invalid/c1.png"},
		{"name":"Sticker | Duplicado","def_index":"1"},
		{"name":"Quebrado","def_index":"abc"},
		{"name":"","def_index":"9"},
		{"name":"Sticker | Zero","def_index":"0"}
	]`)
	out, err := parseDecorCatalog(b)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].ID != 1 || out[0].Name != "Sticker | Shooter" || out[0].Image == "" {
		t.Fatalf("catálogo de decoração errado: %+v", out)
	}
}

func TestDecorSpec(t *testing.T) {
	// AK (def 7, posição conhecida): sticker slot 0 e 2 + charm
	// com posição padrão no plano.
	ak := SkinSlot{Slot: "arma", DefIndex: 7, WeaponName: "AK-47",
		Stickers: []StickerChoice{{ID: 75, Wear: 0}, {}, {ID: 632, Wear: 0.1}},
		Charm:    CharmChoice{ID: 7, Pattern: 12345}}
	want := "113=i75,114=f0,121=i632,122=f0.1,299=i7,306=i12345," +
		"300=f24.765503,301=f0.22683391,302=f1.8393131"
	if got := decorSpec(ak); got != want {
		t.Fatalf("spec AK = %q, want %q", got, want)
	}
	// Desert Eagle (def 1, sem posição conhecida): charm vai sem
	// 300/301/302 — o sidecar só aplica se já houver charm na demo.
	deagle := SkinSlot{Slot: "arma", DefIndex: 1,
		Charm: CharmChoice{ID: 1, Pattern: 999}}
	if got := decorSpec(deagle); got != "299=i1,306=i999" {
		t.Fatalf("spec Deagle = %q", got)
	}
	if !hasDecoration(ak) || !hasDecoration(deagle) {
		t.Fatal("hasDecoration devia ser true")
	}
	if hasDecoration(SkinSlot{Slot: "faca", Charm: CharmChoice{ID: 1}}) {
		t.Fatal("faca não tem decoração")
	}
	if got := decorSummary(ak); got != "AK-47: 2 sticker(s) + charm 7" {
		t.Fatalf("decorSummary = %q", got)
	}
}

func TestActiveSkinSlotsDecoracaoSemPaint(t *testing.T) {
	s := normalizeSettings(Settings{SkinSwap: true, SkinSlots: []SkinSlot{
		{Slot: "arma", DefIndex: 7, WeaponName: "AK-47",
			Stickers: []StickerChoice{{ID: 75}}}, // sem paint: ativo
		{Slot: "arma", DefIndex: 9, WeaponName: "AWP"}, // vazio: fora
		{Slot: "arma", DefIndex: 1, WeaponName: "Desert Eagle", Paint: 37,
			Charm: CharmChoice{ID: 1, Pattern: 5}},
	}})
	got := activeSkinSlots(s)
	if len(got) != 2 || got[0].DefIndex != 1 || got[1].DefIndex != 7 {
		t.Fatalf("slots ativos = %+v", got)
	}
}

func TestSkinNormalizeStickersCharm(t *testing.T) {
	s := normalizeSettings(Settings{SkinSlots: []SkinSlot{
		{Slot: "arma", DefIndex: 7, Paint: 801,
			Stickers: []StickerChoice{
				{ID: 75, Wear: 2}, {ID: -1}, {ID: 2000000},
				{ID: 632, Wear: -1}, {ID: 6677}, {ID: 7965}, // 6º é cortado
			},
			Charm: CharmChoice{ID: 7, Pattern: 99999999}},
		{Slot: "faca", DefIndex: 515, Paint: 415,
			Stickers: []StickerChoice{{ID: 75}},
			Charm:    CharmChoice{ID: 7}},
	}})
	ak := s.SkinSlots[0]
	if len(ak.Stickers) != 5 {
		t.Fatalf("stickers = %d, want 5", len(ak.Stickers))
	}
	if ak.Stickers[0].Wear != 1 || ak.Stickers[1].ID != 0 ||
		ak.Stickers[2].ID != 0 || ak.Stickers[3].Wear != 0 {
		t.Fatalf("clamps de sticker errados: %+v", ak.Stickers)
	}
	if ak.Charm.Pattern != 10000000 {
		t.Fatalf("pattern clamp = %d", ak.Charm.Pattern)
	}
	faca := s.SkinSlots[1]
	if len(faca.Stickers) != 0 || faca.Charm.ID != 0 {
		t.Fatalf("faca devia perder decoração: %+v", faca)
	}
}

func TestFilterSkinSlotsForClips(t *testing.T) {
	// Loadout inteiro do log do Yan (v0.45.0): só AK nos clipes.
	slots := []SkinSlot{
		{Slot: "arma", DefIndex: 1, Paint: 37, Stickers: []StickerChoice{{ID: 75}}},
		{Slot: "arma", DefIndex: 7, Paint: 180, Stickers: []StickerChoice{{ID: 75}}},
		{Slot: "arma", DefIndex: 9, Paint: 344},
		{Slot: "faca", DefIndex: 515, Paint: 421},
		{Slot: "luva", DefIndex: 5036, Paint: 10073},
	}
	relevant, skipped := filterSkinSlotsForClips(slots, map[int]bool{7: true})
	if len(relevant) != 3 || relevant[0].DefIndex != 7 {
		t.Fatalf("relevantes = %+v", relevant)
	}
	// Deagle paint+stickers (2) + AWP paint (1) ignoradas.
	if skipped != 3 {
		t.Fatalf("ignoradas = %d, want 3", skipped)
	}
	// Sem informação de armas: não filtra (comportamento antigo).
	if all, n := filterSkinSlotsForClips(slots, nil); len(all) != len(slots) || n != 0 {
		t.Fatalf("sem used devia manter tudo: %d/%d", len(all), n)
	}
}

func TestWeaponDefsUsedInClips(t *testing.T) {
	entry := LibraryEntry{Summary: DemoSummary{Kills: []Kill{
		{Tick: 1500, AttackerSteamID: "111", Weapon: "AK-47"},
		{Tick: 1600, AttackerSteamID: "111", Weapon: "M4A1"}, // alias M4A1-S
		{Tick: 9000, AttackerSteamID: "111", Weapon: "AWP"},  // fora do clipe
		{Tick: 1500, AttackerSteamID: "222", Weapon: "Desert Eagle"},
	}}}
	clips := []ClipSelection{{PlayerSteamID: "111"}}
	clips[0].Sequence.StartTick = 1000
	clips[0].Sequence.EndTick = 2000
	used := weaponDefsUsedInClips(entry, clips, "111")
	if !used[7] || !used[60] || used[9] || used[1] || len(used) != 2 {
		t.Fatalf("used = %v", used)
	}
}

func TestIsSkinSkip(t *testing.T) {
	if !isSkinSkip("sidecar de skins: exit status 2: arma def 1 do jogador não encontrada nesta demo; a troca só muda o finish") {
		t.Fatal("arma ausente devia ser ignorada, não falha")
	}
	if !isSkinSkip("luva def 5036 não encontrada nesta demo (a luva dele nesta demo é def {5035})") {
		t.Fatal("luva de outro modelo devia ser ignorada, não falha")
	}
	if isSkinSkip("sidecar de skins: exit status 2: changed_fields=0 nenhum campo trocado") {
		t.Fatal("falha de verdade não pode virar ignorada")
	}
}

// Prova com a demo real (CS2CLIPEI_DEMO_PROOF=1): loadout inteiro
// dos logs da v0.45.0 cruzado com clipes de dois jogadores —
// só as armas dos clipes são tentadas, o resto é ignorado
// resumido, sem "falhou" indevido.
func TestSkinFilterRealDemo(t *testing.T) {
	if os.Getenv("CS2CLIPEI_DEMO_PROOF") == "" {
		t.Skip("prova manual com a demo real")
	}
	sum, err := parseDemo("../demos/e2e-2026-12-12/demo.dem")
	if err != nil {
		t.Fatal(err)
	}
	entry := LibraryEntry{Summary: sum}
	loadout := []SkinSlot{
		{Slot: "arma", DefIndex: 1, Paint: 37, Stickers: []StickerChoice{{ID: 75}}},
		{Slot: "arma", DefIndex: 4, Paint: 38},
		{Slot: "arma", DefIndex: 7, Paint: 180, Stickers: []StickerChoice{{ID: 75}}},
		{Slot: "arma", DefIndex: 9, Paint: 344},
		{Slot: "arma", DefIndex: 16, Paint: 449},
		{Slot: "arma", DefIndex: 60, Paint: 430, Stickers: []StickerChoice{{ID: 75}}},
		{Slot: "faca", DefIndex: 515, Paint: 421},
		{Slot: "luva", DefIndex: 5036, Paint: 10073},
	}
	// Dois jogadores com mais kills; clipes = janelas das kills
	// de Glock/AK/M4A4 do primeiro e de AWP do segundo, como nos
	// logs (aplicadas eram Glock, AK+decor, M4A4 e a faca).
	players := append([]Player{}, sum.Players...)
	for i := 0; i < len(players); i++ {
		for j := i + 1; j < len(players); j++ {
			if players[j].Kills > players[i].Kills {
				players[i], players[j] = players[j], players[i]
			}
		}
	}
	wantWeapons := []map[string]bool{
		{"Glock-18": true, "AK-47": true, "M4A4": true},
		{"AWP": true},
	}
	for i, player := range players[:2] {
		var clips []ClipSelection
		for _, k := range sum.Kills {
			if k.AttackerSteamID == player.SteamID && wantWeapons[i][k.Weapon] {
				c := ClipSelection{PlayerSteamID: player.SteamID, PlayerName: player.Name}
				c.Sequence.StartTick, c.Sequence.EndTick = k.Tick-10, k.Tick+10
				clips = append(clips, c)
			}
		}
		if len(clips) == 0 {
			t.Fatalf("jogador %d sem clipes das armas alvo", i)
		}
		used := weaponDefsUsedInClips(entry, clips, player.SteamID)
		relevant, skipped := filterSkinSlotsForClips(loadout, used)
		for _, sl := range relevant {
			if sl.Slot == "arma" && !used[sl.DefIndex] {
				t.Fatalf("jogador %d: arma def %d tentada fora dos clipes", i, sl.DefIndex)
			}
		}
		t.Logf("jogador %d: usadas=%v relevantes=%d ignoradas=%d", i, used, len(relevant), skipped)
		if skipped == 0 {
			t.Fatalf("jogador %d: loadout inteiro devia ter ignoradas", i)
		}
	}
}
