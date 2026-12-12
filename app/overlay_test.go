package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/markus-wa/demoinfocs-golang/v6/pkg/demoinfocs/common"
	"github.com/yanwend11/cs2-clipei/core/sequences"
)

func TestOverlayMaskMapping(t *testing.T) {
	state := uint64(common.ButtonForward | common.ButtonMoveLeft | common.ButtonAttack |
		common.ButtonAttack2 | common.ButtonSpeed | common.ButtonDuck | common.ButtonJump)
	m := overlayMask(state)
	for _, bit := range []uint16{ovW, ovA, ovM1, ovM2, ovShift, ovCtrl, ovSpace} {
		if m&bit == 0 {
			t.Fatalf("bit %d ausente em %#x", bit, m)
		}
	}
	if m&ovS != 0 || m&ovD != 0 {
		t.Fatalf("S/D não deviam estar em %#x", m)
	}
	if overlayMask(0) != 0 {
		t.Fatal("estado zero devia dar máscara zero")
	}
}

// Carry-forward + flash subtick: jump no scroll nunca aparece
// segurado, mas o press subtick acende o SPACE por ~200 ms.
func TestMaskAtCarryForwardAndJumpFlash(t *testing.T) {
	tl := &inputTimeline{
		ticks:   []int{100, 110, 200},
		states:  []uint16{ovW, ovW | ovD, 0},
		presses: []inputPress{{tick: 150, bit: ovSpace}},
	}
	if got := tl.maskAt(105, 64); got != ovW {
		t.Fatalf("carry-forward: %#x", got)
	}
	if got := tl.maskAt(115, 64); got != ovW|ovD {
		t.Fatalf("estado seguinte: %#x", got)
	}
	if got := tl.maskAt(150, 64); got&ovSpace == 0 {
		t.Fatal("flash do jump não acendeu no tick do press")
	}
	if got := tl.maskAt(150+12, 64); got&ovSpace == 0 { // ~187 ms
		t.Fatal("flash do jump apagou cedo demais")
	}
	if got := tl.maskAt(150+20, 64); got&ovSpace != 0 { // ~312 ms
		t.Fatal("flash do jump durou demais")
	}
	if got := tl.maskAt(50, 64); got != 0 {
		t.Fatalf("antes da primeira amostra: %#x", got)
	}
}

func TestOverlaySegments(t *testing.T) {
	tl := &inputTimeline{ticks: []int{0, 64}, states: []uint16{ovW, ovA}}
	seq := sequences.Sequence{StartTick: 0, EndTick: 128} // 2 s a 64 tick
	segs := overlaySegments(tl, seq, 64, 60, 0)
	total := 0
	for _, s := range segs {
		total += s.frames
	}
	if total != 120 {
		t.Fatalf("frames=%d, esperado 120 (2s@60)", total)
	}
	if len(segs) != 2 || segs[0].mask != ovW || segs[1].mask != ovA {
		t.Fatalf("segmentos inesperados: %+v", segs)
	}
}

// Desligado = pipeline idêntico: muxArgs continua stream-copy e o
// encoderPreset não muda; ligado = filter_complex sem -vf e sem
// reaplicar a correção de cor (já aplicada na gravação).
func TestOverlayArgs(t *testing.T) {
	s := normalizeSettings(Settings{InputOverlay: true, ColorGrade: "vivido", Encoder: "nvenc", Quality: "alta"})
	joined := strings.Join(overlayMuxArgs("video.mp4", "audio.wav", "ov.txt", "out.mp4", s), " ")
	for _, want := range []string{"-filter_complex", "overlay=x=W-w-", "format=yuv420p,setparams=range=tv:color_primaries=bt709:color_trc=bt709:colorspace=bt709[v]", "-map [v]", "h264_nvenc", "-map 1:a:0"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("overlayMuxArgs sem %q: %s", want, joined)
		}
	}
	for _, banned := range []string{"-vf ", "eq=", "-c:v copy"} {
		if strings.Contains(joined, banned) {
			t.Fatalf("overlayMuxArgs com %q (não devia): %s", banned, joined)
		}
	}
	s.InputOverlayPos = "esquerda"
	if got := overlayXY(s); !strings.Contains(got, "overlay=x=17:") && !strings.Contains(got, "overlay=x=") {
		t.Fatalf("posição esquerda: %s", got)
	}
	if strings.Contains(overlayXY(s), "W-w") {
		t.Fatalf("esquerda não devia usar W-w: %s", overlayXY(s))
	}
	off := strings.Join(muxArgs("video.mp4", "audio.wav", "out.mp4"), " ")
	if !strings.Contains(off, "-c:v copy") || strings.Contains(off, "overlay") {
		t.Fatalf("mux sem overlay mudou: %s", off)
	}
}

