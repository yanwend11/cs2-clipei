package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yanwend11/cs2-clipei/core/sequences"
)

func editTestSettings() Settings {
	s := defaultSettings()
	s.Width, s.Height, s.FPS = 1920, 1080, 60
	return normalizeSettings(s)
}

func editTestPlan() editPlan {
	return editPlan{
		Duration: 8, Width: 1920, Height: 1080,
		FontPath:  `C:\Windows\Fonts\arialbd.ttf`,
		TitleFile: `C:\Users\teste\title.txt`,
		KillTexts: []editKillText{{At: 5, Text: "Jogador eliminou Vitima com AK-47 — headshot"}},
		KillFiles: []string{`C:\Users\teste\kill-01.txt`},
	}
}

func filterOf(t *testing.T, args []string) string {
	t.Helper()
	for i, a := range args {
		if a == "-filter_complex" && i+1 < len(args) {
			return args[i+1]
		}
	}
	t.Fatalf("sem -filter_complex em %v", args)
	return ""
}

// Desligado = pipeline idêntico: nenhum FFmpeg extra e o mux de
// sempre byte a byte igual.
func TestEditDisabledIsIdenticalPipeline(t *testing.T) {
	s := editTestSettings()
	if editEnabled(s) {
		t.Fatal("edição deveria vir desligada por padrão")
	}
	if args := editArgs("clip.mp4", "out.mp4", s, editTestPlan()); args != nil {
		t.Fatalf("desligado deveria gerar args nil, veio %v", args)
	}
	want := []string{"-y", "-i", "video.mp4", "-i", "audio.wav",
		"-map", "0:v:0", "-map", "1:a:0", "-c:v", "copy",
		"-c:a", "aac", "-b:a", "160k", "-ar", "48000", "-ac", "2",
		"-af", "apad", "-shortest", "-movflags", "+faststart", "clip.mp4"}
	got := muxArgs("video.mp4", "audio.wav", "clip.mp4")
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Fatalf("mux mudou:\n got %v\nwant %v", got, want)
	}
	if editSummary(s, 0) != "" {
		t.Fatal("summary de desligado deveria ser vazio")
	}
}

// Regressão v0.40.0: a música escolhida na aba Compilação mora em
// EditMusicPath e NÃO pode ligar a edição automática por clip —
// render da Biblioteca gerava um segundo MP4 "-editado.mp4" com a
// música sem o usuário pedir.
func TestCompilationMusicDoesNotTriggerClipEdit(t *testing.T) {
	s := editTestSettings()
	s.EditMusicPath = "musica-da-compilacao.mp3"
	s.EditMusicVolume = 18
	s.EditMusicDucking = true
	if editEnabled(s) {
		t.Fatal("música da compilação ligou a edição automática por clip")
	}
	if args := editArgs("clip.mp4", "clip-editado.mp4", s, editTestPlan()); args != nil {
		t.Fatalf("só música deveria gerar args nil, veio %v", args)
	}
	// E após a normalização (settings reais), continua desligado
	// com a música preservada para a Compilação.
	s = normalizeSettings(s)
	if editEnabled(s) {
		t.Fatal("após normalize, música da compilação ligou a edição por clip")
	}
	if s.EditMusicPath != "musica-da-compilacao.mp3" {
		t.Fatalf("música da compilação deveria ser preservada, veio %q", s.EditMusicPath)
	}
}

func TestEditVerticalCropVsBlur(t *testing.T) {
	s := editTestSettings()
	s.EditVertical = "crop"
	f := filterOf(t, editArgs("clip.mp4", "clip-vertical.mp4", s, editTestPlan()))
	if !strings.Contains(f, "scale=1080:1920:force_original_aspect_ratio=increase,crop=1080:1920") {
		t.Fatalf("crop central ausente: %s", f)
	}
	if strings.Contains(f, "gblur") || strings.Contains(f, "split") {
		t.Fatalf("crop não deveria ter blur/split: %s", f)
	}
	if p := editOutputPath("/saida/clip.mp4", s); p != "/saida/clip-vertical.mp4" {
		t.Fatalf("sufixo vertical errado: %s", p)
	}

	s.EditVertical = "blur"
	f = filterOf(t, editArgs("clip.mp4", "clip-vertical.mp4", s, editTestPlan()))
	for _, want := range []string{"split=2", "gblur=sigma=40",
		"scale=1080:1920:force_original_aspect_ratio=decrease",
		"overlay=(W-w)/2:(H-h)/2"} {
		if !strings.Contains(f, want) {
			t.Fatalf("blur sem %q: %s", want, f)
		}
	}

	s.EditVertical = ""
	s.EditProgressBar = true
	if p := editOutputPath("/saida/clip.mp4", s); p != "/saida/clip-editado.mp4" {
		t.Fatalf("sufixo editado errado: %s", p)
	}
	f = filterOf(t, editArgs("clip.mp4", "clip-editado.mp4", s, editTestPlan()))
	if !strings.Contains(f, "scale=1920:1080") {
		t.Fatalf("sem vertical deveria manter o tamanho do clip: %s", f)
	}
}

