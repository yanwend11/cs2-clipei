package main

import (
	"context"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yanwend11/cs2-clipei/core/sequences"
)

func testBeatInfo() BeatInfo {
	// 120 BPM, batida a cada 0,5 s a partir de 0, forte a cada 2 s,
	// drop em 20 s, música de 60 s.
	info := BeatInfo{BPM: 120, DropAt: 20, Duration: 60, Confidence: 0.9}
	for i := 0; i < 120; i++ {
		info.Beats = append(info.Beats, float64(i)*0.5)
		info.Strong = append(info.Strong, i%4 == 0)
	}
	return info
}

func TestPlanFragmovieAlignsAnchor(t *testing.T) {
	// Clip de 8 s com kill âncora em 5,3 s: com trim base 0,5 a
	// âncora cairia em 4,8; a batida forte mais perto é 4,0/6,0
	// (longe) e a batida comum 5,0 está a 0,2 — ajuste dentro da
	// janela deve alinhar em alguma batida.
	plan := planFragmovie(
		[]float64{8, 8},
		[]float64{5.3, 5.1},
		[]float64{1, 3},
		testBeatInfo(), fragOptions{})
	for i, cs := range plan.Clips {
		if cs.AnchorAt < 0 {
			t.Fatalf("clip %d sem âncora", i)
		}
		// Âncora sobre uma batida da grade deslocada pela música.
		beats, _ := beatTimesInOutput(testBeatInfo(), plan.MusicStart, plan.TotalSec+2)
		near := false
		for _, b := range beats {
			if math.Abs(b-cs.AnchorAt) < 0.03 {
				near = true
			}
		}
		if !near {
			t.Errorf("clip %d: âncora em %.3f fora da grade (musicStart %.3f)", i, cs.AnchorAt, plan.MusicStart)
		}
		if cs.TrimStart < 0 || cs.Duration < minClipSec {
			t.Errorf("clip %d: trim/duração inválidos %+v", i, cs)
		}
	}
	// Drop (20 s na música) deve cair perto da âncora do clip mais
	// forte (clip 2, peso 3): no vídeo, drop em 20-musicStart
	// (mod duração).
	dropAt := math.Mod(20-plan.MusicStart, 60)
	if math.Abs(dropAt-plan.Clips[1].AnchorAt) > 0.6 {
		t.Errorf("drop em %.2f, âncora forte em %.2f", dropAt, plan.Clips[1].AnchorAt)
	}
}

func TestPlanFragmovieNoBeatDegrades(t *testing.T) {
	plan := planFragmovie([]float64{8, 10}, []float64{5, -1}, []float64{1, 0}, BeatInfo{DropAt: -1}, fragOptions{TransitionSec: 0.4})
	if plan.Clips[0].TrimStart != 0 || plan.Clips[0].Duration != 8 {
		t.Errorf("sem batida não devia trimar: %+v", plan.Clips[0])
	}
	if math.Abs(plan.TotalSec-17.6) > 0.001 {
		t.Errorf("total %.2f, esperado 17.6", plan.TotalSec)
	}
	if len(plan.Anchors) != 1 || plan.Anchors[0] != 5 {
		t.Errorf("âncoras %v", plan.Anchors)
	}
}

