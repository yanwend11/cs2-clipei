package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yanwend11/cs2-clipei/core/sequences"
)

// Tudo desligado (padrão): nenhum comando visual, encode sem filtro.
func TestVisualDefaultsOff(t *testing.T) {
	s := normalizeSettings(Settings{})
	if cmds := visualCommands(s); len(cmds) != 0 {
		t.Fatalf("visualCommands padrão = %v, want vazio", cmds)
	}
	if g := colorGradeFilter(s); g != "" {
		t.Fatalf("colorGradeFilter padrão = %q, want vazio", g)
	}
	if !strings.Contains(encoderPreset(s), "-vf format=yuv420p") {
		t.Fatalf("encoderPreset padrão mudou: %s", encoderPreset(s))
	}
	cfg := buildBatchRenderCfg("C:/demos/x.dem", "player", "76561198000000000", 6,
		"cs2clipei-record/batch-1", mirvPovSeqs(), s)
	for _, bad := range []string{"mirv_fov", "mirv_viewmodel", "mirv_deathmsg colors",
		"mirv_colors", "r_dof_override", "fog_override", "fog_color", "view_punch_decay", "eq="} {
		if strings.Contains(cfg, bad) {
			t.Fatalf("cfg padrão contém %q", bad)
		}
	}
}

// Efeitos ligados: comandos presentes, antes do playdemo e
// reaplicados na preparação (antes do record), nos dois modos.
func TestVisualCommandsBothModes(t *testing.T) {
	base := Settings{Fov: 100, Viewmodel: "compacto",
		KillfeedColorT: "red", KillfeedColorCT: "blue",
		ElementColors: "vermelho-azul", Dof: "suave", Fog: "azul",
		CameraCleanup: true, ColorGrade: "vivido"}
	for _, mirv := range []bool{false, true} {
		s := base
		s.MirvPov = mirv
		s = normalizeSettings(s)
		cfg := buildBatchRenderCfg("C:/demos/x.dem", "player", "76561198000000000", 6,
			"cs2clipei-record/batch-1", mirvPovSeqs(), s)
		for _, want := range []string{
			"mirv_fov handleZoom enabled 1", "mirv_fov 100",
			"mirv_viewmodel enabled 1", "mirv_viewmodel set 2.5 0 -2 68 *",
			"mirv_deathmsg colors t red", "mirv_deathmsg colors ct blue",
			"mirv_colors smokes t red", "mirv_colors trails ct blue",
			"mirv_colors glow t red", "mirv_colors teamid ct blue",
			"r_dof_override 1",
			// Fog nos DOIS sistemas (v0.4.1): clássico do cliente
			// (fog_*) + override do mundo (fog_override_*), com skybox.
			"fog_override 1", "fog_enable 1", "fog_color 60 100 165",
			"fog_start 120", "fog_end 1500", "fog_maxdensity 0.8",
			"fog_enableskybox 1", "fog_colorskybox 60 100 165",
			"fog_override_enable 1", "fog_override_color 60 100 165",
			"fog_override_exponent 1",
			"view_punch_decay 999", "eq=saturation=1.35",
		} {
			if !strings.Contains(cfg, want) {
				t.Fatalf("mirv=%v cfg sem %q", mirv, want)
			}
		}
		if strings.Index(cfg, "mirv_colors smokes") > strings.Index(cfg, "playdemo") {
			t.Fatalf("mirv=%v cores precisam estar ativas antes do playdemo (criação da entidade)", mirv)
		}
		if strings.Count(cfg, "mirv_fov 100") < 2 {
			t.Fatalf("mirv=%v efeito precisa reaplicar na preparação do clip", mirv)
		}
		// Nenhuma linha de cfg acima do limite seguro do console.
		for _, line := range strings.Split(cfg, "\n") {
			if len(line) > 500 {
				t.Fatalf("mirv=%v linha de cfg com %d chars: %s", mirv, len(line), line)
			}
		}
	}
}

// Valores inválidos em settings viram desligado, nunca comando torto.
func TestVisualNormalizeRejectsGarbage(t *testing.T) {
	s := normalizeSettings(Settings{Fov: 999, Viewmodel: "x; quit",
		KillfeedColorT: "roxo", ElementColors: "neon", Dof: "max",
		Fog: "tempestade", ColorGrade: "sepia; rm"})
	if s.Fov != 0 || s.Viewmodel != "" || s.KillfeedColorT != "" ||
		s.ElementColors != "" || s.Dof != "" || s.Fog != "" || s.ColorGrade != "" {
		t.Fatalf("normalize não limpou lixo: %+v", s)
	}
	if cmds := visualCommands(s); len(cmds) != 0 {
		t.Fatalf("visualCommands com lixo = %v", cmds)
	}
}