func TestPrepareOverlayFiles(t *testing.T) {
	tl := &inputTimeline{ticks: []int{0, 32, 64}, states: []uint16{ovW, ovW | ovM1, ovA}}
	s := normalizeSettings(Settings{InputOverlay: true})
	dir := t.TempDir()
	list, states, err := prepareOverlay(tl, sequences.Sequence{StartTick: 0, EndTick: 128}, 64, s, dir)
	if err != nil {
		t.Fatal(err)
	}
	if states != 3 {
		t.Fatalf("estados=%d", states)
	}
	b, err := os.ReadFile(list)
	if err != nil || !strings.Contains(string(b), "duration ") {
		t.Fatalf("lista concat inválida: %v\n%s", err, b)
	}
	for _, name := range []string{"ov-001.png", "ov-017.png", "ov-002.png"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatalf("PNG %s ausente: %v", name, err)
		}
	}
}

// Ponta a ponta sintético: clip mudo + wav + overlay -> MP4 com
// áudio, duração do vídeo, sem erro de filtro.
func TestFinalizeClipWithOverlay(t *testing.T) {
	requireFFmpeg(t)
	dir := t.TempDir()
	take := filepath.Join(dir, "take")
	if err := os.MkdirAll(take, 0o755); err != nil {
		t.Fatal(err)
	}
	genSilentVideo(t, filepath.Join(take, "video.mp4"), "2")
	genWav(t, filepath.Join(take, "audio.wav"), "2")
	a := testApp(dir)
	s := normalizeSettings(a.store.settings)
	s.InputOverlay = true
	tl := &inputTimeline{ticks: []int{0, 64}, states: []uint16{ovW | ovM1, ovA | ovSpace}}
	list, _, err := prepareOverlay(tl, sequences.Sequence{StartTick: 0, EndTick: 128}, 64, s, filepath.Join(dir, "ov"))
	if err != nil {
		t.Fatal(err)
	}
	job := &Job{ID: "test-overlay"}
	out := filepath.Join(dir, "out.mp4")
	if err := a.finalizeClip(context.Background(), job, take, out, s, list); err != nil {
		t.Fatalf("finalizeClip com overlay: %v (logs: %s)", err, strings.Join(job.Logs, " | "))
	}
	info, err := probeMedia(context.Background(), out)
	if err != nil || !info.hasVideo || !info.hasAudio || info.duration < 1.5 || info.duration > 2.6 {
		t.Fatalf("saída inválida: %+v err=%v", info, err)
	}
}

