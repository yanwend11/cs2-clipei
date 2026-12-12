package main

import "fmt"

// Pacote visual (v0.4.0): efeitos cfg puros do AfxHookSource2 oficial
// + color correction no encode. Sintaxes validadas na wiki oficial
// do HLAE (Source2:Commands e páginas mirv_fov/mirv_viewmodel/
// mirv_colors/mirv_deathmsg) e na lista de convars do CS2
// (r_dof_override_*, fog_override_*, view_punch_decay,
// r_drawviewmodel, cl_usenewbob). Tudo desligado por padrão: sem
// efeito ativo, visualCommands é vazio e o cfg/encode são idênticos
// aos de antes.
//
// Timing: os comandos entram no mesmo conjunto da HUD — escritos no
// cfg antes do playdemo e reaplicados na preparação de cada clip
// (prepareAt), antes do spec lock. Isso cobre o que a wiki exige:
// cores de smoke/trails só valem na criação da entidade (comando já
// ativo quando a demo chega lá) e glow/teamid atualizam ao trocar o
// jogador espectado (o spec lock vem depois, no mesmo ponto).

var namedColors = map[string]bool{
	"red": true, "green": true, "blue": true, "yellow": true,
	"cyan": true, "magenta": true, "white": true, "black": true,
}

// visualCommands returns the console commands for the enabled visual
// effects, in both render modes (official HLAE and mirv_pov fork —
// the fork syncs upstream, so the same mirv_* commands exist there;
// none of these touch the HUD/CVar state the fork saves/restores).
func visualCommands(s Settings) []string {
	var cmds []string
	if s.Fov > 0 {
		// mirv_fov <graus>; handleZoom mantém o zoom da mira
		// telescópica sem o override por cima (wiki Source:mirv_fov).
		cmds = append(cmds, "mirv_fov handleZoom enabled 1",
			fmt.Sprintf("mirv_fov %d", s.Fov))
	}
	switch s.Viewmodel {
	case "compacto":
		// mirv_viewmodel set <X> <Y> <Z> <FOV> <0|1|*> (* = mão do jogo)
		cmds = append(cmds, "mirv_viewmodel enabled 1",
			"mirv_viewmodel set 2.5 0 -2 68 *")
	case "classico":
		cmds = append(cmds, "mirv_viewmodel enabled 1",
			"mirv_viewmodel set 1 1 -1 60 *")
	case "oculto":
		cmds = append(cmds, "r_drawviewmodel 0")
	}
	if namedColors[s.KillfeedColorT] {
		cmds = append(cmds, "mirv_deathmsg colors t "+s.KillfeedColorT)
	}
	if namedColors[s.KillfeedColorCT] {
		cmds = append(cmds, "mirv_deathmsg colors ct "+s.KillfeedColorCT)
	}
	if pair, ok := elementColorPresets[s.ElementColors]; ok {
		// mirv_colors <glow|trails|smokes|teamid> <t|ct> <cor>
		for _, el := range []string{"smokes", "trails", "glow", "teamid"} {
			cmds = append(cmds,
				"mirv_colors "+el+" t "+pair[0],
				"mirv_colors "+el+" ct "+pair[1])
		}
	}
	switch s.Dof {
	case "suave":
		cmds = append(cmds, "r_dof_override 1",
			"r_dof_override_near_crisp 0", "r_dof_override_near_blurry -100",
			"r_dof_override_far_crisp 180", "r_dof_override_far_blurry 2000")
	case "forte":
		cmds = append(cmds, "r_dof_override 1",
			"r_dof_override_near_crisp 0", "r_dof_override_near_blurry -100",
			"r_dof_override_far_crisp 100", "r_dof_override_far_blurry 800")
	}
	if fog, ok := fogPresets[s.Fog]; ok {
		// v0.4.1 (teste real do Yan, 2026-12-11): "Névoa escura"
		// não teve efeito perceptível — céu azul limpo. Causa: o
		// CS2 tem DOIS sistemas de fog e só configurávamos um.
		// fog_override_* (sem flag clientdll na lista de convars
		// atual) é o override do fog do mundo/servidor; o fog que
		// o cliente de demo desenha é o clássico fog_* (clientdll
		// cheat: fog_color/fog_start/fog_end/fog_maxdensity e os
		// *skybox), que com fog_override 1 usa esses valores — e
		// eles estavam no padrão -1 (= valores do mapa). Além
		// disso os presets eram sutis demais: start 300/end 2200/
		// densidade 0.55 com exponent 2 dá <8% de fog a 1000
		// unidades, e o céu nunca é afetado sem fog de skybox.
		// Agora os dois sistemas recebem os mesmos valores, com
		// exponent 1 (linear) e distâncias/densidade que aparecem
		// de verdade sem apagar o clip.
		cmds = append(cmds,
			"fog_override 1", "fog_enable 1",
			"fog_color "+fog.color,
			"fog_start "+fog.start,
			"fog_end "+fog.end,
			"fog_maxdensity "+fog.density,
			"fog_enableskybox 1",
			"fog_colorskybox "+fog.color,
			"fog_startskybox 0",
			"fog_endskybox 600",
			"fog_maxdensityskybox "+fog.density,
			"fog_override_enable 1",
			"fog_override_color "+fog.color,
			"fog_override_start "+fog.start,
			"fog_override_end "+fog.end,
			"fog_override_max_density "+fog.density,
			"fog_override_exponent 1")
	}
	if sky, ok := skyPresets[s.SkyColor]; ok {
		// Cores de céu/nuvens (v0.31.0) via mirv_sky do
		// AfxHookSource2 oficial (adicionado no AfxHookSource2
		// 0.37.0; sintaxe conferida no fonte oficial
		// AfxHookSource2/SceneSystem.cpp, que é o que a wiki
		// documenta):
		//   mirv_sky color <R> <G> <B> <A>  (0-255; A/255 vira o
		//     brightness scale do env_sky, RGB é o tint)
		//   mirv_sky clouds color <R> <G> <B>
		//   mirv_sky clouds draw 0|1
		// "mirv_sky material" (skybox customizado) fica fora de
		// propósito. A cor das nuvens precisa ser reaplicada se o
		// mapa mudar (aviso do próprio comando) — aqui os comandos
		// entram no mesmo conjunto reaplicado da HUD: cfg antes do
		// playdemo, preparação de cada clip e tick do record
		// start, nos dois modos (oficial e mirv_pov, que sincroniza
		// o upstream). Desligado = comando nenhum.
		if sky.color != "" {
			cmds = append(cmds, "mirv_sky color "+sky.color)
		}
		if sky.clouds != "" {
			cmds = append(cmds, "mirv_sky clouds color "+sky.clouds)
		}
		if sky.drawClouds != "" {
			cmds = append(cmds, "mirv_sky clouds draw "+sky.drawClouds)
		}
	}
	if s.CameraCleanup {
		// Sem o "soco" da câmera ao atirar e sem o bob novo da arma.
		cmds = append(cmds, "view_punch_decay 999", "cl_usenewbob 0")
	}
	return cmds
}

