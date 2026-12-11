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
		cmds = append(cmds, "fog_override 1", "fog_override_enable 1",
			"fog_override_color "+fog.color,
			"fog_override_start "+fog.start,
			"fog_override_end "+fog.end,
			"fog_override_max_density "+fog.density)
	}
	if s.CameraCleanup {
		// Sem o "soco" da câmera ao atirar e sem o bob novo da arma.
		cmds = append(cmds, "view_punch_decay 999", "cl_usenewbob 0")
	}
	return cmds
}

// elementColorPresets: {cor T, cor CT} para smoke/trails/glow/teamid.
var elementColorPresets = map[string][2]string{
	"vermelho-azul":  {"red", "blue"},
	"laranja-ciano":  {"yellow", "cyan"},
	"magenta-verde":  {"magenta", "green"},
	"branco-branco":  {"white", "white"},
}

type fogPreset struct{ color, start, end, density string }

var fogPresets = map[string]fogPreset{
	"claro":  {"200 205 215", "400", "3000", "0.35"},
	"escuro": {"25 28 38", "300", "2200", "0.55"},
	"azul":   {"70 110 170", "400", "2800", "0.4"},
	"quente": {"190 140 95", "400", "2800", "0.4"},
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
	if s.CameraCleanup {
		parts = append(parts, "limpeza de câmera")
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
