package main

import (
	"os"
	"testing"
)

// Integration check against a real demo, opt-in via env var so CI and
// other machines without the file still pass:
//
//	CS2CLIPEI_TEST_DEMO=/path/to/demo.dem go test -run TestParseRealDemo
func TestParseRealDemo(t *testing.T) {
	path := os.Getenv("CS2CLIPEI_TEST_DEMO")
	if path == "" {
		t.Skip("CS2CLIPEI_TEST_DEMO not set")
	}
	s, err := parseDemo(path)
	if err != nil {
		t.Fatal(err)
	}
	if s.Map == "" || len(s.Players) == 0 || len(s.Kills) == 0 || len(s.Rounds) == 0 {
		t.Fatalf("incomplete summary: map=%q players=%d kills=%d rounds=%d",
			s.Map, len(s.Players), len(s.Kills), len(s.Rounds))
	}
	t.Logf("map=%s rounds=%d kills=%d top=%s %d/%d entityId=%d", s.Map, len(s.Rounds), len(s.Kills),
		s.Players[0].Name, s.Players[0].Kills, s.Players[0].Deaths, s.Players[0].EntityID)
	if s.Players[0].EntityID <= 0 {
		t.Fatal("top player EntityID not captured (needed for mirv_script_spec_lock)")
	}
	// Mapa de kills: quase toda kill precisa de posição plausível
	// (dentro dos limites jogáveis de qualquer mapa oficial).
	withPos := 0
	for _, k := range s.Kills {
		if !k.HasPos {
			continue
		}
		withPos++
		for _, v := range []float64{k.AttackerX, k.AttackerY, k.VictimX, k.VictimY} {
			if v < -8000 || v > 8000 {
				t.Fatalf("kill position out of plausible map bounds: %+v", k)
			}
		}
		if k.AttackerTeam == "" && k.VictimTeam == "" {
			t.Fatalf("kill without teams: %+v", k)
		}
	}
	t.Logf("kills with position: %d/%d", withPos, len(s.Kills))
	if withPos < len(s.Kills)*9/10 {
		t.Fatalf("too few kills with position: %d/%d", withPos, len(s.Kills))
	}
}