func TestEditIntroOutroMusicDuckingProgress(t *testing.T) {
	s := editTestSettings()
	s.EditIntro, s.EditOutro = true, true
	s.EditTitle = "Meu Canal"
	s.EditMusicPath = "musica.mp3"
	s.EditMusicVolume = 18
	s.EditMusicDucking = true
	s.EditProgressBar = true
	plan := editTestPlan()
	plan.MusicPath = "musica.mp3"
	args := editArgs("clip.mp4", "out.mp4", s, plan)
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "-stream_loop -1 -i musica.mp3") {
		t.Fatalf("música deveria entrar em loop: %v", args)
	}
	f := filterOf(t, args)
	for _, want := range []string{
		"color=c=0x12141a", "concat=n=3:v=1:a=1", "anullsrc",
		"sidechaincompress=threshold=0.03", "volume=0.180",
		"amix=inputs=2:duration=first:dropout_transition=0:normalize=0",
		"drawbox=x=0:y=h-8:w='iw*min(t/8.000\\,1)'",
		"textfile='C\\:/Users/teste/title.txt':expansion=none",
	} {
		if !strings.Contains(f, want) {
			t.Fatalf("filtro sem %q:\n%s", want, f)
		}
	}
	// Sem ducking: volume fixo, sem sidechain.
	s.EditMusicDucking = false
	f = filterOf(t, editArgs("clip.mp4", "out.mp4", s, plan))
	if strings.Contains(f, "sidechaincompress") {
		t.Fatalf("sem ducking não deveria ter sidechain: %s", f)
	}
	if !strings.Contains(f, "volume=0.180") {
		t.Fatalf("volume fixo ausente: %s", f)
	}
	// Só intro: concat de 2 segmentos.
	s.EditOutro = false
	f = filterOf(t, editArgs("clip.mp4", "out.mp4", s, plan))
	if !strings.Contains(f, "concat=n=2:v=1:a=1") {
		t.Fatalf("só intro deveria ser concat n=2: %s", f)
	}
}

// Sincronia tick -> tempo e filtro só-kills-do-jogador-na-janela.
func TestKillTextsSyncAndFilter(t *testing.T) {
	entry := LibraryEntry{Summary: DemoSummary{
		TickRate: 64,
		Players: []Player{
			{SteamID: "111", Name: "Jogador"},
			{SteamID: "222", Name: "Vitima"},
			{SteamID: "333", Name: "Outro"},
		},
		Kills: []Kill{
			{Tick: 900, AttackerSteamID: "111", VictimSteamID: "222", Weapon: "AK-47"},                  // antes da janela
			{Tick: 1320, AttackerSteamID: "111", VictimSteamID: "222", Weapon: "AK-47", Headshot: true}, // 5.0s
			{Tick: 1400, AttackerSteamID: "333", VictimSteamID: "222", Weapon: "AWP"},                   // outro jogador
			{Tick: 2000, AttackerSteamID: "111", VictimSteamID: "333", Weapon: "Desert Eagle"},          // borda final: 15.625s
			{Tick: 2100, AttackerSteamID: "111", VictimSteamID: "222", Weapon: "AK-47"},                 // depois da janela
		},
	}}
	seq := sequences.Sequence{StartTick: 1000, EndTick: 2000}
	got := killTextsForClip(entry, seq, "111", "Jogador")
	if len(got) != 2 {
		t.Fatalf("esperava 2 textos, veio %d: %+v", len(got), got)
	}
	if got[0].At != 5.0 {
		t.Fatalf("tick 1320 a 64tps desde 1000 deveria ser 5.0s, veio %v", got[0].At)
	}
	if got[0].Text != "Jogador eliminou Vitima com AK-47 — headshot" {
		t.Fatalf("texto errado: %q", got[0].Text)
	}
	if got[1].At != 15.625 || !strings.Contains(got[1].Text, "eliminou Outro") {
		t.Fatalf("segundo texto errado: %+v", got[1])
	}

	// No filtro, o texto aparece com enable na janela certa.
	s := editTestSettings()
	s.EditKillTexts = true
	plan := editTestPlan()
	plan.KillTexts = got[:1]
	f := filterOf(t, editArgs("clip.mp4", "out.mp4", s, plan))
	if !strings.Contains(f, "enable='between(t,5.000,7.200)'") {
		t.Fatalf("enable do texto de kill errado: %s", f)
	}
}