type skyPreset struct {
	color      string // "R G B A" do mirv_sky color ("" = não mexer)
	clouds     string // "R G B" do mirv_sky clouds color
	drawClouds string // "0"|"1" do mirv_sky clouds draw ("" = padrão)
}

// Presets de céu: o tint multiplica o material do céu do mapa,
// então valores perto de 255 tingem sem escurecer; o alfa abaixo
// de 255 também baixa o brilho do céu (noite/tempestade).
var skyPresets = map[string]skyPreset{
	"por-do-sol": {"255 140 80 255", "255 180 140", ""},
	"amanhecer":  {"255 170 190 255", "255 215 225", ""},
	"noite":      {"70 95 160 190", "80 100 145", ""},
	"tempestade": {"110 120 135 215", "85 95 110", ""},
	"roxo":       {"175 115 255 255", "205 165 255", ""},
	"sem-nuvens": {"", "", "0"},
}

// elementColorPresets: {cor T, cor CT} para smoke/trails/glow/teamid.
var elementColorPresets = map[string][2]string{
	"vermelho-azul": {"red", "blue"},
	"laranja-ciano": {"yellow", "cyan"},
	"magenta-verde": {"magenta", "green"},
	"branco-branco": {"white", "white"},
}

type fogPreset struct{ color, start, end, density string }