// Demo real (opt-in): summary pós-upgrade v6 idêntico ao esperado
// (CS2CLIPEI_TEST_EXPECT="mapa,rounds,kills,durationTicks") e
// extração de inputs do top player com M1 no tick da primeira kill.
func TestRealDemoSummaryAndInputs(t *testing.T) {
	path := os.Getenv("CS2CLIPEI_TEST_DEMO")
	if path == "" {
		t.Skip("CS2CLIPEI_TEST_DEMO not set")
	}
	sum, err := parseDemo(path)
	if err != nil {
		t.Fatal(err)
	}
	if exp := os.Getenv("CS2CLIPEI_TEST_EXPECT"); exp != "" {
		parts := strings.Split(exp, ",")
		rounds, _ := strconv.Atoi(parts[1])
		kills, _ := strconv.Atoi(parts[2])
		dur, _ := strconv.Atoi(parts[3])
		if sum.Map != parts[0] || len(sum.Rounds) != rounds || len(sum.Kills) != kills || sum.DurationTicks != dur {
			t.Fatalf("summary mudou pós-upgrade: map=%s rounds=%d kills=%d dur=%d (esperado %s)",
				sum.Map, len(sum.Rounds), len(sum.Kills), sum.DurationTicks, exp)
		}
	}
	top := sum.Players[0]
	var killTick int
	for _, k := range sum.Kills {
		if k.AttackerSteamID == top.SteamID {
			killTick = k.Tick
			break
		}
	}
	seq := sequences.Sequence{StartTick: killTick - 320, EndTick: killTick + 320}
	tl, err := extractInputs(path, top.SteamID, top.Name, []sequences.Sequence{seq})
	if err != nil {
		t.Fatal(err)
	}
	if tl.samples < 600 {
		t.Fatalf("amostras=%d em janela de 640 ticks", tl.samples)
	}
	if m := tl.maskAt(float64(killTick), sum.TickRate); m&ovM1 == 0 {
		t.Fatalf("M1 não aceso no tick da kill %d (máscara %#x)", killTick, m)
	}
	t.Logf("top=%s killTick=%d samples=%d presses=%d", top.Name, killTick, tl.samples, len(tl.presses))
}

// v0.5.1: quatro cantos + posição personalizada X/Y em %.
func TestOverlayPositions(t *testing.T) {
	base := normalizeSettings(Settings{InputOverlay: true, Width: 1280, Height: 960})
	cases := map[string]string{
		"":              "overlay=x=W-w-",
		"esquerda":      ":y=H-h-",
		"sup-direita":   "overlay=x=W-w-",
		"sup-esquerda":  ":y=",
		"personalizada": "overlay=x=(W-w)*20/100:y=(H-h)*75/100",
	}
	for pos, want := range cases {
		s := base
		s.InputOverlayPos = pos
		s.InputOverlayX, s.InputOverlayY = 20, 75
		if got := overlayXY(s); !strings.Contains(got, want) {
			t.Fatalf("pos %q: %s sem %q", pos, got, want)
		}
	}
	s := base
	s.InputOverlayPos = "sup-esquerda"
	if strings.Contains(overlayXY(s), "H-h") || strings.Contains(overlayXY(s), "W-w") {
		t.Fatalf("sup-esquerda devia ser margem/margem: %s", overlayXY(s))
	}
	s.InputOverlayPos = "lixo"
	if got := normalizeSettings(s).InputOverlayPos; got != "" {
		t.Fatalf("pos inválida virou %q", got)
	}
	s.InputOverlayX, s.InputOverlayY = -5, 250
	n := normalizeSettings(s)
	if n.InputOverlayX != 0 || n.InputOverlayY != 100 {
		t.Fatalf("X/Y clamp: %d/%d", n.InputOverlayX, n.InputOverlayY)
	}
}

