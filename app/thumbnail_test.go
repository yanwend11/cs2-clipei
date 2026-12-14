package main

// Testes da miniatura automática + título/descrição do YouTube
// (v0.30.0): escolha da melhor kill pelo metadado, fallback sem
// metadado, textos só com dado real, desenho 1280x720, geração
// com FFmpeg sintético, sugestão a partir do sidecar e envio da
// miniatura via thumbnails.set (mock local, incl. recusa).

import (
	"context"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yanwend11/cs2-clipei/core/sequences"
)

func writeMetaClip(t *testing.T, dir, name string, meta ClipMeta) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte("fake"), 0o644); err != nil {
		t.Fatal(err)
	}
	meta.Version = 1
	if err := writeClipMeta(p, meta); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestPickBestKillPrefersMultiKill(t *testing.T) {
	dir := t.TempDir()
	single := writeMetaClip(t, dir, "a.mp4", ClipMeta{
		Map: "de_mirage", Player: "jogador", Round: 3,
		Kills: []ClipKillMeta{{Offset: 4, Weapon: "AWP", Headshot: true}},
	})
	multi := writeMetaClip(t, dir, "b.mp4", ClipMeta{
		Map: "de_dust2", Player: "jogador", Round: 12,
		Kills: []ClipKillMeta{
			{Offset: 2, Weapon: "AK-47"},
			{Offset: 4, Weapon: "AK-47", Headshot: true},
			{Offset: 6, Weapon: "AK-47"},
			{Offset: 8, Weapon: "AK-47", Headshot: true},
		},
	})
	pick := pickBestKill([]string{single, multi}, []float64{10, 12})
	if pick.ClipIndex != 1 || pick.Label != "4K" {
		t.Fatalf("pick = %+v, esperava clip 1 (4K)", pick)
	}
	if pick.Offset < 8 || pick.Offset > 8.3 {
		t.Errorf("offset %.2f, esperava ~8,12 (última kill + respiro)", pick.Offset)
	}
	kicker, line1, line2, sub := thumbnailTexts(pick, multi)
	if kicker != "DUST II · ROUND 12" || line1 != "4K" || line2 != "JOGADOR" {
		t.Errorf("textos: %q %q %q", kicker, line1, line2)
	}
	if !strings.Contains(sub, "AK-47") || !strings.Contains(sub, "4 kills") {
		t.Errorf("sub: %q", sub)
	}
}

func TestPickBestKillKnifeAndFallback(t *testing.T) {
	dir := t.TempDir()
	knife := writeMetaClip(t, dir, "faca.mp4", ClipMeta{
		Map: "de_ancient", Player: "jogador", Round: 1,
		Kills: []ClipKillMeta{{Offset: 3, Weapon: "Knife"}},
	})
	pick := pickBestKill([]string{knife}, []float64{8})
	if pick.Label != "FACA!" {
		t.Errorf("label faca: %q", pick.Label)
	}
	// Sem metadado: clip mais longo, frame representativo.
	a := filepath.Join(dir, "de_mirage_jogador_round01_seq-001.mp4")
	b := filepath.Join(dir, "video.mp4")
	pick = pickBestKill([]string{a, b}, []float64{5, 20})
	if pick.ClipIndex != 1 || pick.Offset != 8 || pick.Label != "FRAGMOVIE" {
		t.Errorf("fallback: %+v", pick)
	}
	kicker, _, line2, _ := thumbnailTexts(pick, b)
	if kicker != "CS2-CLIPEI" || line2 != "FRAGMOVIE" {
		t.Errorf("textos fallback: %q %q", kicker, line2)
	}
	// Nome padrão do app entrega mapa/jogador mesmo sem metadado.
	kicker, _, line2, _ = thumbnailTexts(bestKillPick{Label: "FRAGMOVIE"}, a)
	if kicker != "MIRAGE" || line2 != "JOGADOR" {
		t.Errorf("textos pelo nome: %q %q", kicker, line2)
	}
}

func TestBuildClipMetaMatchFacts(t *testing.T) {
	entry := LibraryEntry{Summary: DemoSummary{
		Map: "de_mirage", TickRate: 64,
		Players: []Player{
			{SteamID: "1", Name: "jogador", Team: "T", Kills: 21, Deaths: 14, Assists: 5},
			{SteamID: "2", Name: "outro", Team: "CT", Kills: 10, Deaths: 18, Assists: 3},
		},
		Rounds: []Round{
			{Number: 1, WinnerTeam: "team1"}, {Number: 2, WinnerTeam: "team2"},
			{Number: 3, WinnerTeam: "team2"}, {Number: 4, WinnerTeam: "team1"},
			{Number: 5, WinnerTeam: "team2"},
		},
		Kills: []Kill{{Tick: 640, AttackerSteamID: "1", VictimSteamID: "2",
			Weapon: "AK-47", Headshot: true}},
	}}
	meta := buildClipMeta(entry, sequences.Sequence{Round: 2, StartTick: 320, EndTick: 960}, "1", "")
	// Jogador terminou de T = team2: placar 3-2 para ele.
	if !meta.HasScore || meta.TeamScore != 3 || meta.OpponentScore != 2 {
		t.Errorf("placar: %+v", meta)
	}
	if !meta.HasPlayerStats || meta.PlayerKills != 21 || meta.PlayerDeaths != 14 || meta.PlayerAssists != 5 {
		t.Errorf("K/D/A: %+v", meta)
	}
	if len(meta.Kills) != 1 || meta.Kills[0].Offset != 5 {
		t.Errorf("kills: %+v", meta.Kills)
	}
}

