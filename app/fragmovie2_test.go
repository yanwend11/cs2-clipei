package main

// Testes da etapa 2 do fragmovie (v0.29.0): estilos de intro,
// transições whip/zoom, speed ramp pré-kill e cartão mapa/round
// por clip. Inclui o QA visual (frames compostos sobre gameplay
// real em promo/, via CS2CLIPEI_QA_DIR) e o sintético FFmpeg de
// ponta a ponta com tudo ligado.

import (
	"context"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestNormalizeEtapa2DefaultsEMigracao(t *testing.T) {
	s := defaultSettings()
	// Pedido antigo (sem os campos novos): padrões novos ligados,
	// intro clássica, transição padrão preservada.
	req := normalizeCompilation(CompilationRequest{}, s)
	if req.IntroStyle != "classica" || req.SpeedRamp != "desligado" || req.ClipCards != "ligado" {
		t.Errorf("defaults etapa 2: %+v", req)
	}
	if req.Transition != "fade" || req.Preset != "fragmovie" {
		t.Errorf("defaults antigos mudaram: %+v", req)
	}
	// Desligado explícito e escolhas novas são respeitados.
	req = normalizeCompilation(CompilationRequest{
		Transition: "whip", IntroStyle: "impacto",
		SpeedRamp: "desligado", ClipCards: "desligado",
	}, s)
	if req.Transition != "whip" || req.IntroStyle != "impacto" ||
		req.SpeedRamp != "desligado" || req.ClipCards != "desligado" {
		t.Errorf("escolhas explícitas: %+v", req)
	}
	// Valor inválido cai no padrão, nunca quebra.
	req = normalizeCompilation(CompilationRequest{
		Transition: "giratoria", IntroStyle: "giratoria", SpeedRamp: "talvez",
	}, s)
	if req.Transition != "fade" || req.IntroStyle != "classica" || req.SpeedRamp != "desligado" {
		t.Errorf("inválidos: %+v", req)
	}
	// Settings antigos (campos ausentes) migram; explícitos ficam.
	old := normalizeSettings(Settings{})
	if old.CompIntroStyle != "classica" || old.CompSpeedRamp != "desligado" || old.CompClipCards != "ligado" {
		t.Errorf("migração settings: %+v", old)
	}
	kept := normalizeSettings(Settings{
		CompTransition: "zoom", CompIntroStyle: "minimalista",
		CompSpeedRamp: "desligado", CompClipCards: "desligado",
	})
	if kept.CompTransition != "zoom" || kept.CompIntroStyle != "minimalista" ||
		kept.CompSpeedRamp != "desligado" || kept.CompClipCards != "desligado" {
		t.Errorf("settings explícitos: %+v", kept)
	}
}

func TestWhipDuracaoEfetiva(t *testing.T) {
	whip := CompilationRequest{Transition: "whip", TransitionSec: 0.4}
	if got := effectiveTransitionSec(whip); got != 0.35 {
		t.Errorf("whip deveria limitar a 0.35, veio %v", got)
	}
	if got := compilationTotal([]float64{10, 10, 10}, whip, 0); math.Abs(got-29.3) > 0.001 {
		t.Errorf("total whip %.2f, esperado 29.30", got)
	}
	zoom := CompilationRequest{Transition: "zoom", TransitionSec: 0.4}
	if got := effectiveTransitionSec(zoom); got != 0.4 {
		t.Errorf("zoom usa a duração pedida: %v", got)
	}
	cut := CompilationRequest{Transition: "corte", TransitionSec: 0.4}
	if got := effectiveTransitionSec(cut); got != 0 {
		t.Errorf("corte seco: %v", got)
	}
}

func TestSpeedRampNaoDeslocaKillNemCorte(t *testing.T) {
	durs := []float64{8, 9}
	anchors := []float64{5.3, 6.1}
	weights := []float64{1, 3}
	off := planFragmovie(durs, anchors, weights, testBeatInfo(),
		fragOptions{TransitionSec: 0.35})
	on := planFragmovie(durs, anchors, weights, testBeatInfo(),
		fragOptions{TransitionSec: 0.35, SpeedRamp: true})
	if math.Abs(on.TotalSec-off.TotalSec) > 0.001 || on.MusicStart != off.MusicStart {
		t.Errorf("ramp mudou total/música: on %.3f/%.3f off %.3f/%.3f",
			on.TotalSec, on.MusicStart, off.TotalSec, off.MusicStart)
	}
	for i := range durs {
		a, b := on.Clips[i], off.Clips[i]
		if math.Abs(a.Duration-b.Duration) > 0.001 || math.Abs(a.AnchorAt-b.AnchorAt) > 0.001 {
			t.Errorf("clip %d: ramp deslocou duração/âncora: %+v vs %+v", i, a, b)
		}
		if a.RampSpeed != rampSpeed || a.RampEnd != anchors[i] {
			t.Errorf("clip %d: ramp deveria terminar na kill: %+v", i, a)
		}
		if w := a.RampEnd - a.RampStart; w < rampMinWinSec || w > rampWindowSec+0.001 {
			t.Errorf("clip %d: janela do ramp %.2fs fora do esperado", i, w)
		}
		// O stretch é compensado no trim inicial, exatamente.
		extra := (a.RampEnd - a.RampStart) * (1/rampSpeed - 1)
		if math.Abs(a.TrimStart-(b.TrimStart+extra)) > 0.001 {
			t.Errorf("clip %d: compensação %.3f, trim %.3f -> %.3f", i, extra, b.TrimStart, a.TrimStart)
		}
		if b.RampSpeed != 0 {
			t.Errorf("clip %d: ramp desligado não devia planejar ramp", i)
		}
	}
}

func TestSpeedRampSoComAncoraExataEMargem(t *testing.T) {
	// Âncora aproximada (pico de áudio) não ganha ramp.
	plan := planFragmovie([]float64{8, 8}, []float64{5.3, 5.3}, []float64{1, 1},
		testBeatInfo(), fragOptions{SpeedRamp: true, AnchorExact: []bool{false, true}})
	if plan.Clips[0].RampSpeed != 0 {
		t.Errorf("âncora aproximada ganhou ramp: %+v", plan.Clips[0])
	}
	if plan.Clips[1].RampSpeed == 0 {
		t.Errorf("âncora exata deveria ganhar ramp: %+v", plan.Clips[1])
	}
	// Kill cedo demais no clip (sem margem pré-kill): sem ramp,
	// sem trim negativo.
	plan = planFragmovie([]float64{4}, []float64{0.8}, []float64{1},
		BeatInfo{DropAt: -1}, fragOptions{SpeedRamp: true})
	if plan.Clips[0].RampSpeed != 0 || plan.Clips[0].TrimStart < 0 {
		t.Errorf("sem margem não devia ter ramp: %+v", plan.Clips[0])
	}
	// Sem batida o ramp continua valendo e o TrimEnd é a duração
	// (regressão: plano neutro com TrimEnd=0 gerava trim end=0).
	plan = planFragmovie([]float64{8}, []float64{5.3}, []float64{1},
		BeatInfo{DropAt: -1}, fragOptions{SpeedRamp: true})
	cs := plan.Clips[0]
	if cs.RampSpeed == 0 || cs.TrimEnd != 8 || cs.Duration != 8 || cs.AnchorAt != 5.3 {
		t.Errorf("ramp sem batida: %+v", cs)
	}
	s := defaultSettings()
	fc := compilationFilterComplex(
		CompilationRequest{Transition: "corte", Preset: "fragmovie"},
		s, compilationPlan{
			Clips: []string{"a.mp4"}, Durations: []float64{8},
			HasAudio: []bool{true}, TotalSec: 8, Sync: plan.Clips,
		})
	if strings.Contains(fc, "end=0.000") {
		t.Errorf("filtro com trim end=0 (regressão):\n%s", fc)
	}
}

func TestFilterWhipZoomRampECartoes(t *testing.T) {
	s := defaultSettings()
	plan := compilationPlan{
		Clips:     []string{"a.mp4", "b.mp4", "c.mp4"},
		Durations: []float64{8, 8, 8}, HasAudio: []bool{true, true, false},
		MusicPath: "musica.mp3", TotalSec: 23.3, MusicStart: 2,
		Sync: []clipSync{
			{TrimStart: 0.9, TrimEnd: 8, Duration: 7.7, AnchorAt: 4.4,
				RampStart: 4.4, RampEnd: 5.3, RampSpeed: 0.6},
			{TrimStart: 0, TrimEnd: 8, Duration: 8, AnchorAt: 12.7},
			{TrimStart: 0, TrimEnd: 8, Duration: 8, AnchorAt: -1},
		},
		Anchors:      []float64{4.4, 12.7},
		IntroPattern: "intro-%03d.png",
		CardPatterns: []string{"", "card1-%03d.png", "card2-%03d.png"},
		CardStarts:   []float64{0, 8.05, 15.75},
	}
	req := CompilationRequest{
		Transition: "whip", TransitionSec: 0.4, MusicVolume: 20, Preset: "fragmovie",
	}
	fc := compilationFilterComplex(req, s, plan)
	for _, want := range []string{
		// Whip alterna direção, duração limitada a 0,35 e blur só
		// nas janelas de junção.
		"xfade=transition=smoothleft:duration=0.350",
		"xfade=transition=smoothright:duration=0.350",
		"gblur=sigma=16:steps=1:enable='between(t,",
		// Speed ramp: três trechos, meio a 0,6x em vídeo e áudio.
		"[0:v]split=3",
		"trim=start=4.400:end=5.300,setpts=(PTS-STARTPTS)/0.600",
		"atempo=0.600",
		"concat=n=3:v=1:a=0",
		"concat=n=3:v=0:a=1",
		// Índices: clips 0-2, música 3, intro 4, cartões 5 e 6.
		"[3:a]atrim=start=2.000",
		"[4:v]overlay=",
		"[5:v]setpts=PTS+8.050/TB[cardin1]",
		"[6:v]setpts=PTS+15.750/TB[cardin2]",
		"enable='between(t,8.050,10.650)'",
	} {
		if !strings.Contains(fc, want) {
			t.Errorf("filtro sem %q:\n%s", want, fc)
		}
	}
	if strings.Contains(fc, "drawtext") {
		t.Errorf("etapa 2 não pode usar drawtext:\n%s", fc)
	}
	args := strings.Join(compilationArgs(req, s, plan, "out.mp4"), " ")
	if strings.Count(args, " -i ") != 7 {
		t.Errorf("esperava 7 entradas (3 clips+música+intro+2 cartões): %s", args)
	}
	for _, want := range []string{"-i intro-%03d.png", "-i card1-%03d.png", "-i card2-%03d.png"} {
		if !strings.Contains(args, want) {
			t.Errorf("args sem %q: %s", want, args)
		}
	}
	// Zoom usa zoomin e não ganha blur de whip.
	req.Transition = "zoom"
	fc = compilationFilterComplex(req, s, plan)
	if !strings.Contains(fc, "xfade=transition=zoomin:duration=0.400") {
		t.Errorf("zoom sem zoomin:\n%s", fc)
	}
	if strings.Contains(fc, "gblur") {
		t.Errorf("zoom não devia ter gblur:\n%s", fc)
	}
}

func TestClipCardText(t *testing.T) {
	meta := ClipMeta{Version: 1, Map: "de_dust2", Round: 12,
		Kills: []ClipKillMeta{{Offset: 5}, {Offset: 6}, {Offset: 7}}}
	label, detail, ok := clipCardText(meta, true, "qualquer.mp4")
	if !ok || label != "Dust II" || detail != "ROUND 12 · 3 KILLS" {
		t.Errorf("metadado: %q %q %v", label, detail, ok)
	}
	// Sem metadado: só o que o nome do arquivo entrega.
	label, detail, ok = clipCardText(ClipMeta{}, false, "de_mirage_jogador_round07_seq-001.mp4")
	if !ok || label != "Mirage" || detail != "ROUND 7" {
		t.Errorf("nome do arquivo: %q %q %v", label, detail, ok)
	}
	// Sem dado nenhum: sem cartão (nunca inventa).
	if _, _, ok = clipCardText(ClipMeta{}, false, "video-qualquer.mp4"); ok {
		t.Error("clip sem dado não devia ter cartão")
	}
	// Uma kill no singular; mapa sem round mostra só as kills.
	meta = ClipMeta{Version: 1, Map: "de_ancient", Kills: []ClipKillMeta{{Offset: 3}}}
	label, detail, ok = clipCardText(meta, true, "x.mp4")
	if !ok || label != "Ancient" || detail != "1 KILL" {
		t.Errorf("singular: %q %q %v", label, detail, ok)
	}
}

func TestGenerateIntroStylesECard(t *testing.T) {
	if findIntroFont() == "" {
		t.Skip("sem fonte do sistema neste ambiente")
	}
	for _, style := range []string{"classica", "minimalista", "impacto", "desconhecido"} {
		dir := filepath.Join(t.TempDir(), style)
		pattern, err := generateIntroFrames(introSpec{
			Title: "MEU CANAL", Subtitle: "Fragmovie • 8 clips",
			Width: 960, Height: 540, Style: style,
		}, dir)
		if err != nil {
			t.Fatalf("estilo %s: %v", style, err)
		}
		if !strings.HasSuffix(pattern, "intro-%03d.png") {
			t.Errorf("estilo %s: padrão %s", style, pattern)
		}
		entries, _ := os.ReadDir(dir)
		if len(entries) != int(introDurSec*introFPS) {
			t.Errorf("estilo %s: %d frames", style, len(entries))
		}
		mid, err := os.Stat(filepath.Join(dir, "intro-060.png"))
		if err != nil || mid.Size() < 5000 {
			t.Errorf("estilo %s: frame do meio suspeito: %v", style, err)
		}
	}
	dir := t.TempDir()
	pattern, err := generateClipCardFrames(clipCardSpec{
		MapLabel: "Dust II", Detail: "ROUND 12 · 3 KILLS", Width: 960, Height: 540,
	}, dir)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(pattern, "card-%03d.png") {
		t.Errorf("padrão do cartão %s", pattern)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != int(cardDurSec*cardFPS) {
		t.Errorf("cartão: %d frames", len(entries))
	}
	mid, err := os.Stat(filepath.Join(dir, "card-040.png"))
	if err != nil || mid.Size() < 2000 {
		t.Errorf("frame do cartão suspeito: %v", err)
	}
}

// QA visual: compõe frames da intro (3 estilos) e do cartão sobre
// um frame real de gameplay e salva em CS2CLIPEI_QA_DIR (promo/).
// Sem a variável, o teste é pulado — ele existe para conferir o
// desenho antes de entregar, não para travar o CI.
func TestQAIntroECardFrames(t *testing.T) {
	qaDir := os.Getenv("CS2CLIPEI_QA_DIR")
	if qaDir == "" {
		t.Skip("CS2CLIPEI_QA_DIR não definido")
	}
	if findIntroFont() == "" {
		t.Skip("sem fonte do sistema neste ambiente")
	}
	bg := qaBackground(t)
	parsed, err := loadDrawFont()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(qaDir, 0o755); err != nil {
		t.Fatal(err)
	}
	save := func(name string, overlay *image.NRGBA) {
		out := image.NewNRGBA(bg.Bounds())
		copy(out.Pix, bg.Pix)
		blit(out, overlay, 0, 0, 1)
		f, err := os.Create(filepath.Join(qaDir, name))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, out); err != nil {
			t.Fatal(err)
		}
	}
	for _, style := range []string{"classica", "minimalista", "impacto"} {
		spec := introSpec{Title: "MEU CANAL", Subtitle: "Fragmovie • 8 clips",
			Width: 1920, Height: 1080, Style: style}
		titleFace, err := faceAt(parsed, introTitleSize(style, 1080))
		if err != nil {
			t.Fatal(err)
		}
		smallFace, err := faceAt(parsed, 30)
		if err != nil {
			t.Fatal(err)
		}
		layers := buildIntroLayers(spec, titleFace, smallFace)
		save("intro-"+style+"-qa.png", introFrame(spec, layers, 1.7))
	}
	cardSpec := clipCardSpec{MapLabel: "Dust II", Detail: "ROUND 12 · 3 KILLS",
		Width: 1920, Height: 1080}
	mapFace, err := faceAt(parsed, 54)
	if err != nil {
		t.Fatal(err)
	}
	smallFace, err := faceAt(parsed, 26)
	if err != nil {
		t.Fatal(err)
	}
	save("cartao-clip-qa.png",
		clipCardFrame(cardSpec, buildClipCardLayers(cardSpec, mapFace, smallFace), 1.2))
	// Cartão só com mapa (clip sem round/kills no metadado).
	cardSpec.Detail = ""
	save("cartao-clip-so-mapa-qa.png",
		clipCardFrame(cardSpec, buildClipCardLayers(cardSpec, mapFace, smallFace), 1.2))
}

func qaBackground(t *testing.T) *image.NRGBA {
	t.Helper()
	// Frame real de gameplay do promo, quando presente.
	for _, name := range []string{"gameplay-qa-bg.png"} {
		f, err := os.Open(filepath.Join("..", "promo", "shots", name))
		if err != nil {
			continue
		}
		img, err := png.Decode(f)
		_ = f.Close()
		if err != nil {
			continue
		}
		out := image.NewNRGBA(image.Rect(0, 0, 1920, 1080))
		for y := 0; y < 1080; y++ {
			for x := 0; x < 1920; x++ {
				out.Set(x, y, img.At(x, y))
			}
		}
		return out
	}
	// Fallback: gradiente escuro sintético.
	out := image.NewNRGBA(image.Rect(0, 0, 1920, 1080))
	for y := 0; y < 1080; y++ {
		for x := 0; x < 1920; x++ {
			v := uint8(30 + 50*y/1080)
			out.SetNRGBA(x, y, color.NRGBA{v, v + 6, v + 14, 255})
		}
	}
	return out
}

// Sintético etapa 2 com FFmpeg real: clips + música com batida +
// metadado -> whip + speed ramp + intro impacto + cartões, tudo
// ligado, compilação válida na duração planejada.
func TestFragmovieEtapa2Synthetic(t *testing.T) {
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
	mkClip := func(name string, freq string) string {
		p := filepath.Join(dir, name)
		cmd := exec.Command(ffmpeg, "-y",
			"-f", "lavfi", "-i", "testsrc2=size=1280x720:rate=30:duration=8",
			"-f", "lavfi", "-i", "sine=frequency="+freq+":duration=8",
			"-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac", "-shortest", p)
		if b, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("clip %s: %v\n%s", name, err, b)
		}
		return p
	}
	clipA := mkClip("de_dust2_jogador_round12_seq-001.mp4", "440")
	clipB := mkClip("de_mirage_jogador_round07_seq-001.mp4", "660")
	metaA := ClipMeta{Version: 1, Map: "de_dust2", Player: "jogador", Round: 12, Duration: 8,
		Kills: []ClipKillMeta{{Offset: 5.3, Weapon: "AK-47", Headshot: true}}}
	metaB := ClipMeta{Version: 1, Map: "de_mirage", Player: "jogador", Round: 7, Duration: 8,
		Kills: []ClipKillMeta{{Offset: 5.1, Weapon: "AWP"}, {Offset: 6.1, Weapon: "AWP"}}}
	if err := writeClipMeta(clipA, metaA); err != nil {
		t.Fatal(err)
	}
	if err := writeClipMeta(clipB, metaB); err != nil {
		t.Fatal(err)
	}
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
		Transition: "whip", TransitionSec: 0.4,
		MusicPath: music, MusicVolume: 30, Preset: "fragmovie",
		IntroStyle: "impacto", SpeedRamp: "ligado", ClipCards: "ligado",
	}, s)
	plan := compilationPlan{Clips: req.Clips, MusicPath: music}
	anchors := make([]float64, 2)
	weights := make([]float64, 2)
	exact := make([]bool, 2)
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
		exact[i] = true
	}
	transSec := effectiveTransitionSec(req)
	frag := planFragmovie(plan.Durations, anchors, weights, info, fragOptions{
		TransitionSec: transSec, SpeedRamp: true, AnchorExact: exact,
	})
	plan.Sync, plan.MusicStart, plan.Anchors, plan.TotalSec =
		frag.Clips, frag.MusicStart, frag.Anchors, frag.TotalSec
	for i, cs := range frag.Clips {
		if cs.RampSpeed == 0 {
			t.Fatalf("clip %d sem speed ramp no sintético: %+v", i, cs)
		}
	}
	introPattern, err := generateIntroFrames(introSpec{
		Title: "MEU CANAL", Subtitle: "Fragmovie • 2 clips",
		Width: 1920, Height: 1080, Style: "impacto",
	}, filepath.Join(dir, "intro"))
	if err != nil {
		t.Fatal(err)
	}
	plan.IntroPattern = introPattern
	plan.CardPatterns = make([]string, 2)
	plan.CardStarts = make([]float64, 2)
	metas := []ClipMeta{metaA, metaB}
	cursor := 0.0
	for i, c := range req.Clips {
		start := cursor
		if i > 0 {
			start += transSec
		} else {
			start = introDurSec + 0.15
		}
		cursor += frag.Clips[i].Duration - transSec
		label, detail, ok := clipCardText(metas[i], true, c)
		if !ok {
			t.Fatalf("clip %d sem texto de cartão", i)
		}
		pattern, err := generateClipCardFrames(clipCardSpec{
			MapLabel: label, Detail: detail, Width: 1920, Height: 1080,
		}, filepath.Join(dir, "card", string(rune('a'+i))))
		if err != nil {
			t.Fatal(err)
		}
		plan.CardPatterns[i] = pattern
		plan.CardStarts[i] = start
	}
	out := filepath.Join(dir, "fragmovie-etapa2.mp4")
	cmd := exec.Command(ffmpeg, compilationArgs(req, s, plan, out)...)
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("sintético etapa 2 falhou: %v\n%s", err, b)
	}
	mi, err := probeMedia(context.Background(), out)
	if err != nil || !mi.hasVideo || !mi.hasAudio {
		t.Fatalf("saída inválida: %v %+v", err, mi)
	}
	if mi.width != 1920 || mi.height != 1080 {
		t.Errorf("saída %dx%d", mi.width, mi.height)
	}
	if math.Abs(mi.duration-plan.TotalSec) > 1 {
		t.Errorf("duração %.2f, esperava ~%.2f (ramp/whip não podem deslocar o total)",
			mi.duration, plan.TotalSec)
	}
}