// Distâncias em unidades do jogo: um bombsite tem ~500-1000 de
// profundidade visível, então end 1300-1600 com densidade alta e
// exponent linear tinge o fundo de forma clara sem esconder o
// jogador (start curto mantém o primeiro plano limpo).
var fogPresets = map[string]fogPreset{
	"claro":  {"205 212 222", "120", "1600", "0.75"},
	"escuro": {"22 26 36", "80", "1300", "0.88"},
	"azul":   {"60 100 165", "120", "1500", "0.8"},
	"quente": {"195 145 95", "120", "1500", "0.8"},
}

// colorGradeFilter is the FFmpeg eq fragment for the color preset,
// applied in the recording encode (encoderPreset). It grades the
// whole frame, HUD included (v1 limitation, documented in LEIA-ME).
func colorGradeFilter(s Settings) string {
	switch s.ColorGrade {
	case "vivido":
		return "eq=saturation=1.35:contrast=1.08"
	case "cinema":
		return "eq=saturation=0.85:contrast=1.12:brightness=-0.02"
	case "frio":
		return "eq=saturation=1.05:contrast=1.05,colorbalance=bs=0.12:bm=0.06"
	case "quente":
		return "eq=saturation=1.15:contrast=1.05,colorbalance=rs=0.10:rm=0.05"
	case "pb":
		return "eq=saturation=0:contrast=1.1"
	}
	return ""
}

// visualSummary lists active effects for the job log ("" = none).
func visualSummary(s Settings) string {
	var parts []string
	if s.Fov > 0 {
		parts = append(parts, fmt.Sprintf("FOV %d", s.Fov))
	}
	if s.Viewmodel != "" {
		parts = append(parts, "viewmodel "+s.Viewmodel)
	}
	if s.KillfeedColorT != "" || s.KillfeedColorCT != "" {
		parts = append(parts, fmt.Sprintf("killfeed T=%s CT=%s", s.KillfeedColorT, s.KillfeedColorCT))
	}
	if s.ElementColors != "" {
		parts = append(parts, "cores smoke/trails/x-ray "+s.ElementColors)
	}
	if s.Dof != "" {
		parts = append(parts, "DOF "+s.Dof)
	}
	if s.Fog != "" {
		parts = append(parts, "fog "+s.Fog)
	}
	if s.SkyColor != "" {
		parts = append(parts, "céu "+s.SkyColor+" (mirv_sky)")
	}
	if s.Reshade {
		parts = append(parts, "ReShade experimental (preset do usuário)")
	}
	if s.CameraCleanup {
		parts = append(parts, "limpeza de câmera")
	}
	if s.MotionBlur > 0 {
		parts = append(parts, fmt.Sprintf("motion blur %d FPS de amostragem (render ~%dx mais lento)", s.MotionBlur, motionBlurFactor(s)))
	}
	if s.ColorGrade != "" {
		parts = append(parts, "cor "+s.ColorGrade+" (encode, atinge a HUD junto)")
	}
	if len(parts) == 0 {
		return ""
	}
	out := parts[0]
	for _, p := range parts[1:] {
		out += ", " + p
	}
	return out
}

// motionBlurFactor: quantas vezes mais frames o CS2 renderiza com
// o sampler ligado (amostragem / fps de saída), no mínimo 1.
func motionBlurFactor(s Settings) int {
	if s.MotionBlur <= 0 || s.FPS <= 0 {
		return 1
	}
	f := s.MotionBlur / s.FPS
	if f < 1 {
		return 1
	}
	return f
}

// motionBlurActive: sampler só faz sentido amostrando acima do
// fps de saída; senão o cfg fica idêntico ao caminho padrão.
func motionBlurActive(s Settings) bool {
	return (s.MotionBlur == 300 || s.MotionBlur == 600 || s.MotionBlur == 900) &&
		s.FPS > 0 && s.MotionBlur > s.FPS
}