func TestSuggestYoutubeTextsRealDataOnly(t *testing.T) {
	meta := compilationMeta{Version: 1, Title: "MEU CANAL", Clips: 3,
		ClipMetas: []ClipMeta{
			{Map: "de_mirage", Player: "jogador", Round: 12, HasScore: true,
				TeamScore: 13, OpponentScore: 9, HasPlayerStats: true,
				PlayerKills: 21, PlayerDeaths: 14, PlayerAssists: 5,
				Kills: []ClipKillMeta{{Weapon: "AK-47", Headshot: true}, {Weapon: "AK-47"},
					{Weapon: "AK-47"}, {Weapon: "AK-47", Headshot: true}}},
			{Map: "de_mirage", Player: "jogador", Round: 15, HasScore: true,
				TeamScore: 13, OpponentScore: 9, HasPlayerStats: true,
				PlayerKills: 21, PlayerDeaths: 14, PlayerAssists: 5,
				Kills: []ClipKillMeta{{Weapon: "AWP", Headshot: true}}},
		},
		ClipNames: []string{"de_mirage_jogador_round03_seq-001.mp4"},
		Best: &bestKillPickJSON{Map: "de_mirage", Player: "jogador", Round: 12,
			Weapon: "AK-47", Headshot: true, Kills: 4, Label: "4K"},
	}
	title, desc, tags := suggestYoutubeTexts(aggregateFacts(meta))
	if title != "jogador 4K no Mirage (13–9) | Fragmovie CS2" {
		t.Errorf("título: %q", title)
	}
	for _, want := range []string{"placar 13–9", "K/D/A 21/14/5", "K/D 1,50",
		"3 clips · 5 kills (3 headshots)", "Melhor jogada: 4K de AK-47 no Mirage, round 12",
		"#CS2", "#Mirage"} {
		if !strings.Contains(desc, want) {
			t.Errorf("descrição sem %q:\n%s", want, desc)
		}
	}
	if strings.Count(desc, "Partida:") != 1 {
		t.Errorf("partida duplicada na descrição:\n%s", desc)
	}
	if !strings.Contains(tags, "mirage") || !strings.Contains(tags, "jogador") {
		t.Errorf("tags: %q", tags)
	}
	// Sem dado nenhum: nada de placar/K-D inventado.
	title, desc, _ = suggestYoutubeTexts(compilationFacts{})
	if title != "Fragmovie CS2" || strings.Contains(desc, "placar") || strings.Contains(desc, "K/D") {
		t.Errorf("sem dados: %q\n%s", title, desc)
	}
	// Título respeita os 100 caracteres.
	long := compilationFacts{Player: strings.Repeat("jogadorlongo", 12),
		Maps: []string{"Mirage"}}
	if title, _, _ = suggestYoutubeTexts(long); len([]rune(title)) > 100 {
		t.Errorf("título longo demais: %d", len([]rune(title)))
	}
}

func TestDrawThumbnail(t *testing.T) {
	if findIntroFont() == "" {
		t.Skip("sem fonte do sistema")
	}
	frame := image.NewNRGBA(image.Rect(0, 0, 1280, 720))
	for y := 0; y < 720; y++ {
		for x := 0; x < 1280; x++ {
			frame.SetNRGBA(x, y, color.NRGBA{uint8(x / 5), uint8(y / 3), 120, 255})
		}
	}
	img, err := drawThumbnail(frame, "MIRAGE · ROUND 12", "4K", "JOGADOR", "AK-47 · headshot")
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds().Dx() != thumbW || img.Bounds().Dy() != thumbH {
		t.Fatalf("dimensões %v", img.Bounds())
	}
	// Play esmeralda no canto inferior direito e barra esmeralda.
	if c := img.NRGBAAt(thumbW-118+40, thumbH-112); c != introAccent {
		t.Errorf("play: %v", c)
	}
	if c := img.NRGBAAt(70, thumbH-80); c != introAccent {
		t.Errorf("barra: %v", c)
	}
}

