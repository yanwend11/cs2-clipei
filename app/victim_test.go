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

// Multi-kill: replay de TODAS as vítimas, na ordem das kills
// (correção do Yan à v0.38.0, que só fazia a última), janela
// 2,5 s antes + 1 s depois da morte a 64 ticks/s.
func TestPlanVictimsAllKills(t *testing.T) {
	seq := sequences.Sequence{ID: "seq-1", Round: 2, StartTick: 1600, EndTick: 3000, Events: []int{2000, 2600}}
	plans, reasons := planVictims(victimEntry(), seq, "111")
	if len(reasons) != 0 {
		t.Fatal(reasons)
	}
	if len(plans) != 2 {
		t.Fatalf("esperava 2 replays (todas as vítimas), veio %d: %+v", len(plans), plans)
	}
	if plans[0].Victim.Name != "vitima1" || plans[0].KillTick != 2000 || plans[0].Index != 1 {
		t.Fatalf("primeira vítima errada: %+v", plans[0])
	}
	if plans[0].StartTick != 2000-160 || plans[0].EndTick != 2000+64 {
		t.Fatalf("janela da primeira errada: %d-%d", plans[0].StartTick, plans[0].EndTick)
	}
	if plans[1].Victim.Name != "vitima2" || plans[1].KillTick != 2600 || !plans[1].Headshot || plans[1].Index != 2 {
		t.Fatalf("segunda vítima errada: %+v", plans[1])
	}
	if plans[1].StartTick != 2600-160 || plans[1].EndTick != 2600+64 {
		t.Fatalf("janela da segunda errada: %d-%d", plans[1].StartTick, plans[1].EndTick)
	}
	if got := plans[0].sequence(2); got.ID != "seq-1-vitima1" || got.Events[0] != 2000 {
		t.Fatalf("sequence da primeira errada: %+v", got)
	}
	if got := plans[1].sequence(2); got.ID != "seq-1-vitima2" || got.Events[0] != 2600 {
		t.Fatalf("sequence da segunda errada: %+v", got)
	}
}

// Suicídio/world e kill de outro jogador não geram replay;
// vítima sem entityId pula só aquela kill, as outras seguem.
func TestPlanVictimsSkips(t *testing.T) {
	e := victimEntry()
	e.Summary.Kills = []Kill{
		{Tick: 2000, AttackerSteamID: "111", VictimSteamID: "111", Weapon: "world", Round: 2},
		{Tick: 2100, AttackerSteamID: "222", VictimSteamID: "333", Weapon: "AK-47", Round: 2},
	}
	seq := sequences.Sequence{ID: "s", Round: 2, StartTick: 1600, EndTick: 3000, Events: []int{2000}}
	if plans, reasons := planVictims(e, seq, "111"); len(plans) != 0 || len(reasons) == 0 {
		t.Fatalf("suicídio não pode gerar replay: plans=%+v reasons=%v", plans, reasons)
	}
	// Uma vítima sem entityId + uma válida: só a válida entra.
	e.Summary.Kills = []Kill{
		{Tick: 2000, AttackerSteamID: "111", VictimSteamID: "444", Weapon: "AK-47", Round: 2},
		{Tick: 2600, AttackerSteamID: "111", VictimSteamID: "333", Weapon: "AWP", Round: 2},
	}
	seq.Events = []int{2000, 2600}
	plans, reasons := planVictims(e, seq, "111")
	if len(plans) != 1 || plans[0].Victim.Name != "vitima2" {
		t.Fatalf("kill válida devia seguir: %+v", plans)
	}
	if len(reasons) != 1 || !strings.Contains(reasons[0], "entityId") {
		t.Fatalf("motivo inesperado: %v", reasons)
	}
	// Vítima fora da lista de jogadores.
	e.Summary.Kills = []Kill{{Tick: 2000, AttackerSteamID: "111", VictimSteamID: "999", Weapon: "AK-47", Round: 2}}
	seq.Events = []int{2000}
	if plans, _ := planVictims(e, seq, "111"); len(plans) != 0 {
		t.Fatal("vítima desconhecida não pode gerar replay")
	}
}

