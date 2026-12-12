package main

import (
	"strings"
	"testing"

	"github.com/yanwend11/cs2-clipei/core/sequences"
)

func victimEntry() LibraryEntry {
	return LibraryEntry{Summary: DemoSummary{
		Map: "de_dust2", TickRate: 64,
		Players: []Player{
			{SteamID: "111", EntityID: 3, Name: "jogador", Team: "CT"},
			{SteamID: "222", EntityID: 7, Name: "vitima1", Team: "T"},
			{SteamID: "333", EntityID: 9, Name: "vitima2", Team: "T"},
			{SteamID: "444", EntityID: 0, Name: "sementidade", Team: "T"},
		},
		Rounds: []Round{{Number: 2, StartTick: 1000, EndTick: 9000}},
		Kills: []Kill{
			{Tick: 2000, AttackerSteamID: "111", VictimSteamID: "222", Weapon: "AK-47", Round: 2},
			{Tick: 2600, AttackerSteamID: "111", VictimSteamID: "333", Weapon: "AWP", Headshot: true, Round: 2},
			{Tick: 2700, AttackerSteamID: "222", VictimSteamID: "111", Weapon: "AK-47", Round: 2},
		},
	}}
}

// Multi-kill: replay é da ÚLTIMA vítima do clip, janela
// 2,5 s antes + 1 s depois da morte a 64 ticks/s.
func TestPlanVictimLastKill(t *testing.T) {
	seq := sequences.Sequence{ID: "seq-1", Round: 2, StartTick: 1600, EndTick: 3000, Events: []int{2000, 2600}}
	vp, why := planVictim(victimEntry(), seq, "111")
	if why != "" {
		t.Fatal(why)
	}
	if vp.Victim.Name != "vitima2" || vp.KillTick != 2600 || !vp.Headshot {
		t.Fatalf("vítima errada: %+v", vp)
	}
	if vp.StartTick != 2600-160 || vp.EndTick != 2600+64 {
		t.Fatalf("janela errada: %d-%d", vp.StartTick, vp.EndTick)
	}
	if got := vp.sequence(2); got.ID != "seq-1-vitima" || got.Events[0] != 2600 {
		t.Fatalf("sequence errada: %+v", got)
	}
}

// Suicídio/world e kill de outro jogador não geram replay.
func TestPlanVictimSkips(t *testing.T) {
	e := victimEntry()
	e.Summary.Kills = []Kill{
		{Tick: 2000, AttackerSteamID: "111", VictimSteamID: "111", Weapon: "world", Round: 2},
		{Tick: 2100, AttackerSteamID: "222", VictimSteamID: "333", Weapon: "AK-47", Round: 2},
	}
	seq := sequences.Sequence{ID: "s", Round: 2, StartTick: 1600, EndTick: 3000, Events: []int{2000}}
	if _, why := planVictim(e, seq, "111"); why == "" {
		t.Fatal("suicídio não pode gerar replay")
	}
	// Vítima sem entityId: sem replay, com motivo acionável.
	e.Summary.Kills = []Kill{{Tick: 2000, AttackerSteamID: "111", VictimSteamID: "444", Weapon: "AK-47", Round: 2}}
	if _, why := planVictim(e, seq, "111"); !strings.Contains(why, "entityId") {
		t.Fatalf("motivo inesperado: %q", why)
	}
	// Vítima fora da lista de jogadores.
	e.Summary.Kills = []Kill{{Tick: 2000, AttackerSteamID: "111", VictimSteamID: "999", Weapon: "AK-47", Round: 2}}
	if _, why := planVictim(e, seq, "111"); why == "" {
		t.Fatal("vítima desconhecida não pode gerar replay")
	}
}

// Kill que fecha o round / abre o round: janela recortada nas
// bordas, mas a morte continua visível.
func TestPlanVictimRoundEdges(t *testing.T) {
	e := victimEntry()
	e.Summary.Rounds = []Round{{Number: 2, StartTick: 1000, EndTick: 2650}}
	seq := sequences.Sequence{ID: "s", Round: 2, StartTick: 1600, EndTick: 3000, Events: []int{2600}}
	vp, why := planVictim(e, seq, "111")
	if why != "" {
		t.Fatal(why)
	}
	if vp.EndTick != 2650 {
		t.Fatalf("fim devia recortar no fim do round: %d", vp.EndTick)
	}
	// Kill colada no início do round.
	e.Summary.Kills = []Kill{{Tick: 1100, AttackerSteamID: "111", VictimSteamID: "222", Weapon: "AK-47", Round: 2}}
	seq.StartTick = 900
	seq.Events = []int{1100}
	vp, why = planVictim(e, seq, "111")
	if why != "" {
		t.Fatal(why)
	}
	if vp.StartTick != 1000 {
		t.Fatalf("início devia recortar no início do round: %d", vp.StartTick)
	}
}

// A cfg da passagem da vítima trava a câmera em CADA vítima
// (spec por segmento), não no jogador.
func TestVictimCfgSpecPerSegment(t *testing.T) {
	s := normalizeSettings(Settings{})
	segs := []recordSegment{
		{Seq: sequences.Sequence{ID: "a-vitima", StartTick: 2440, EndTick: 2664}, Spec: specCommand("vitima2", "333", 9)},
		{Seq: sequences.Sequence{ID: "b-vitima", StartTick: 5000, EndTick: 5224}, Spec: specCommand("vitima1", "222", 7)},
	}
	cfg := buildSegmentsRenderCfg("C:/demos/x.dem", "cs2clipei-record/teste-vitima", segs, s)
	for _, want := range []string{"spec_player 10", "spec_player 8", "CS2CLIPEI_CLIP_START 1", "CS2CLIPEI_CLIP_START 2"} {
		if !strings.Contains(cfg, want) {
			t.Fatalf("cfg sem %q:\n%s", want, cfg)
		}
	}
	if strings.Index(cfg, "spec_player 10") > strings.Index(cfg, "spec_player 8") {
		t.Fatal("spec da primeira vítima precisa vir antes do da segunda")
	}
}

// Junção: whip xfade + acrossfade, offset colado no fim do
// clip principal, sem tela preta (nada de fadeblack).
func TestVictimJoinArgs(t *testing.T) {
	s := normalizeSettings(Settings{})
	args := strings.Join(victimJoinArgs("main.mp4", "vitima.mp4", "out.mp4", 8.0, s), " ")
	for _, want := range []string{"xfade=transition=smoothleft:duration=0.300:offset=7.700", "acrossfade=d=0.300", "main.mp4", "vitima.mp4", "out.mp4"} {
		if !strings.Contains(args, want) {
			t.Fatalf("args sem %q: %s", want, args)
		}
	}
	if strings.Contains(args, "fadeblack") {
		t.Fatal("transição não pode ter tela preta")
	}
}

// Desligado por padrão e settings antigos carregam sem o campo.
func TestVictimPovDefaultOff(t *testing.T) {
	if normalizeSettings(Settings{}).VictimPov {
		t.Fatal("POV do inimigo precisa nascer desligado")
	}
	if !normalizeSettings(Settings{VictimPov: true}).VictimPov {
		t.Fatal("toggle ligado precisa sobreviver à normalização")
	}
}
