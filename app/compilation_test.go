package main

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseClipName(t *testing.T) {
	cases := []struct{ name, mapName, player string }{
		{"de_dust2_jogador_round03_seq-001.mp4", "de_dust2", "jogador"},
		{"cs2-clipei-de_mirage-jogador-2026-12-11_1504.mp4", "de_mirage", "jogador"},
		{"video-qualquer.mp4", "", ""},
	}
	for _, c := range cases {
		m, p := parseClipName(c.name)
		if m != c.mapName || p != c.player {
			t.Errorf("%s: got %q/%q want %q/%q", c.name, m, p, c.mapName, c.player)
		}
	}
}

func TestCompilationTotal(t *testing.T) {
	durs := []float64{10, 20, 30}
	cut := CompilationRequest{Transition: "corte"}
	if got := compilationTotal(durs, cut, 1.2); got != 60 {
		t.Errorf("corte: %v", got)
	}
	fade := CompilationRequest{Transition: "fade", TransitionSec: 0.5}
	if got := compilationTotal(durs, fade, 1.2); got != 59 {
		t.Errorf("fade: %v", got)
	}
	// Cartões legados não somam mais tempo (removidos na v0.27.0).
	withCards := CompilationRequest{Transition: "fade", TransitionSec: 0.5, Intro: true, Outro: true}
	if got := compilationTotal(durs, withCards, 1.2); got != 59 {
		t.Errorf("cards legados deveriam ser ignorados: %v", got)
	}
}

func TestNormalizeCompilation(t *testing.T) {
	s := defaultSettings()
	req := normalizeCompilation(CompilationRequest{Transition: "xpto", TextPosition: "inicio", Intro: true, Outro: true}, s)
	if req.Transition != "fade" || req.TextPosition != "nenhum" || req.Intro || req.Outro || req.TransitionSec != 0.4 {
		t.Errorf("defaults/legado: %+v", req)
	}
	// Preset vazio (padrão antigo) migra para fragmovie; desligado
	// explícito é respeitado.
	if req.Preset != "fragmovie" {
		t.Errorf("preset vazio deveria virar fragmovie: %q", req.Preset)
	}
	if got := normalizeCompilation(CompilationRequest{Preset: "desligado"}, s).Preset; got != "desligado" {
		t.Errorf("desligado explícito: %q", got)
	}
	req = normalizeCompilation(CompilationRequest{Transition: "blur", TransitionSec: 9}, s)
	if req.TransitionSec != 2 {
		t.Errorf("clamp: %v", req.TransitionSec)
	}
}

func TestCompilationFilterFadeMusicSemTextoBasico(t *testing.T) {
	s := defaultSettings()
	req := CompilationRequest{
		Title: "MEU CANAL", Transition: "fade", TransitionSec: 0.4,
		MusicVolume: 20, MusicDucking: true, TextPosition: "inicio",
	}
	plan := compilationPlan{
		Clips: []string{"a.mp4", "b.mp4"}, Durations: []float64{10, 12},
		HasAudio: []bool{true, false}, MusicPath: "musica.mp3",
		TotalSec: 21.6,
	}
	fc := compilationFilterComplex(req, s, plan)
	for _, want := range []string{
		"scale=1920:1080:force_original_aspect_ratio=increase:flags=lanczos,crop=1920:1080",
		"xfade=transition=fade:duration=0.400:offset=9.600",
		"acrossfade=d=0.400",
		"anullsrc",                          // clip sem áudio ganha silêncio
		"[2:a]atrim=start=0.000:end=21.600", // música é a entrada depois dos clips
		"sidechaincompress", "loudnorm=I=-14",
	} {
		if !strings.Contains(fc, want) {
			t.Errorf("filtro sem %q:\n%s", want, fc)
		}
	}
	// Regressão v0.27.0: nenhum drawtext básico, mesmo com título
	// e TextPosition legado ligados no pedido.
	if strings.Contains(fc, "drawtext") {
		t.Errorf("filtro com drawtext básico:\n%s", fc)
	}
	args := compilationArgs(req, s, plan, "out.mp4")
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "-stream_loop -1 -i musica.mp3") {
		t.Errorf("args sem loop de música: %s", joined)
	}
	if strings.Count(joined, "-i ") != 3 {
		t.Errorf("esperava 3 entradas: %s", joined)
	}
}

