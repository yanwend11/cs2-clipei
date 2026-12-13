package main

import (
	"os"
	"testing"

	"github.com/yanwend11/cs2-clipei/core/sequences"
)

// Prova com a demo real do Yan (só roda com CS2CLIPEI_DEMO_PROOF=1):
// planeja o POV do inimigo para os clips do jogador — TODAS as
// vítimas, na ordem das kills — e confere o plano de segmentos
// da sessão única (clip, vítimas, próximo clip).
func TestVictimPlanRealDemo(t *testing.T) {
	if os.Getenv("CS2CLIPEI_DEMO_PROOF") == "" {
		t.Skip("prova manual com a demo real")
	}
	sum, err := parseDemo("../demos/e2e-2026-12-12/demo.dem")
	if err != nil {
		t.Fatal(err)
	}
	entry := LibraryEntry{Summary: sum}
	var player Player
	for _, p := range sum.Players {
		if p.Kills > player.Kills {
			player = p
		}
	}
	if player.SteamID == "" {
		t.Fatal("jogador não encontrado")
	}
	var kills []sequences.Kill
	for _, k := range sum.Kills {
		kills = append(kills, sequences.Kill{Tick: k.Tick, AttackerSteamID: k.AttackerSteamID, Round: k.Round})
	}
	seqs := sequences.Generate(kills, player.SteamID, sum.TickRate, sum.DurationTicks, sequences.DefaultOptions())
	planned, skipped, multi := 0, 0, 0
	for _, seq := range seqs {
		plans, reasons := planVictims(entry, seq, player.SteamID)
		for _, why := range reasons {
			skipped++
			t.Logf("%s round %d: kill sem replay (%s)", seq.ID, seq.Round, why)
		}
		if len(plans) > 1 {
			multi++
		}
		for _, vp := range plans {
			planned++
			if vp.StartTick >= vp.KillTick || vp.EndTick <= vp.KillTick {
				t.Fatalf("%s: janela %d-%d não contém a morte %d", seq.ID, vp.StartTick, vp.EndTick, vp.KillTick)
			}
			t.Logf("%s round %d vítima %d/%d: %s (%s%s) tick %d, janela %d-%d (%.2fs), spec %s",
				seq.ID, seq.Round, vp.Index, len(plans), vp.Victim.Name, vp.Weapon, map[bool]string{true: " HS", false: ""}[vp.Headshot],
				vp.KillTick, vp.StartTick, vp.EndTick, float64(vp.EndTick-vp.StartTick)/sum.TickRate,
				specCommand(vp.Victim.Name, vp.Victim.SteamID, vp.Victim.EntityID))
		}
	}
	// Plano de segmentos da sessão única, na ordem de gravação.
	a := &App{}
	jobs := make([]*Job, len(seqs))
	for i := range jobs {
		jobs[i] = &Job{ID: seqs[i].ID}
	}
	segments, _ := a.buildSessionSegments(jobs, BatchRenderRequest{
		PlayerName: player.Name, PlayerSteamID: player.SteamID, PlayerEntityID: player.EntityID,
		Sequences: seqs,
	}, entry, true)
	victimSegs := 0
	for i, seg := range segments {
		kind := "clip"
		if seg.Victim {
			kind = "POV inimigo " + seg.VictimName
			victimSegs++
		}
		t.Logf("segmento %d/%d: %s %s ticks %d-%d", i+1, len(segments), kind, seg.Seq.ID, seg.Seq.StartTick, seg.Seq.EndTick)
	}
	t.Logf("clips=%d replays=%d kills sem replay=%d clips multi-kill=%d segmentos=%d (vitimas=%d)",
		len(seqs), planned, skipped, multi, len(segments), victimSegs)
	if planned == 0 || victimSegs != planned || len(segments) != len(seqs)+planned {
		t.Fatal("plano de segmentos não bate com os replays planejados")
	}
}
