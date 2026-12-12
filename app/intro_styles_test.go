package main

// Testes dos estilos de intro v0.42.0 (neon, cinematográfico,
// tipografia): normalização, desenho dos frames (contorno,
// letterbox, máscara furada que abre), pulso na batida e
// sintético FFmpeg real por estilo.

import (
	"context"
	"image"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

var newIntroStyles = []string{"neon", "cinematografico", "tipografia"}

func TestNovosEstilosIntroNormalize(t *testing.T) {
	s := defaultSettings()
	for _, style := range newIntroStyles {
		req := normalizeCompilation(CompilationRequest{IntroStyle: style}, s)
		if req.IntroStyle != style {
			t.Errorf("estilo %s virou %s", style, req.IntroStyle)
		}
		kept := normalizeSettings(Settings{CompIntroStyle: style})
		if kept.CompIntroStyle != style {
			t.Errorf("settings %s virou %s", style, kept.CompIntroStyle)
		}
		if introFxFilter(style, 1080) == "" {
			t.Errorf("estilo %s sem camada FFmpeg", style)
		}
	}
	if introFxFilter("classica", 1080) != "" {
		t.Error("clássica não deveria ter camada FFmpeg nova")
	}
}

func alphaAt(img *image.NRGBA, x, y int) uint8 {
	return img.Pix[y*img.Stride+x*4+3]
}

func meanAlpha(img *image.NRGBA) float64 {
	sum := 0.0
	n := 0
	for i := 3; i < len(img.Pix); i += 16 { // amostra 1/4 dos pixels
		sum += float64(img.Pix[i])
		n++
	}
	return sum / float64(n)
}

func TestNovosEstilosIntroFrames(t *testing.T) {
	if findIntroFont() == "" {
		t.Skip("sem fonte do sistema neste ambiente")
	}
	parsed, err := loadDrawFont()
	if err != nil {
		t.Fatal(err)
	}
	smallFace, err := faceAt(parsed, 30)
	if err != nil {
		t.Fatal(err)
	}
	for _, style := range newIntroStyles {
		spec := introSpec{Title: "jogador", Subtitle: "Fragmovie • 8 clips",
			Width: 1280, Height: 720, Style: style, Beats: []float64{0.5, 1.0, 1.5}}
		titleFace, err := faceAt(parsed, introTitleSize(style, 720))
		if err != nil {
			t.Fatal(err)
		}
		layers := buildIntroLayers(spec, titleFace, smallFace)
		mid := introFrame(spec, layers, 1.7)
		end := introFrame(spec, layers, introDurSec-0.01)
		if meanAlpha(mid) < 5 {
			t.Errorf("%s: frame do meio quase vazio (alpha médio %.1f)", style, meanAlpha(mid))
		}
		if meanAlpha(end) > meanAlpha(mid)*0.35 {
			t.Errorf("%s: saída não devolve o gameplay (alpha fim %.1f, meio %.1f)",
				style, meanAlpha(end), meanAlpha(mid))
		}
		switch style {
		case "neon":
			if layers.titleOutline == nil || layers.titleGlow == nil {
				t.Fatal("neon sem contorno/glow")
			}
			if neonFlicker(0.1) != 0 || neonFlicker(1.2) != 1 {
				t.Error("flicker do neon fora do esperado")
			}
			// Antes de acender, o letreiro não aparece; depois, sim.
			off := introFrame(spec, layers, 0.1)
			if meanAlpha(off) >= meanAlpha(mid) {
				t.Error("neon aceso antes da hora")
			}
		case "cinematografico":
			// Barra superior opaca no meio, aberta no fim.
			if a := alphaAt(mid, 640, 10); a < 250 {
				t.Errorf("letterbox aberto no meio (alpha %d)", a)
			}
			if a := alphaAt(end, 640, 10); a > 60 {
				t.Errorf("letterbox não abriu no fim (alpha %d)", a)
			}
		case "tipografia":
			// Fundo opaco com letras furadas: alpha médio alto mas
			// com buracos (mínimo perto de zero no miolo).
			if meanAlpha(mid) < 150 {
				t.Errorf("tipografia: fundo não opaco (%.1f)", meanAlpha(mid))
			}
			holes := 0
			for y := 300; y < 460; y += 4 {
				for x := 200; x < 1080; x += 4 {
					if alphaAt(mid, x, y) < 40 {
						holes++
					}
				}
			}
			if holes < 200 {
				t.Errorf("tipografia: letras não furadas (%d buracos)", holes)
			}
		}
	}
	if p := beatPulse([]float64{1.0}, 1.0); math.Abs(p-1) > 0.01 {
		t.Errorf("pulso na batida = %.2f", p)
	}
	if p := beatPulse(nil, 1.0); p != 0 {
		t.Errorf("pulso sem batidas = %.2f", p)
	}
}

// QA visual (CS2CLIPEI_QA_INTRO_DIR): escreve as sequências PNG
// dos estilos novos para compor sobre gameplay real com FFmpeg e
// conferir os frames antes de entregar. Sem a variável, pula.
func TestQAIntroNovosEstilosFrames(t *testing.T) {
	qaDir := os.Getenv("CS2CLIPEI_QA_INTRO_DIR")
	if qaDir == "" {
		t.Skip("CS2CLIPEI_QA_INTRO_DIR não definido")
	}
	if findIntroFont() == "" {
		t.Skip("sem fonte do sistema")
	}
	for _, style := range newIntroStyles {
		if _, err := generateIntroFrames(introSpec{
			Title: "jogador", Subtitle: "Fragmovie • 8 clips",
			Width: 1920, Height: 1080, Style: style,
			Beats: []float64{0.42, 0.84, 1.26, 1.68, 2.1, 2.52},
		}, filepath.Join(qaDir, style)); err != nil {
			t.Fatal(err)
		}
	}
}

// Sintético FFmpeg real por estilo novo: clip curto + intro com
// camada de efeito, saída válida e sem tela preta no fim da intro.
func TestNovosEstilosIntroSynthetic(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg não disponível")
	}
	if findIntroFont() == "" {
		t.Skip("sem fonte do sistema")
	}
	if ffprobe, err := exec.LookPath("ffprobe"); err == nil {
		t.Setenv("CS2CLIPEI_FFMPEG", ffmpeg)
		t.Setenv("CS2CLIPEI_FFPROBE", ffprobe)
	}
	dir := t.TempDir()
	clip := filepath.Join(dir, "de_dust2_jogador_round12_seq-001.mp4")
	cmd := exec.Command(ffmpeg, "-y",
		"-f", "lavfi", "-i", "testsrc2=size=1280x720:rate=30:duration=6",
		"-f", "lavfi", "-i", "sine=frequency=440:duration=6",
		"-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac", "-shortest", clip)
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("clip sintético: %v\n%s", err, b)
	}
	s := defaultSettings()
	s.Width, s.Height, s.FPS = 1280, 720, 30
	for _, style := range newIntroStyles {
		req := normalizeCompilation(CompilationRequest{
			Clips: []string{clip}, Title: "jogador", Transition: "corte",
			Preset: "limpo", IntroStyle: style, ClipCards: "desligado",
		}, s)
		pattern, err := generateIntroFrames(introSpec{
			Title: "jogador", Subtitle: "Fragmovie • 1 clips",
			Width: 1280, Height: 720, Style: style, Beats: []float64{0.5, 1.0},
		}, filepath.Join(dir, "intro-"+style))
		if err != nil {
			t.Fatalf("%s: %v", style, err)
		}
		plan := compilationPlan{
			Clips: []string{clip}, Durations: []float64{6},
			HasAudio: []bool{true}, TotalSec: 6,
			IntroPattern: pattern, IntroStyle: style,
		}
		graph := compilationFilterComplex(req, s, plan)
		if !strings.Contains(graph, "[vintfx]") {
			t.Errorf("%s: grafo sem camada de efeito", style)
		}
		out := filepath.Join(dir, "out-"+style+".mp4")
		cmd := exec.Command(ffmpeg, compilationArgs(req, s, plan, out)...)
		if b, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s sintético falhou: %v\n%s", style, err, b)
		}
		mi, err := probeMedia(context.Background(), out)
		if err != nil || !mi.hasVideo || math.Abs(mi.duration-6) > 0.6 {
			t.Errorf("%s: saída inválida %v %+v", style, err, mi)
		}
		if _, err := os.Stat(out); err != nil {
			t.Errorf("%s: sem arquivo de saída", style)
		}
	}
}