func TestCompilationFilterCutNoMusic(t *testing.T) {
	s := defaultSettings()
	req := CompilationRequest{Transition: "corte", TextPosition: "nenhum"}
	plan := compilationPlan{
		Clips:     []string{"a.mp4", "b.mp4", "c.mp4"},
		Durations: []float64{5, 5, 5}, HasAudio: []bool{true, true, true},
		TotalSec: 15,
	}
	fc := compilationFilterComplex(req, s, plan)
	if !strings.Contains(fc, "concat=n=3:v=1:a=1") {
		t.Errorf("corte seco deveria usar concat:\n%s", fc)
	}
	if strings.Contains(fc, "xfade") || strings.Contains(fc, "sidechain") {
		t.Errorf("corte sem música não deveria ter xfade/ducking:\n%s", fc)
	}
}

// Sintético com FFmpeg real: 2 clips de resoluções/fps diferentes
// (um sem áudio) + música curta -> compilação 16:9 válida.
func TestCompilationSynthetic(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg não disponível")
	}
	if ffprobe, err := exec.LookPath("ffprobe"); err == nil {
		t.Setenv("CS2CLIPEI_FFMPEG", ffmpeg)
		t.Setenv("CS2CLIPEI_FFPROBE", ffprobe)
	}
	dir := t.TempDir()
	mk := func(name string, args ...string) string {
		p := filepath.Join(dir, name)
		cmd := exec.Command(ffmpeg, append([]string{"-y"}, append(args, p)...)...)
		if b, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("gerar %s: %v\n%s", name, err, b)
		}
		return p
	}
	clipA := mk("de_dust2_jogador_round01_seq-001.mp4",
		"-f", "lavfi", "-i", "testsrc2=size=1280x720:rate=30:duration=2",
		"-f", "lavfi", "-i", "sine=frequency=440:duration=2",
		"-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac", "-shortest")
	clipB := mk("de_mirage_jogador_round02_seq-001.mp4",
		"-f", "lavfi", "-i", "testsrc2=size=1024x768:rate=24:duration=2",
		"-c:v", "libx264", "-pix_fmt", "yuv420p")
	music := mk("musica.wav",
		"-f", "lavfi", "-i", "sine=frequency=220:duration=1", "-c:a", "pcm_s16le")

	s := defaultSettings()
	s.OutputDir = dir
	req := normalizeCompilation(CompilationRequest{
		Clips: []string{clipA, clipB}, Title: "TESTE",
		Transition: "blur", TransitionSec: 0.4,
		MusicPath: music, MusicVolume: 20, MusicDucking: true,
		TextPosition: "inicio",
	}, s)
	plan := compilationPlan{Clips: req.Clips, MusicPath: music}
	for _, c := range req.Clips {
		info, err := probeMedia(context.Background(), c)
		if err != nil || !info.hasVideo {
			t.Fatalf("probe %s: %v %+v", c, err, info)
		}
		plan.Durations = append(plan.Durations, info.duration)
		plan.HasAudio = append(plan.HasAudio, info.hasAudio)
	}
	plan.TotalSec = compilationTotal(plan.Durations, req, s.EditCardSec)
	out := filepath.Join(dir, "compilacao.mp4")
	args := compilationArgs(req, s, plan, out)
	cmd := exec.Command(ffmpeg, args...)
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("compilação sintética falhou: %v\n%s", err, b)
	}
	info, err := probeMedia(context.Background(), out)
	if err != nil || !info.hasVideo || !info.hasAudio {
		t.Fatalf("saída inválida: %v %+v", err, info)
	}
	if info.width != 1920 || info.height != 1080 {
		t.Errorf("saída %dx%d, esperava 1920x1080", info.width, info.height)
	}
	if info.duration < plan.TotalSec-1 || info.duration > plan.TotalSec+1 {
		t.Errorf("duração %.2f, esperava ~%.2f", info.duration, plan.TotalSec)
	}
}