func TestGenerateThumbnailAndSuggestionSynthetic(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg não disponível")
	}
	if findIntroFont() == "" {
		t.Skip("sem fonte do sistema")
	}
	t.Setenv("CS2CLIPEI_FFMPEG", ffmpeg)
	dir := t.TempDir()
	clip := filepath.Join(dir, "de_mirage_jogador_round12_seq-001.mp4")
	cmd := exec.Command(ffmpeg, "-y", "-f", "lavfi",
		"-i", "testsrc2=size=1280x720:rate=30:duration=6",
		"-c:v", "libx264", "-pix_fmt", "yuv420p", clip)
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("clip sintético: %v\n%s", err, b)
	}
	meta := ClipMeta{Version: 1, Map: "de_mirage", Player: "jogador", Round: 12,
		HasScore: true, TeamScore: 13, OpponentScore: 9,
		HasPlayerStats: true, PlayerKills: 21, PlayerDeaths: 14, PlayerAssists: 5,
		Kills: []ClipKillMeta{{Offset: 2, Weapon: "AK-47"}, {Offset: 3, Weapon: "AK-47", Headshot: true},
			{Offset: 4, Weapon: "AK-47"}, {Offset: 5, Weapon: "AK-47", Headshot: true}}}
	if err := writeClipMeta(clip, meta); err != nil {
		t.Fatal(err)
	}
	video := filepath.Join(dir, "compilacao-teste.mp4")
	if err := os.WriteFile(video, []byte("fake"), 0o644); err != nil {
		t.Fatal(err)
	}
	thumb, pick, err := generateCompilationThumbnail(context.Background(),
		video, "MEU CANAL", []string{clip}, []float64{6})
	if err != nil {
		t.Fatal(err)
	}
	if thumb != thumbnailPathFor(video) || pick.Label != "4K" {
		t.Fatalf("thumb=%q pick=%+v", thumb, pick)
	}
	f, err := os.Open(thumb)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := png.DecodeConfig(f)
	_ = f.Close()
	if err != nil || cfg.Width != 1280 || cfg.Height != 720 {
		t.Fatalf("PNG %dx%d err=%v", cfg.Width, cfg.Height, err)
	}
	if err := writeCompilationMeta(video, "MEU CANAL", []string{clip}, thumb, pick, ""); err != nil {
		t.Fatal(err)
	}
	sug := (&App{}).YoutubeSuggestion(video)
	if sug.ThumbnailPath != thumb || !strings.HasPrefix(sug.ThumbnailPreview, "data:image/jpeg;base64,") {
		t.Errorf("sugestão miniatura: %+v", sug)
	}
	if !strings.Contains(sug.Title, "4K") || !strings.Contains(sug.Description, "13–9") {
		t.Errorf("sugestão textos: %q\n%s", sug.Title, sug.Description)
	}
}

func TestUploadYoutubeThumbnailMock(t *testing.T) {
	dir := t.TempDir()
	thumb := filepath.Join(dir, "video-miniatura.png")
	// PNG válido pequeno.
	img := image.NewNRGBA(image.Rect(0, 0, 1280, 720))
	f, _ := os.Create(thumb)
	_ = png.Encode(f, img)
	_ = f.Close()

	var gotVideoID, gotCT, gotAuth string
	var gotBytes int
	fail := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotVideoID = r.URL.Query().Get("videoId")
		gotCT = r.Header.Get("Content-Type")
		gotAuth = r.Header.Get("Authorization")
		b, _ := io.ReadAll(r.Body)
		gotBytes = len(b)
		if fail {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"error":{"message":"sem verificação"}}`))
			return
		}
		_, _ = w.Write([]byte(`{"kind":"youtube#thumbnailSetResponse"}`))
	}))
	defer srv.Close()
	old := youtubeThumbnailURL
	youtubeThumbnailURL = srv.URL
	defer func() { youtubeThumbnailURL = old }()

	if err := uploadYoutubeThumbnail(context.Background(), "token-teste", "abc123", thumb); err != nil {
		t.Fatal(err)
	}
	if gotVideoID != "abc123" || gotCT != "image/png" || gotAuth != "Bearer token-teste" || gotBytes == 0 {
		t.Errorf("requisição: id=%q ct=%q auth=%q bytes=%d", gotVideoID, gotCT, gotAuth, gotBytes)
	}
	// Recusa da API vira erro tratável (quem chama degrada).
	fail = true
	if err := uploadYoutubeThumbnail(context.Background(), "token-teste", "abc123", thumb); err == nil ||
		!strings.Contains(err.Error(), "403") {
		t.Errorf("recusa deveria virar erro HTTP 403: %v", err)
	}
	// PNG acima de 2 MB é convertido para JPEG no envio.
	big := filepath.Join(dir, "grande.png")
	noise := image.NewNRGBA(image.Rect(0, 0, 1280, 720))
	seed := uint32(12345)
	for i := range noise.Pix {
		seed = seed*1664525 + 1013904223
		noise.Pix[i] = uint8(seed >> 24)
	}
	for i := 3; i < len(noise.Pix); i += 4 {
		noise.Pix[i] = 255
	}
	f, _ = os.Create(big)
	_ = png.Encode(f, noise)
	_ = f.Close()
	if st, _ := os.Stat(big); st.Size() <= 2_000_000 {
		t.Skipf("ruído comprimiu demais (%d bytes)", st.Size())
	}
	data, ct, err := thumbnailUploadBytes(big)
	if err != nil || ct != "image/jpeg" || len(data) > 2_000_000 {
		t.Errorf("conversão: ct=%q bytes=%d err=%v", ct, len(data), err)
	}
}