func TestClipMetaRoundTripAndAnchor(t *testing.T) {
	entry := LibraryEntry{Summary: DemoSummary{
		Map: "de_dust2", TickRate: 64,
		Players: []Player{
			{SteamID: "111", Name: "jogador"},
			{SteamID: "222", Name: "vitima"},
			{SteamID: "333", Name: "outro"},
		},
		Kills: []Kill{
			{Tick: 64 * 10, AttackerSteamID: "111", VictimSteamID: "222", Weapon: "AK-47"},
			{Tick: 64 * 13, AttackerSteamID: "111", VictimSteamID: "333", Weapon: "AK-47", Headshot: true},
			{Tick: 64 * 20, AttackerSteamID: "222", VictimSteamID: "111", Weapon: "AWP"},
			{Tick: 64 * 30, AttackerSteamID: "111", VictimSteamID: "222", Weapon: "USP-S"},
		},
	}}
	seq := sequences.Sequence{Round: 7, StartTick: 64 * 5, EndTick: 64 * 16}
	meta := buildClipMeta(entry, seq, "111", "jogador")
	if len(meta.Kills) != 2 {
		t.Fatalf("%d kills no metadado, esperado 2", len(meta.Kills))
	}
	if meta.Kills[0].Offset != 5 || meta.Kills[1].Offset != 8 {
		t.Errorf("offsets %v", meta.Kills)
	}
	off, weight, ok := anchorKill(meta)
	if !ok || off != 8 {
		t.Errorf("âncora %.1f ok=%v, esperado headshot em 8s", off, ok)
	}
	if weight != 2.5 {
		t.Errorf("peso %.1f", weight)
	}
	dir := t.TempDir()
	clip := filepath.Join(dir, "clip.mp4")
	if err := os.WriteFile(clip, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := writeClipMeta(clip, meta); err != nil {
		t.Fatal(err)
	}
	back, ok := readClipMeta(clip)
	if !ok || back.Map != "de_dust2" || len(back.Kills) != 2 {
		t.Errorf("round-trip falhou: %+v ok=%v", back, ok)
	}
	if _, ok := readClipMeta(filepath.Join(dir, "sem-meta.mp4")); ok {
		t.Error("clip sem sidecar não devia ter metadado")
	}
}

func TestAudioPeakOffset(t *testing.T) {
	sr := 16000
	samples := make([]float32, sr*6)
	// Ruído baixo + tiro alto em 3,5 s.
	seed := uint32(7)
	for i := range samples {
		seed = seed*1664525 + 1013904223
		samples[i] = float32(float64(seed>>8)/float64(1<<24)-0.5) * 0.04
	}
	for i := 0; i < sr/10; i++ {
		samples[int(3.5*float64(sr))+i] += float32(0.9 * math.Exp(-float64(i)/float64(sr)*30))
	}
	off, ok := audioPeakOffset(samples, sr)
	if !ok || math.Abs(off-3.5) > 0.15 {
		t.Errorf("pico em %.2f ok=%v, esperado ~3.5", off, ok)
	}
}

func TestCompilationFilterFragmovie(t *testing.T) {
	s := defaultSettings()
	req := CompilationRequest{
		Title: "MEU CANAL", Transition: "corte", MusicVolume: 20,
		Preset: "fragmovie",
	}
	plan := compilationPlan{
		Clips: []string{"a.mp4", "b.mp4"}, Durations: []float64{8, 8},
		HasAudio: []bool{true, true}, MusicPath: "musica.mp3",
		TotalSec: 15, MusicStart: 12.5,
		Sync: []clipSync{
			{TrimStart: 0.3, TrimEnd: 7.8, Duration: 7.5, AnchorAt: 4.7, Aligned: true},
			{TrimStart: 0, TrimEnd: 8, Duration: 8, AnchorAt: 12.5, Aligned: true},
		},
		Anchors:      []float64{4.7, 12.5},
		IntroPattern: "intro-%03d.png",
	}
	fc := compilationFilterComplex(req, s, plan)
	for _, want := range []string{
		"trim=start=0.300:end=7.800",
		"atrim=start=0.300:end=7.800",
		"overlay=x=0:y=0:format=auto:eof_action=pass",
		"eq=brightness='0.160*(max(0,1-abs(t-4.730)/0.11)+max(0,1-abs(t-12.530)/0.11))':saturation='1+0.256*",
		"[2:a]atrim=start=12.500:end=27.500",
	} {
		if !strings.Contains(fc, want) {
			t.Errorf("filtro sem %q:\n%s", want, fc)
		}
	}
	if strings.Contains(fc, "drawtext=") {
		t.Errorf("preset não devia usar drawtext:\n%s", fc)
	}
	args := compilationArgs(req, s, plan, "out.mp4")
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "-framerate 30 -i intro-%03d.png") {
		t.Errorf("args sem entrada da intro: %s", joined)
	}
}

func TestCompilationFilterDesligadoIdentico(t *testing.T) {
	// Preset desligado: sem trim/overlay/flash, música do zero —
	// o grafo de antes da v0.26.0.
	s := defaultSettings()
	req := CompilationRequest{Transition: "fade", TransitionSec: 0.4, MusicVolume: 20, TextPosition: "nenhum"}
	plan := compilationPlan{
		Clips: []string{"a.mp4", "b.mp4"}, Durations: []float64{10, 12},
		HasAudio: []bool{true, true}, MusicPath: "musica.mp3", TotalSec: 21.6,
	}
	fc := compilationFilterComplex(req, s, plan)
	for _, unwanted := range []string{"v]trim=start", "overlay=", "eq=brightness"} {
		if strings.Contains(fc, unwanted) {
			t.Errorf("desligado não devia conter %q:\n%s", unwanted, fc)
		}
	}
	if !strings.Contains(fc, "[2:a]atrim=start=0.000:end=21.600") {
		t.Errorf("música devia começar do zero:\n%s", fc)
	}
}

