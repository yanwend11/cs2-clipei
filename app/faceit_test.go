package main

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/klauspost/compress/zstd"
)

func TestDemoStateExpiry(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	recent := now.Add(-24 * time.Hour).Unix()
	old := now.Add(-31 * 24 * time.Hour).Unix()
	if got := demoState(recent, true, false, now); got != "available" {
		t.Errorf("recente com demo_url = %q, want available", got)
	}
	if got := demoState(old, true, false, now); got != "expired" {
		t.Errorf(">30 dias = %q, want expired", got)
	}
	if got := demoState(recent, false, false, now); got != "processing" {
		t.Errorf("sem demo_url = %q, want processing", got)
	}
	if got := demoState(old, false, true, now); got != "imported" {
		t.Errorf("importada = %q, want imported", got)
	}
}

func TestFaceitListParsing(t *testing.T) {
	now := time.Now().Unix()
	mux := http.NewServeMux()
	mux.HandleFunc("/players", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-key" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.URL.Query().Get("nickname") != "JogadorTeste" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		fmt.Fprint(w, `{"player_id":"p1","nickname":"JogadorTeste"}`)
	})
	mux.HandleFunc("/players/p1/history", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"items":[
			{"match_id":"m1","status":"FINISHED","started_at":%d,"finished_at":%d,
			 "faceit_url":"https://www.faceit.com/en/{lang}/cs2/room/m1",
			 "teams":{"faction1":{"nickname":"Time A","players":[{"player_id":"p1"}]},"faction2":{"nickname":"Time B","players":[{"player_id":"p2"}]}},
			 "results":{"winner":"faction1","score":{"faction1":13,"faction2":9}}},
			{"match_id":"m2","status":"FINISHED","started_at":%d,"finished_at":%d,
			 "faceit_url":"https://www.faceit.com/en/cs2/room/m2",
			 "teams":{"faction1":{"nickname":"Time C","players":[{"player_id":"p9"}]},"faction2":{"nickname":"Time A","players":[{"player_id":"p1"}]}},
			 "results":{"winner":"faction2","score":{"faction1":7,"faction2":13}}}
		]}`, now-7200, now-3600, now-40*86400, now-40*86400+3600)
	})
	mux.HandleFunc("/matches/m1", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"match_id":"m1","status":"FINISHED","demo_url":["https://example.invalid/demo"],
			"voting":{"map":{"pick":["de_mirage"]}}}`)
	})
	mux.HandleFunc("/matches/m1/stats", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"rounds":[{"teams":[{"players":[
			{"player_id":"p1","player_stats":{"Kills":"21","Deaths":"14"}},
			{"player_id":"p2","player_stats":{"Kills":"3","Deaths":"20"}}]}]}]}`)
	})
	mux.HandleFunc("/matches/m2", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"match_id":"m2","status":"FINISHED","demo_url":[],
			"voting":{"map":{"pick":["de_nuke"]}}}`)
	})
	mux.HandleFunc("/matches/m2/stats", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"rounds":[]}`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	old := faceitAPIBase
	faceitAPIBase = srv.URL
	defer func() { faceitAPIBase = old }()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	app := &App{store: loadStore()}
	res, err := app.ListFaceitMatches("JogadorTeste", "test-key")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Matches) != 2 {
		t.Fatalf("matches = %d, want 2", len(res.Matches))
	}
	m1 := res.Matches[0]
	if m1.MatchID != "m1" || m1.Map != "de_mirage" || m1.Score != "13 : 9" ||
		m1.DemoState != "available" || m1.Kills != 21 || m1.Deaths != 14 ||
		m1.Team1 != "Time A" || m1.Team2 != "Time B" ||
		m1.Score1 != 13 || m1.Score2 != 9 || m1.PlayerFaction != "faction1" ||
		m1.Winner != "faction1" {
		t.Errorf("m1 inesperada: %+v", m1)
	}
	if res.Matches[1].PlayerFaction != "faction2" || res.Matches[1].Team2 != "Time A" {
		t.Errorf("m2 faction/times inesperados: %+v", res.Matches[1])
	}
	if m1.FaceitURL != "https://www.faceit.com/en/cs2/room/m1" {
		t.Errorf("faceitUrl com {lang} não normalizada: %q", m1.FaceitURL)
	}
	if res.Matches[1].DemoState != "expired" {
		t.Errorf("m2 estado = %q, want expired", res.Matches[1].DemoState)
	}
	// Chave inválida -> mensagem clara, sem vazar a chave.
	if _, err := app.ListFaceitMatches("JogadorTeste", "chave-errada"); err == nil ||
		!strings.Contains(err.Error(), "API key inválida") ||
		strings.Contains(err.Error(), "chave-errada") {
		t.Errorf("erro de chave inesperado: %v", err)
	}
}

func writeFakeDemo(t *testing.T, path string, compress string) {
	t.Helper()
	content := append([]byte("PBDEMS2\x00"), bytes.Repeat([]byte{0xAB}, 4096)...)
	var buf bytes.Buffer
	switch compress {
	case "zst":
		zw, _ := zstd.NewWriter(&buf)
		_, _ = zw.Write(content)
		_ = zw.Close()
	case "gz":
		gw := gzip.NewWriter(&buf)
		_, _ = gw.Write(content)
		_ = gw.Close()
	default:
		buf.Write(content)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestExtractDemoFormats(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	dir := t.TempDir()
	for _, ext := range []string{".dem.zst", ".dem.gz", ".dem"} {
		src := filepath.Join(dir, "partida"+ext)
		kind := strings.TrimPrefix(filepath.Ext(ext), ".")
		if ext == ".dem" {
			kind = ""
		}
		writeFakeDemo(t, src, kind)
		dest, err := extractDemo(src, "match-"+kind)
		if err != nil {
			t.Fatalf("%s: %v", ext, err)
		}
		if err := validateDemoHeader(dest); err != nil {
			t.Errorf("%s: header: %v", ext, err)
		}
	}
	// Arquivo que não é demo é rejeitado pelo header.
	bad := filepath.Join(dir, "errado.dem")
	if err := os.WriteFile(bad, []byte("not a demo at all......"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := extractDemo(bad, "match-bad"); err == nil {
		t.Error("header inválido deveria ser rejeitado")
	}
}

func TestIsDemoArchive(t *testing.T) {
	for name, want := range map[string]bool{
		"demo.dem.zst": true, "demo.dem.gz": true, "demo.dem": true,
		"demo.dem.crdownload": false, "demo.zip": false, "demo.dem.part": false,
	} {
		if got := isDemoArchive(name); got != want {
			t.Errorf("isDemoArchive(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestFaceitMatchStatsParsing(t *testing.T) {
	statsJSON := `{"rounds":[{"round_stats":{"Map":"de_mirage","Score":"13 / 9",
		"First Half Score":"7 / 5","Second Half Score":"6 / 4"},
		"teams":[
		 {"team_id":"t2","players":[
		   {"player_id":"p9","nickname":"Rival","player_stats":{"Kills":"17","Deaths":"15","Assists":"4","ADR":"72.5","Headshots %":"44","MVPs":"2"}}]},
		 {"team_id":"t1","players":[
		   {"player_id":"p2","nickname":"Colega","player_stats":{"Kills":"18","Deaths":"15","Assists":"5","ADR":"79.1","Headshots %":"48","MVPs":"3"}},
		   {"player_id":"p1","nickname":"JogadorTeste","player_stats":{"Kills":"21","Deaths":"14","Assists":"6","ADR":"88.4","Headshots %":"52","MVPs":"4"}}]}
		]}]}`
	var resp faceitStatsResp
	if err := json.Unmarshal([]byte(statsJSON), &resp); err != nil {
		t.Fatal(err)
	}
	out := parseFaceitStats("m1", resp, "p1", "Time A", "Time B")
	if out.Map != "de_mirage" || out.Score != "13 / 9" || out.FirstHalf != "7 / 5" || out.SecondHalf != "6 / 4" {
		t.Errorf("round stats inesperadas: %+v", out)
	}
	if out.Player == nil || out.Player.Kills != 21 || out.Player.Deaths != 14 ||
		out.Player.Assists != 6 || out.Player.ADR != 88.4 || out.Player.HSPercent != 52 || out.Player.MVPs != 4 {
		t.Errorf("stats do jogador inesperadas: %+v", out.Player)
	}
	// Time do jogador primeiro, com nome da lista; jogadores por kills.
	if len(out.Teams) != 2 || out.Teams[0].Name != "Time A" || out.Teams[1].Name != "Time B" {
		t.Fatalf("times inesperados: %+v", out.Teams)
	}
	if out.Teams[0].Players[0].Nickname != "JogadorTeste" || !out.Teams[0].Players[0].IsPlayer {
		t.Errorf("ordenação/destaque inesperados: %+v", out.Teams[0].Players)
	}
	// Sem rounds = sem stats (UI mostra erro claro, sem "?" ).
	if empty := parseFaceitStats("mX", faceitStatsResp{}, "p1", "", ""); len(empty.Teams) != 0 {
		t.Errorf("stats vazias deveriam ter 0 times: %+v", empty)
	}
}

func TestFaceitMatchStatsCache(t *testing.T) {
	calls := 0
	mux := http.NewServeMux()
	mux.HandleFunc("/players", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"player_id":"p1","nickname":"JogadorTeste"}`)
	})
	mux.HandleFunc("/matches/m1/stats", func(w http.ResponseWriter, r *http.Request) {
		calls++
		fmt.Fprint(w, `{"rounds":[{"round_stats":{"Map":"de_mirage","Score":"13 / 9"},
			"teams":[{"players":[{"player_id":"p1","nickname":"JogadorTeste",
			"player_stats":{"Kills":"21","Deaths":"14","Assists":"6","ADR":"88.4","Headshots %":"52"}}]}]}]}`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	old := faceitAPIBase
	faceitAPIBase = srv.URL
	defer func() { faceitAPIBase = old }()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	app := &App{store: loadStore()}
	for i := 0; i < 2; i++ {
		out, err := app.GetFaceitMatchStats("m1", "JogadorTeste", "test-key")
		if err != nil {
			t.Fatal(err)
		}
		if out.Player == nil || out.Player.Kills != 21 {
			t.Fatalf("stats inesperadas: %+v", out)
		}
	}
	if calls != 1 {
		t.Errorf("stats buscadas %d vezes, want 1 (cache)", calls)
	}
}

func TestNormalizeFaceitURL(t *testing.T) {
	cases := map[string]string{
		"https://www.faceit.com/en/{lang}/cs2/room/1-abc":     "https://www.faceit.com/en/cs2/room/1-abc",
		"https://www.faceit.com/en/%7Blang%7D/cs2/room/1-abc": "https://www.faceit.com/en/cs2/room/1-abc",
		"https://www.faceit.com/{lang}/cs2/room/1-abc":        "https://www.faceit.com/en/cs2/room/1-abc",
		"https://www.faceit.com/en/cs2/room/1-abc":            "https://www.faceit.com/en/cs2/room/1-abc",
		"  https://www.faceit.com/pt/{lang}/cs2/room/x  ":     "https://www.faceit.com/pt/en/cs2/room/x",
	}
	for in, want := range cases {
		if got := normalizeFaceitURL(in); got != want {
			t.Errorf("normalizeFaceitURL(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestIsPartialDemoDownload(t *testing.T) {
	for name, want := range map[string]bool{
		"demo.dem.zst.crdownload": true,
		"demo.dem.gz.part":        true,
		"demo.dem.download":       true,
		"demo.dem.zst":            false,
		"arquivo.zip.crdownload":  false,
		"demo.crdownload":         false,
	} {
		if got := isPartialDemoDownload(name); got != want {
			t.Errorf("isPartialDemoDownload(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestDedupeExistingDirs(t *testing.T) {
	dir := t.TempDir()
	other := t.TempDir()
	got := dedupeExistingDirs([]string{dir, dir, filepath.Join(dir, "nao-existe"), other, ""})
	if len(got) != 2 || got[0] != dir || got[1] != other {
		t.Errorf("dedupeExistingDirs = %v, want [%s %s]", got, dir, other)
	}
}

func TestSnapshotPartialAndFinal(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "m.dem.zst.crdownload"), []byte("12345"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "m.dem.zst"), []byte("123"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := snapshotPartialDownloads([]string{dir}); len(got) != 1 {
		t.Errorf("parciais = %v, want 1 arquivo", got)
	}
	if got := snapshotDemoFiles([]string{dir}); len(got) != 1 {
		t.Errorf("finais = %v, want 1 arquivo", got)
	}
}