// Regressão de sincronia: a lista concat do overlay precisa declarar
// "option framerate <fps>" em cada arquivo. Sem isso o image2 assume
// 25 fps, quantiza os timestamps para a grade de 40 ms e o overlay
// acende 0–40 ms atrasado (estados de 1 frame somem). Medido com QA
// de frames: transição esperada no frame 30 saía no 32, e o flash de
// 1 frame não aparecia.
func TestOverlayListFramerateOption(t *testing.T) {
	tl := &inputTimeline{ticks: []int{0, 32, 64}, states: []uint16{0, ovM1, 0}}
	s := normalizeSettings(Settings{InputOverlay: true, FPS: 60})
	list, _, err := prepareOverlay(tl, sequences.Sequence{StartTick: 0, EndTick: 128}, 64, s, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(list)
	if err != nil {
		t.Fatal(err)
	}
	files := strings.Count(string(b), "file '")
	opts := strings.Count(string(b), "option framerate 60")
	if opts == 0 || opts != files-1 { // último file é a repetição de EOF
		t.Fatalf("option framerate em %d de %d arquivos:\n%s", opts, files, b)
	}
}

// Offset em ms fracionário: +10 ms (0,64 tick) já adianta o onset em
// 1 frame neste caso; truncar para tick inteiro fazia +10 ms = 0.
func TestOverlayOffsetMsFractional(t *testing.T) {
	seq := sequences.Sequence{StartTick: 0, EndTick: 128}
	onset := func(onTick, offsetMs int) int {
		tl := &inputTimeline{ticks: []int{0, onTick}, states: []uint16{0, ovM1}}
		frame := 0
		for _, seg := range overlaySegments(tl, seq, 64, 60, offsetMs) {
			if seg.mask&ovM1 != 0 {
				return frame
			}
			frame += seg.frames
		}
		return -1
	}
	if got := onset(32, 0); got != 30 {
		t.Fatalf("onset sem offset=%d, esperado frame 30 (tick 32 a 60 fps)", got)
	}
	// Tick 31 cai entre os frames 29 (tick 30,93) e 30 (tick 32):
	// +10 ms = +0,64 tick puxa o onset para o frame 29. Com o
	// truncamento antigo (+10 ms = 0 tick) ficava no 30.
	if got := onset(31, 0); got != 30 {
		t.Fatalf("onset tick31 sem offset=%d, esperado 30", got)
	}
	if got := onset(31, 10); got != 29 {
		t.Fatalf("onset tick31 com +10 ms=%d, esperado 29 (offset fracionário)", got)
	}
	if got := onset(32, -10); got != 31 {
		t.Fatalf("onset tick32 com -10 ms=%d, esperado 31", got)
	}
}

// QA de frames ponta a ponta: M1 aceso por exatamente 1 frame nos
// frames 30 e 60 do clip (ticks 32 e 64 a 60 fps) tem que aparecer
// nesses frames do MP4 final — nem atrasado, nem sumido.
func TestOverlayFrameSyncQA(t *testing.T) {
	requireFFmpeg(t)
	dir := t.TempDir()
	base := filepath.Join(dir, "video.mp4")
	cmd := exec.Command("ffmpeg", "-y", "-v", "error", "-f", "lavfi",
		"-i", "color=c=black:s=320x240:r=60:d=2",
		"-c:v", "libx264", "-pix_fmt", "yuv420p", base)
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("base: %v\n%s", err, b)
	}
	wav := filepath.Join(dir, "audio.wav")
	genWav(t, wav, "2")
	s := normalizeSettings(Settings{InputOverlay: true, Width: 320, Height: 240, FPS: 60, Encoder: "x264"})
	tl := &inputTimeline{
		ticks:  []int{0, 32, 33, 64, 65},
		states: []uint16{0, ovM1, 0, ovM1, 0},
	}
	list, _, err := prepareOverlay(tl, sequences.Sequence{StartTick: 0, EndTick: 128}, 64, s, filepath.Join(dir, "ov"))
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "out.mp4")
	cmd = exec.Command("ffmpeg", overlayMuxArgs(base, wav, list, out, s)...)
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("mux com overlay: %v\n%s", err, b)
	}
	raw := filepath.Join(dir, "frames.raw")
	cmd = exec.Command("ffmpeg", "-y", "-v", "error", "-i", out,
		"-f", "rawvideo", "-pix_fmt", "rgb24", raw)
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("extrair frames: %v\n%s", err, b)
	}
	data, err := os.ReadFile(raw)
	if err != nil {
		t.Fatal(err)
	}
	frameBytes := 320 * 240 * 3
	var lit []int
	for i := 0; i+frameBytes <= len(data); i += frameBytes {
		orange := 0
		for px := i; px < i+frameBytes; px += 3 {
			r, g, b := data[px], data[px+1], data[px+2]
			if r > 180 && g > 60 && g < 190 && b < 90 { // tecla pressionada #ff7a1a
				orange++
			}
		}
		if orange > 20 {
			lit = append(lit, i/frameBytes)
		}
	}
	if len(lit) != 2 || lit[0] != 30 || lit[1] != 60 {
		t.Fatalf("M1 aceso nos frames %v, esperado [30 60] (atraso/sumiço de sincronia)", lit)
	}
}
