package main

import (
	"os"
	"strings"
	"testing"

	"github.com/yanwend11/cs2-clipei/core/sequences"
)

// Seleção multi-jogador (v0.45.0): clips de dois jogadores, IDs
// de sequência repetidos entre eles, janelas sobrepostas — o
// plano da sessão única trava a câmera no dono de cada clip.
func TestMultiPlayerSegments(t *testing.T) {
	a := &App{}
	jobs := []*Job{{ID: "job-1"}, {ID: "job-2"}, {ID: "job-3"}}
	req := BatchRenderRequest{Clips: []ClipSelection{
		{PlayerSteamID: "111", PlayerName: "jogador", PlayerEntityID: 3,
			Sequence: sequences.Sequence{ID: "seq-001", Round: 2, StartTick: 1600, EndTick: 3000, Events: []int{2000}}},
		{PlayerSteamID: "222", PlayerName: "vitima1", PlayerEntityID: 7,
			Sequence: sequences.Sequence{ID: "seq-001", Round: 2, StartTick: 1800, EndTick: 2900, Events: []int{2700}}},
		{PlayerSteamID: "111", PlayerName: "jogador", PlayerEntityID: 3,
			Sequence: sequences.Sequence{ID: "seq-002", Round: 2, StartTick: 5000, EndTick: 5600, Events: []int{5300}}},
	}}
	if !req.multiPlayer() || req.playerNames() != "jogador + vitima1" {
		t.Fatalf("multiPlayer/playerNames errados: %v %q", req.multiPlayer(), req.playerNames())
	}
	clips := req.clips()
	if clips[0].Sequence.ID == clips[1].Sequence.ID {
		t.Fatalf("IDs repetidos não foram desambiguados: %s", clips[1].Sequence.ID)
	}
	segments, _ := a.buildSessionSegments(jobs, req, victimEntry(), false)
	if len(segments) != 3 {
		t.Fatalf("segmentos=%d, esperava 3: %+v", len(segments), segments)
	}
	// Ordem cronológica de gravação, dono certo em cada segmento.
	wantOwners := []string{"jogador", "vitima1", "jogador"}
	for i, want := range wantOwners {
		if segments[i].PlayerName != want || segments[i].Victim {
			t.Fatalf("segmento %d dono=%q victim=%v, esperava %q", i, segments[i].PlayerName, segments[i].Victim, want)
		}
	}
	if !strings.Contains(segments[0].Spec, "spec_player 4") ||
		!strings.Contains(segments[1].Spec, "spec_player 8") {
		t.Fatalf("spec por jogador errado: %q / %q", segments[0].Spec, segments[1].Spec)
	}
	// Com POV do inimigo, cada clip planeja as vítimas do SEU dono.
	segments, _ = a.buildSessionSegments(jobs, req, victimEntry(), true)
	victims := 0
	for _, seg := range segments {
		if seg.Victim {
			victims++
		}
	}
	// jogador mata vitima1 (2000); vitima1 mata jogador (2700).
	if victims != 2 {
		t.Fatalf("replays de vítima=%d, esperava 2 (um por dono): %+v", victims, segments)
	}
	// Legado de um jogador só continua normalizando.
	legacy := BatchRenderRequest{PlayerName: "jogador", PlayerSteamID: "111",
		Sequences: []sequences.Sequence{{ID: "seq-001"}}}
	if legacy.multiPlayer() || len(legacy.clips()) != 1 ||
		legacy.clips()[0].PlayerName != "jogador" {
		t.Fatalf("legado quebrou: %+v", legacy.clips())
	}
}

// Prova com a demo real do Yan (CS2CLIPEI_DEMO_PROOF=1): seleção
// dos dois jogadores com mais kills, plano de segmentos da
// sessão única com câmera por dono.
func TestMultiPlayerRealDemo(t *testing.T) {
	if os.Getenv("CS2CLIPEI_DEMO_PROOF") == "" {
		t.Skip("prova manual com a demo real")
	}
	sum, err := parseDemo("../demos/e2e-2026-12-12/demo.dem")
	if err != nil {
		t.Fatal(err)
	}
	entry := LibraryEntry{Summary: sum}
	players := append([]Player{}, sum.Players...)
	for i := 0; i < len(players); i++ {
		for j := i + 1; j < len(players); j++ {
			if players[j].Kills > players[i].Kills {
				players[i], players[j] = players[j], players[i]
			}
		}
	}
	if len(players) < 2 {
		t.Fatal("demo com menos de 2 jogadores")
	}
	var kills []sequences.Kill
	for _, k := range sum.Kills {
		kills = append(kills, sequences.Kill{Tick: k.Tick, AttackerSteamID: k.AttackerSteamID, Round: k.Round})
	}
	var clips []ClipSelection
	for _, p := range players[:2] {
		seqs := sequences.Generate(kills, p.SteamID, sum.TickRate, sum.DurationTicks, sequences.DefaultOptions())
		if len(seqs) == 0 {
			t.Fatalf("jogador %s sem sequências", p.Name)
		}
		for _, seq := range seqs[:min(3, len(seqs))] {
			clips = append(clips, ClipSelection{
				PlayerSteamID: p.SteamID, PlayerName: p.Name,
				PlayerEntityID: p.EntityID, Sequence: seq,
			})
		}
		t.Logf("jogador %s (%d kills): %d clips selecionados", p.Name, p.Kills, min(3, len(seqs)))
	}
	req := BatchRenderRequest{Clips: clips}
	jobs := make([]*Job, len(clips))
	for i := range jobs {
		jobs[i] = &Job{ID: clips[i].Sequence.ID}
	}
	a := &App{}
	segments, _ := a.buildSessionSegments(jobs, req, entry, false)
	if len(segments) != len(clips) {
		t.Fatalf("segmentos=%d, clips=%d", len(segments), len(clips))
	}
	owners := map[string]int{}
	for i, seg := range segments {
		owners[seg.PlayerName]++
		t.Logf("segmento %d/%d: %s round %d ticks %d-%d spec %s",
			i+1, len(segments), seg.PlayerName, seg.Seq.Round,
			seg.Seq.StartTick, seg.Seq.EndTick, seg.Spec)
	}
	if len(owners) != 2 {
		t.Fatalf("donos no plano=%v, esperava 2 jogadores", owners)
	}
}