// Grade entra no encode uma vez; concat re-encode não aplica de novo.
func TestColorGradeEncode(t *testing.T) {
	s := normalizeSettings(Settings{ColorGrade: "cinema"})
	if !strings.Contains(encoderPreset(s), "-vf eq=saturation=0.85") {
		t.Fatalf("encoderPreset sem grade: %s", encoderPreset(s))
	}
	args := strings.Join(concatArgs("list.txt", "out.mp4", s, false), " ")
	if strings.Contains(args, "eq=") {
		t.Fatalf("concat re-encode aplicaria a cor duas vezes: %s", args)
	}
}

// v0.5.1: fog reaplicado no tick do record start de TODOS os clips
// do batch (o jogo pode resetar o fog do mapa no seek/round), e
// settings de efeitos persistem em round-trip no disco.
func TestFogReappliedEveryClipAndSettingsRoundTrip(t *testing.T) {
	seqs := []sequences.Sequence{
		{ID: "seq-001", StartTick: 6400, EndTick: 6912, Round: 3},
		{ID: "seq-002", StartTick: 12800, EndTick: 13312, Round: 5},
		{ID: "seq-003", StartTick: 13500, EndTick: 14012, Round: 5},
	}
	for _, mirv := range []bool{false, true} {
		s := normalizeSettings(Settings{Fog: "escuro", MirvPov: mirv})
		cfg := buildBatchRenderCfg("C:/demos/x.dem", "player", "76561198000000000", 6,
			"cs2clipei-record/batch-1", seqs, s)
		for _, seq := range seqs {
			needle := "mirv_cmd addAtTick " + itoa(seq.StartTick) + " \""
			idx := strings.Index(cfg, needle)
			found := false
			for idx >= 0 {
				end := strings.Index(cfg[idx:], "\n")
				if strings.Contains(cfg[idx:idx+end], "fog_color 22 26 36") {
					found = true
					break
				}
				next := strings.Index(cfg[idx+1:], needle)
				if next < 0 {
					break
				}
				idx += 1 + next
			}
			if !found {
				t.Fatalf("mirv=%v fog não reaplicado no record start tick %d", mirv, seq.StartTick)
			}
		}
	}
	// Round-trip: salvar e reler settings mantém fog e posição.
	dir := t.TempDir()
	st := &store{dir: dir, settings: normalizeSettings(Settings{
		Fog: "azul", InputOverlay: true, InputOverlayPos: "personalizada",
		InputOverlayX: 20, InputOverlayY: 75})}
	if err := st.saveSettings(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "settings.json")); err != nil {
		t.Fatal(err)
	}
	// loadStore usa dataDir(); simula a leitura do mesmo arquivo.
	b, err := os.ReadFile(filepath.Join(dir, "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"fog": "azul"`) ||
		!strings.Contains(string(b), `"inputOverlayPos": "personalizada"`) ||
		!strings.Contains(string(b), `"inputOverlayX": 20`) {
		t.Fatalf("settings.json sem os campos: %s", b)
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	digits := ""
	for n > 0 {
		digits = string(rune('0'+n%10)) + digits
		n /= 10
	}
	return digits
}

// Motion blur (v0.11.0): sampler do mirv_streams. Ligado, record
// fps vira a amostragem e o afxDefault aponta para o sampler que
// sai no fps do clip; desligado, cfg idêntico ao padrão.
func TestMotionBlurSamplerCfg(t *testing.T) {
	for _, mirv := range []bool{false, true} {
		s := normalizeSettings(Settings{FPS: 60, MotionBlur: 600, MirvPov: mirv})
		cfg := buildBatchRenderCfg("C:/demos/x.dem", "player", "76561198000000000", 6,
			"cs2clipei-record/batch-1", mirvPovSeqs(), s)
		for _, want := range []string{
			"mirv_streams record fps 600",
			"mirv_streams settings add sampler cs2clipeiBlur",
			"mirv_streams settings edit cs2clipeiBlur settings cs2clipei",
			"mirv_streams settings edit cs2clipeiBlur fps 60",
			"mirv_streams settings edit cs2clipeiBlur method rectangle",
			"mirv_streams settings edit cs2clipeiBlur exposure 0.65",
			"mirv_streams settings edit afxDefault settings cs2clipeiBlur",
			"mirv_streams record startMovieWav 1",
		} {
			if !strings.Contains(cfg, want) {
				t.Fatalf("mirvPov=%v cfg sem %q", mirv, want)
			}
		}
		// Sampler criado uma vez só (duplicado gera warning e
		// mantém o antigo); tick 32 só reaplica fps/afxDefault.
		if n := strings.Count(cfg, "settings add sampler"); n != 1 {
			t.Fatalf("mirvPov=%v sampler criado %d vezes", mirv, n)
		}
		if !strings.Contains(cfg, "addAtTick 32") ||
			!strings.Contains(cfg, "record fps 600; mirv_streams record startMovieWav 1; mirv_streams settings edit afxDefault settings cs2clipeiBlur") {
			t.Fatalf("mirvPov=%v tick32 sem reaplicação do sampler", mirv)
		}
	}
	// Desligado e inválido: nenhum sampler, record fps = fps do clip.
	for _, mb := range []int{0, 123, 60} {
		s := normalizeSettings(Settings{FPS: 60, MotionBlur: mb})
		cfg := buildBatchRenderCfg("C:/demos/x.dem", "player", "76561198000000000", 6,
			"cs2clipei-record/batch-1", mirvPovSeqs(), s)
		if strings.Contains(cfg, "sampler") || strings.Contains(cfg, "cs2clipeiBlur") {
			t.Fatalf("motionBlur=%d não deveria gerar sampler", mb)
		}
		if !strings.Contains(cfg, "mirv_streams record fps 60") ||
			!strings.Contains(cfg, "settings edit afxDefault settings cs2clipei\n") {
			t.Fatalf("motionBlur=%d cfg padrão mudou", mb)
		}
	}
	if f := motionBlurFactor(Settings{FPS: 60, MotionBlur: 900}); f != 15 {
		t.Fatalf("fator 900/60 = %d, want 15", f)
	}
	if !strings.Contains(visualSummary(Settings{FPS: 60, MotionBlur: 300}), "motion blur 300") {
		t.Fatal("visualSummary sem motion blur")
	}
}

// Céu (v0.31.0): mirv_sky color/clouds nos dois modos, reaplicado
// por clip; desligado, cfg idêntico ao sem efeito.
func TestSkyColorCommands(t *testing.T) {
	for _, mirv := range []bool{false, true} {
		s := normalizeSettings(Settings{SkyColor: "por-do-sol", MirvPov: mirv})
		cfg := buildBatchRenderCfg("C:/demos/x.dem", "player", "76561198000000000", 6,
			"cs2clipei-record/batch-1", mirvPovSeqs(), s)
		for _, want := range []string{
			"mirv_sky color 255 140 80 255",
			"mirv_sky clouds color 255 180 140",
		} {
			if !strings.Contains(cfg, want) {
				t.Fatalf("mirv=%v cfg sem %q", mirv, want)
			}
			if strings.Count(cfg, want) < 2 {
				t.Fatalf("mirv=%v %q precisa reaplicar na preparação/record", mirv, want)
			}
		}
		if strings.Contains(cfg, "mirv_sky material") {
			t.Fatalf("mirv=%v skybox customizado fora do escopo", mirv)
		}
	}
	// Sem nuvens: só o draw 0, sem tingir.
	s := normalizeSettings(Settings{SkyColor: "sem-nuvens"})
	cmds := strings.Join(visualCommands(s), "; ")
	if cmds != "mirv_sky clouds draw 0" {
		t.Fatalf("sem-nuvens = %q", cmds)
	}
	// Lixo vira desligado; padrão não tem mirv_sky nenhum.
	if got := normalizeSettings(Settings{SkyColor: "neon; quit"}).SkyColor; got != "" {
		t.Fatalf("skyColor lixo = %q", got)
	}
	cfg := buildBatchRenderCfg("C:/demos/x.dem", "player", "76561198000000000", 6,
		"cs2clipei-record/batch-1", mirvPovSeqs(), normalizeSettings(Settings{}))
	if strings.Contains(cfg, "mirv_sky") {
		t.Fatal("cfg padrão contém mirv_sky")
	}
	// Todos os presets geram só comandos mirv_sky válidos (0-255).
	for id := range skyPresets {
		for _, c := range visualCommands(normalizeSettings(Settings{SkyColor: id})) {
			if !strings.HasPrefix(c, "mirv_sky color ") &&
				!strings.HasPrefix(c, "mirv_sky clouds color ") &&
				!strings.HasPrefix(c, "mirv_sky clouds draw ") {
				t.Fatalf("preset %s comando inesperado %q", id, c)
			}
		}
	}
}