func TestGenerateIntroFrames(t *testing.T) {
	if findIntroFont() == "" {
		t.Skip("sem fonte do sistema neste ambiente")
	}
	dir := t.TempDir()
	pattern, err := generateIntroFrames(introSpec{
		Title: "MEU CANAL", Subtitle: "Fragmovie • 8 clips",
		Width: 960, Height: 540,
	}, dir)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(pattern, "intro-%03d.png") {
		t.Errorf("padrão %s", pattern)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := int(introDurSec * introFPS)
	if len(entries) != want {
		t.Errorf("%d frames, esperado %d", len(entries), want)
	}
	// Frame do meio tem conteúdo (não é transparente/vazio).
	mid := filepath.Join(dir, "intro-060.png")
	st, err := os.Stat(mid)
	if err != nil || st.Size() < 5000 {
		t.Errorf("frame do meio suspeito: %v %v", st, err)
	}
}

// Sintético fragmovie com FFmpeg real: clips + música com batida
// conhecida + metadado + intro PNG -> compilação válida.
func TestFragmovieSynthetic(t *testing.T) {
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
	mkClip := func(name string) string {
		p := filepath.Join(dir, name)
		cmd := exec.Command(ffmpeg, "-y",
			"-f", "lavfi", "-i", "testsrc2=size=1280x720:rate=30:duration=8",
			"-f", "lavfi", "-i", "sine=frequency=440:duration=8",
			"-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac", "-shortest", p)
		if b, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("clip %s: %v\n%s", name, err, b)
		}
		return p
	}
	clipA := mkClip("de_dust2_jogador_round01_seq-001.mp4")
	clipB := mkClip("de_mirage_jogador_round02_seq-001.mp4")
	meta := ClipMeta{Version: 1, Map: "de_dust2", Player: "jogador", Round: 1, Duration: 8,
		Kills: []ClipKillMeta{{Offset: 5.3, Weapon: "AK-47", Headshot: true}}}
	if err := writeClipMeta(clipA, meta); err != nil {
		t.Fatal(err)
	}
	meta.Kills = append(meta.Kills, ClipKillMeta{Offset: 6.1, Weapon: "AWP"})
	if err := writeClipMeta(clipB, meta); err != nil {
		t.Fatal(err)
	}
	// Música sintética 120 BPM com drop em 16 s, WAV PCM16.
	music := filepath.Join(dir, "musica.wav")
	writeWAV(t, music, synthMusic(120, 30, 16), beatSampleRate)

	info, err := analyzeMusicFile(context.Background(), music)
	if err != nil || math.Abs(info.BPM-120) > 3 {
		t.Fatalf("análise da música: BPM %.1f err %v", info.BPM, err)
	}
	s := defaultSettings()
	s.OutputDir = dir
	req := normalizeCompilation(CompilationRequest{
		Clips: []string{clipA, clipB}, Title: "MEU CANAL",
		Transition: "corte", MusicPath: music, MusicVolume: 30,
		Preset: "fragmovie",
	}, s)
	plan := compilationPlan{Clips: req.Clips, MusicPath: music}
	anchors := make([]float64, 2)
	weights := make([]float64, 2)
	for i, c := range req.Clips {
		mi, err := probeMedia(context.Background(), c)
		if err != nil {
			t.Fatal(err)
		}
		plan.Durations = append(plan.Durations, mi.duration)
		plan.HasAudio = append(plan.HasAudio, mi.hasAudio)
		m, ok := readClipMeta(c)
		if !ok {
			t.Fatal("metadado não lido")
		}
		anchors[i], weights[i], _ = anchorKill(m)
	}
	frag := planFragmovie(plan.Durations, anchors, weights, info, fragOptions{})
	plan.Sync, plan.MusicStart, plan.Anchors, plan.TotalSec =
		frag.Clips, frag.MusicStart, frag.Anchors, frag.TotalSec
	pattern, err := generateIntroFrames(introSpec{
		Title: "MEU CANAL", Subtitle: "Fragmovie • 2 clips", Width: 1920, Height: 1080,
	}, filepath.Join(dir, "intro"))
	if err != nil {
		t.Fatal(err)
	}
	plan.IntroPattern = pattern
	out := filepath.Join(dir, "fragmovie.mp4")
	cmd := exec.Command(ffmpeg, compilationArgs(req, s, plan, out)...)
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("fragmovie sintético falhou: %v\n%s", err, b)
	}
	mi, err := probeMedia(context.Background(), out)
	if err != nil || !mi.hasVideo || !mi.hasAudio {
		t.Fatalf("saída inválida: %v %+v", err, mi)
	}
	if mi.width != 1920 || mi.height != 1080 {
		t.Errorf("saída %dx%d", mi.width, mi.height)
	}
	if math.Abs(mi.duration-plan.TotalSec) > 1 {
		t.Errorf("duração %.2f, esperava ~%.2f", mi.duration, plan.TotalSec)
	}
}

func writeWAV(t *testing.T, path string, samples []float32, sr int) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	dataLen := len(samples) * 2
	hdr := make([]byte, 44)
	copy(hdr[0:], "RIFF")
	put32 := func(off int, v uint32) {
		hdr[off] = byte(v)
		hdr[off+1] = byte(v >> 8)
		hdr[off+2] = byte(v >> 16)
		hdr[off+3] = byte(v >> 24)
	}
	put16 := func(off int, v uint16) {
		hdr[off] = byte(v)
		hdr[off+1] = byte(v >> 8)
	}
	put32(4, uint32(36+dataLen))
	copy(hdr[8:], "WAVEfmt ")
	put32(16, 16)
	put16(20, 1)
	put16(22, 1)
	put32(24, uint32(sr))
	put32(28, uint32(sr*2))
	put16(32, 2)
	put16(34, 16)
	copy(hdr[36:], "data")
	put32(40, uint32(dataLen))
	if _, err := f.Write(hdr); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, dataLen)
	for i, s := range samples {
		v := int16(math.Max(-1, math.Min(1, float64(s))) * 32767)
		buf[i*2] = byte(v)
		buf[i*2+1] = byte(v >> 8)
	}
	if _, err := f.Write(buf); err != nil {
		t.Fatal(err)
	}
}