// Texto do usuário nunca vira sintaxe de filtro (textfile +
// expansion=none); caminho Windows é escapado.
func TestEditTextEscaping(t *testing.T) {
	if got := filterPathEscape(`C:\Windows\Fonts\arialbd.ttf`); got != `C\:/Windows/Fonts/arialbd.ttf` {
		t.Fatalf("escape de caminho errado: %q", got)
	}
	s := editTestSettings()
	s.EditKillTexts = true
	plan := editTestPlan()
	plan.KillTexts = []editKillText{{At: 1, Text: `100%: "nick" [x]; a,b`}}
	f := filterOf(t, editArgs("clip.mp4", "out.mp4", s, plan))
	if strings.Contains(f, "100%") || strings.Contains(f, "nick") {
		t.Fatalf("texto do usuário vazou para o filtro: %s", f)
	}
	if !strings.Contains(f, "expansion=none") || !strings.Contains(f, "textfile=") {
		t.Fatalf("drawtext deveria usar textfile+expansion=none: %s", f)
	}
	if !strings.Contains(f, `fontfile='C\:/Windows/Fonts/arialbd.ttf'`) {
		t.Fatalf("fontfile Windows não escapado: %s", f)
	}
}

func TestEditNormalizeSettings(t *testing.T) {
	s := editTestSettings()
	s.EditVertical = "blur"
	s.EditIntro, s.EditOutro, s.EditKillTexts, s.EditProgressBar = true, true, true, true
	s.EditCardSec = 99
	s.EditMusicVolume = 500
	s.EditTitle = strings.Repeat("x", 200)
	s = normalizeSettings(s)
	if s.EditVertical != "" || s.EditIntro || s.EditOutro || s.EditKillTexts || s.EditProgressBar || editEnabled(s) || s.EditCardSec != 3 || s.EditMusicVolume != 100 || len(s.EditTitle) != 80 {
		t.Fatalf("normalize da edição errado: %+v", s)
	}
	// Settings antigos (campos ausentes) ganham os padrões desligados.
	s = normalizeSettings(Settings{})
	if editEnabled(s) || s.EditCardSec != 1.2 || s.EditMusicVolume != 18 {
		t.Fatalf("padrões da edição errados: %+v", s)
	}
}

// Sintético com FFmpeg real (se houver no ambiente): clip curto +
// música mono curta, edição completa (blur+intro+outro+ducking+
// texto de kill com caracteres especiais+progresso) e conferência
// de dimensões/duração/áudio com ffprobe.
func TestEditSyntheticFFmpeg(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg não disponível no ambiente")
	}
	ffprobe, err := exec.LookPath("ffprobe")
	if err != nil {
		t.Skip("ffprobe não disponível no ambiente")
	}
	font := findEditFont()
	if font == "" {
		t.Skip("nenhuma fonte do sistema para drawtext")
	}
	t.Setenv("CS2CLIPEI_FFPROBE", ffprobe)
	dir := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command(ffmpeg, append([]string{"-y", "-v", "error"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("ffmpeg %v: %v\n%s", args, err, out)
		}
	}
	clip := filepath.Join(dir, "clip.mp4")
	run("-f", "lavfi", "-i", "testsrc2=size=640x360:rate=30:duration=3",
		"-f", "lavfi", "-i", "sine=frequency=440:duration=3",
		"-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac", "-shortest", clip)
	music := filepath.Join(dir, "musica.mp3")
	run("-f", "lavfi", "-i", "sine=frequency=220:duration=1",
		"-ac", "1", "-c:a", "libmp3lame", music)
	title := filepath.Join(dir, "title.txt")
	if err := os.WriteFile(title, []byte(`Canal 100%: "teste" [ok]`), 0o644); err != nil {
		t.Fatal(err)
	}
	kill := filepath.Join(dir, "kill-01.txt")
	if err := os.WriteFile(kill, []byte("Jogador eliminou Vitima — headshot"), 0o644); err != nil {
		t.Fatal(err)
	}

	s := editTestSettings()
	s.FPS, s.Quality = 30, "leve"
	s.EditVertical = "blur"
	s.EditIntro, s.EditOutro = true, true
	s.EditMusicPath, s.EditMusicDucking = music, true
	s.EditKillTexts, s.EditProgressBar = true, true
	plan := editPlan{
		Duration: 3, Width: 640, Height: 360, FontPath: font,
		TitleFile: title, KillFiles: []string{kill},
		KillTexts: []editKillText{{At: 1, Text: "x"}}, MusicPath: music,
	}
	out := filepath.Join(dir, "clip-vertical.mp4")
	run(editArgs(clip, out, s, plan)[1:]...) // run() já põe -y
	info, err := probeMedia(context.Background(), out)
	if err != nil {
		t.Fatal(err)
	}
	if info.width != 1080 || info.height != 1920 {
		t.Fatalf("vertical deveria ser 1080x1920, veio %dx%d", info.width, info.height)
	}
	wantDur := 3 + 2*s.EditCardSec
	if info.duration < wantDur-0.6 || info.duration > wantDur+0.6 {
		t.Fatalf("duração %.2fs, esperado ~%.2fs (clip+intro+outro)", info.duration, wantDur)
	}
	if !info.hasVideo || !info.hasAudio {
		t.Fatalf("saída sem vídeo/áudio: %+v", info)
	}
	// O clip original não foi tocado.
	orig, err := probeMedia(context.Background(), clip)
	if err != nil || orig.width != 640 || orig.height != 360 {
		t.Fatalf("clip original alterado: %+v %v", orig, err)
	}
}