// Kill que fecha o round / abre o round: janela recortada nas
// bordas, mas a morte continua visível.
func TestPlanVictimsRoundEdges(t *testing.T) {
	e := victimEntry()
	e.Summary.Rounds = []Round{{Number: 2, StartTick: 1000, EndTick: 2650}}
	seq := sequences.Sequence{ID: "s", Round: 2, StartTick: 1600, EndTick: 3000, Events: []int{2600}}
	plans, reasons := planVictims(e, seq, "111")
	if len(plans) != 1 {
		t.Fatalf("plans=%+v reasons=%v", plans, reasons)
	}
	if plans[0].EndTick != 2650 {
		t.Fatalf("fim devia recortar no fim do round: %d", plans[0].EndTick)
	}
	// Kill colada no início do round.
	e.Summary.Kills = []Kill{{Tick: 1100, AttackerSteamID: "111", VictimSteamID: "222", Weapon: "AK-47", Round: 2}}
	seq.StartTick = 900
	seq.Events = []int{1100}
	plans, _ = planVictims(e, seq, "111")
	if len(plans) != 1 || plans[0].StartTick != 1000 {
		t.Fatalf("início devia recortar no início do round: %+v", plans)
	}
}

// Plano da sessão única: clip, POV de cada vítima na ordem das
// kills, próximo clip — sem segunda passagem nem job separado.
func TestBuildSessionSegmentsOrder(t *testing.T) {
	a := &App{}
	jobs := []*Job{{ID: "job-1"}, {ID: "job-2"}}
	req := BatchRenderRequest{
		PlayerName: "jogador", PlayerSteamID: "111", PlayerEntityID: 3,
		Sequences: []sequences.Sequence{
			{ID: "seq-2", Round: 2, StartTick: 5000, EndTick: 5600, Events: []int{5300}},
			{ID: "seq-1", Round: 2, StartTick: 1600, EndTick: 3000, Events: []int{2000, 2600}},
		},
	}
	e := victimEntry()
	e.Summary.Kills = append(e.Summary.Kills,
		Kill{Tick: 5300, AttackerSteamID: "111", VictimSteamID: "222", Weapon: "AK-47", Round: 2})
	segments, outputs := a.buildSessionSegments(jobs, req, e, true)
	wantIDs := []string{"seq-1", "seq-1-vitima1", "seq-1-vitima2", "seq-2", "seq-2-vitima1"}
	if len(segments) != len(wantIDs) {
		t.Fatalf("segmentos=%d, esperava %d: %+v", len(segments), len(wantIDs), segments)
	}
	for i, want := range wantIDs {
		if segments[i].Seq.ID != want {
			t.Fatalf("segmento %d = %s, esperava %s (ordem clip→vítimas→clip)", i, segments[i].Seq.ID, want)
		}
	}
	if segments[0].Victim || !segments[1].Victim || !segments[2].Victim || segments[3].Victim || !segments[4].Victim {
		t.Fatalf("flags Victim erradas: %+v", segments)
	}
	if segments[1].ParentID != "seq-1" || segments[2].ParentID != "seq-1" || segments[4].ParentID != "seq-2" {
		t.Fatalf("ParentID errado: %+v", segments)
	}
	if outputs[0] != "" || outputs[3] != "" || outputs[1] == "" || outputs[2] == "" || outputs[4] == "" {
		t.Fatalf("outputs errados: %v", outputs)
	}
	// Sem vítima gravável: nil, sessão segue pelo caminho normal.
	e.Summary.Kills = nil
	if segs, _ := a.buildSessionSegments(jobs, req, e, true); segs != nil {
		t.Fatalf("sem kills devia devolver nil: %+v", segs)
	}
}

