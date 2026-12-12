package main

import (
	"os"
	"testing"

	"github.com/yanwend11/cs2-clipei/core/sequences"
)

// Prova com a demo real do Yan (só roda com CS2CLIPEI_DEMO_PROOF=1):
// planeja o POV do inimigo para os clips do jogador e confere
// vítima/janela de cada um.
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
	planned, skipped := 0, 0
	for _, seq := range seqs {
		vp, why := planVictim(entry, seq, player.SteamID)
		if why != "" {
			skipped++
			t.Logf("%s round %d: sem replay (%s)", seq.ID, seq.Round, why)
			continue
		}
		planned++
		if vp.StartTick >= vp.KillTick || vp.EndTick <= vp.KillTick {
			t.Fatalf("%s: janela %d-%d não contém a morte %d", seq.ID, vp.StartTick, vp.EndTick, vp.KillTick)
		}
		t.Logf("%s round %d: vítima %s (%s%s) tick %d, janela %d-%d (%.2fs), spec %s",
			seq.ID, seq.Round, vp.Victim.Name, vp.Weapon, map[bool]string{true: " HS", false: ""}[vp.Headshot],
			vp.KillTick, vp.StartTick, vp.EndTick, float64(vp.EndTick-vp.StartTick)/sum.TickRate,
			specCommand(vp.Victim.Name, vp.Victim.SteamID, vp.Victim.EntityID))
	}
	t.Logf("clips=%d com replay=%d sem=%d", len(seqs), planned, skipped)
	if planned == 0 {
		t.Fatal("nenhum replay planejado na demo real")
	}
}
