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
	// Placar por time (winnerTeam) e sem pseudo-jogadores.
	team1, team2 := 0, 0
	for _, r := range s.Rounds {
		switch r.WinnerTeam {
		case "team1":
			team1++
		case "team2":
			team2++
		}
	}
	t.Logf("placar por time: %d-%d, jogadores=%d", team1, team2, len(s.Players))
	if team1+team2 == 0 {
		t.Fatal("nenhum round com winnerTeam (placar por time quebrado)")
	}
	for _, pl := range s.Players {
		if isPseudoPlayer(pl.Name) {
			t.Fatalf("pseudo-jogador na lista: %q", pl.Name)
		}
	}
	// Selos do kill feed (v0.46.0): flags oficiais + airborne
	// inferido. Só plausibilidade: nenhuma flag em toda kill,
	// e headshot existe numa partida real.
	var hs, pen, ns, smoke, blind, air, flash int
	for _, k := range s.Kills {
		if k.Headshot {
			hs++
		}
		if k.PenetratedObjects > 0 {
			pen++
		}
		if k.NoScope {
			ns++
		}
		if k.ThroughSmoke {
			smoke++
		}
		if k.AttackerBlind {
			blind++
		}
		if k.Airborne {
			air++
		}
		if k.AssistedFlash {
			flash++
		}
	}
	t.Logf("selos: hs=%d varado=%d noscope=%d smoke=%d blind=%d noAr(inferido)=%d flashAssist=%d",
		hs, pen, ns, smoke, blind, air, flash)
	if hs == 0 {
		t.Fatal("nenhum headshot numa partida real — flag quebrada")
	}
	for nome, n := range map[string]int{"varado": pen, "noscope": ns, "smoke": smoke, "blind": blind, "noAr": air} {
		if n == len(s.Kills) {
			t.Fatalf("flag %s em todas as kills — leitura errada", nome)
		}
	}
	t.Logf("kills with position: %d/%d", withPos, len(s.Kills))
	if withPos < len(s.Kills)*9/10 {
		t.Fatalf("too few kills with position: %d/%d", withPos, len(s.Kills))
	}
}

func TestWinnerTeamIdentityAcrossHalftime(t *testing.T) {
	// Time A começa de CT e vence 8 rounds no 1º tempo; depois da
	// troca (A de T) vence mais 5: placar real 13:6. Somar por
	// LADO daria CT=9, T=10 — o bug reportado.
	type win struct {
		side    string
		swapped bool
	}
	var wins []win
	for i := 0; i < 8; i++ {
		wins = append(wins, win{"CT", false}) // A vence de CT
	}
	for i := 0; i < 4; i++ {
		wins = append(wins, win{"T", false}) // B vence de T
	}
	for i := 0; i < 5; i++ {
		wins = append(wins, win{"T", true}) // A vence de T (2º tempo)
	}
	for i := 0; i < 2; i++ {
		wins = append(wins, win{"CT", true}) // B vence de CT (2º tempo)
	}
	a, b := 0, 0
	for _, w := range wins {
		switch winnerTeamIdentity(w.side, w.swapped) {
		case "A":
			a++
		case "B":
			b++
		default:
			t.Fatalf("identidade vazia para %+v", w)
		}
	}
	if a != 13 || b != 6 {
		t.Errorf("placar por time = %d:%d, want 13:6", a, b)
	}
	if got := winnerTeamIdentity("", false); got != "" {
		t.Errorf("sem vencedor = %q, want vazio", got)
	}
}

func TestIsPseudoPlayer(t *testing.T) {
	for _, name := range []string{"Operator", "operator", " DemoRecorder ", "GOTV"} {
		if !isPseudoPlayer(name) {
			t.Errorf("%q deveria ser pseudo-jogador", name)
		}
	}
	for _, name := range []string{"JogadorTeste", "OperatorX", ""} {
		if isPseudoPlayer(name) {
			t.Errorf("%q não deveria ser pseudo-jogador", name)
		}
	}
}