// Cfg encadeada da sessão única: cada segmento na sua cfg, fim
// de segmento pausa + volta no tempo + exec da próxima, e a
// próxima começa com mirv_cmd clear antes de agendar qualquer
// comando (nada antigo redispara nos ticks revisitados).
func TestChainedSegmentCfgs(t *testing.T) {
	s := normalizeSettings(Settings{})
	segs := []recordSegment{
		{Seq: sequences.Sequence{ID: "seq-1", StartTick: 1600, EndTick: 3000}, Spec: specCommand("jogador", "111", 3), ParentID: "seq-1"},
		{Seq: sequences.Sequence{ID: "seq-1-vitima1", StartTick: 1840, EndTick: 2064}, Spec: specCommand("vitima1", "222", 7), Victim: true, ParentID: "seq-1", VictimName: "vitima1", KillTick: 2000},
		{Seq: sequences.Sequence{ID: "seq-1-vitima2", StartTick: 2440, EndTick: 2664}, Spec: specCommand("vitima2", "333", 9), Victim: true, ParentID: "seq-1", VictimName: "vitima2", KillTick: 2600},
		{Seq: sequences.Sequence{ID: "seq-2", StartTick: 5000, EndTick: 5600}, Spec: specCommand("jogador", "111", 3), ParentID: "seq-2"},
	}
	parts := buildChainedSegmentCfgs("C:/demos/x.dem", "cs2clipei-record/teste", segs, s)
	if len(parts) != 4 {
		t.Fatalf("partes=%d, esperava 4 (uma cfg por segmento)", len(parts))
	}
	wantNames := []string{"cs2clipei_render.cfg", "cs2clipei_seg02.cfg", "cs2clipei_seg03.cfg", "cs2clipei_seg04.cfg"}
	for i, want := range wantNames {
		if parts[i].name != want {
			t.Fatalf("parte %d = %s, esperava %s", i, parts[i].name, want)
		}
	}
	// Primeira cfg: setup + segmento 1 + playdemo por último, e
	// o fim do clip volta no tempo para a vítima 1 e encadeia.
	first := parts[0].content
	for _, want := range []string{
		"spec_player 4",
		`mirv_cmd addAtTick 1600 "echo CS2CLIPEI_CLIP_START 1 CLIP 1; mirv_streams record start"`,
		`mirv_cmd addAtTick 3000 "echo CS2CLIPEI_CLIP_END 1; mirv_streams record end; demo_pause; demo_gototick 1712; exec cs2clipei_seg02"`,
		`playdemo "C:/demos/x.dem"`,
	} {
		if !strings.Contains(first, want) {
			t.Fatalf("cfg principal sem %q:\n%s", want, first)
		}
	}
	if strings.Index(first, "playdemo") < strings.Index(first, "CS2CLIPEI_CLIP_START 1") {
		t.Fatal("playdemo precisa ser a última linha da cfg principal")
	}
	// Segmentos seguintes: mirv_cmd clear antes de qualquer
	// agendamento, spec da vítima certa, record nos ticks dela
	// e encadeamento para o próximo momento.
	seg2 := parts[1].content
	clearAt := strings.Index(seg2, "mirv_cmd clear")
	schedAt := strings.Index(seg2, "mirv_cmd addAtTick")
	if clearAt < 0 || schedAt < 0 || clearAt > schedAt {
		t.Fatalf("seg02 precisa começar com mirv_cmd clear antes de agendar:\n%s", seg2)
	}
	for _, want := range []string{
		"spec_player 8",
		`mirv_cmd addAtTick 1840 "echo CS2CLIPEI_CLIP_START 2 POV_INIMIGO 2; mirv_streams record start"`,
		`mirv_cmd addAtTick 2064 "echo CS2CLIPEI_CLIP_END 2; mirv_streams record end; demo_pause; demo_gototick 2312; exec cs2clipei_seg03"`,
		"demo_resume",
	} {
		if !strings.Contains(seg2, want) {
			t.Fatalf("seg02 sem %q:\n%s", want, seg2)
		}
	}
	if strings.Contains(seg2, "addAtTick 1600") || strings.Contains(seg2, "addAtTick 3000") {
		t.Fatalf("seg02 não pode reagendar comandos do clip principal:\n%s", seg2)
	}
	seg3 := parts[2].content
	for _, want := range []string{
		"mirv_cmd clear",
		"spec_player 10",
		`mirv_cmd addAtTick 2440 "echo CS2CLIPEI_CLIP_START 3 POV_INIMIGO 3; mirv_streams record start"`,
		"demo_gototick 4872; exec cs2clipei_seg04",
	} {
		if !strings.Contains(seg3, want) {
			t.Fatalf("seg03 sem %q:\n%s", want, seg3)
		}
	}
	// Último segmento fecha a sessão (quit), sem encadear.
	seg4 := parts[3].content
	if !strings.Contains(seg4, "demo_pause; quit") || strings.Contains(seg4, "exec cs2clipei_seg") {
		t.Fatalf("seg04 devia fechar a sessão sem encadear:\n%s", seg4)
	}
	// Nenhuma linha passa do limite do console nem tem aspas
	// aninhadas nos mirv_cmd.
	for _, part := range parts {
		for _, line := range strings.Split(part.content, "\n") {
			if len(line) > 512 {
				t.Fatalf("linha longa demais em %s: %s", part.name, line)
			}
			if strings.HasPrefix(line, "mirv_cmd addAtTick") && strings.Count(line, `"`) != 2 {
				t.Fatalf("mirv_cmd com aspas aninhadas em %s: %s", part.name, line)
			}
		}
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
