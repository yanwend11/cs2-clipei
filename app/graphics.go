package main

// Qualidade gráfica da GRAVAÇÃO (v0.27.0, pedido do Yan): as
// configurações de vídeo para jogar são diferentes das ideais
// para o clip. O preset "alta" escreve um cs2_video.txt de
// qualidade alta SOMENTE dentro da pasta isolada da sessão
// (mmcfg, via USRLOCALCSGO + -afxDisableSteamStorage, que já
// eram usados) — a wiki oficial do HLAE (AfxHookSource2)
// documenta que essa pasta customizada recebe as configs geradas
// e que -afxDisableSteamStorage impede sobrescrever as configs
// normais do jogador. Nada aqui toca a pasta pessoal do CS2.
//
// Por que arquivo e não convars: as opções de Vídeo Avançado do
// CS2 (sombras, textura, MSAA, shader, partículas, AO, HDR, FSR)
// NÃO são convars de console — são chaves "setting.*" do
// cs2_video.txt, lidas na abertura do jogo. Não existe comando
// documentado para trocá-las em runtime; inventar um seria
// extrapolação. O subconjunto seguro é semear o arquivo isolado
// antes de lançar, com as chaves/valores do próprio formato do
// jogo (exemplos reais do arquivo e contagem de opções do menu:
// sombras Baixa/Média/Alta/Muito alta, textura Baixa/Média/Alta,
// partículas 4 níveis, AO Desligado/Médio/Alto, shader
// Baixo/Alto, filtragem até Anisotropic 16x, HDR Qualidade=-1,
// FSR desligado=0, sombras dinâmicas Todas=1).
//
// Limite honesto: se uma atualização do CS2 mudar o formato ou
// regenerar o arquivo, o preset pode não pegar — o job.log diz
// onde o arquivo foi escrito e a opção "como está" volta ao
// comportamento anterior. Resolução/modo de exibição continuam
// vindo dos campos do app (launch -w/-h), repetidos no arquivo
// para não brigarem entre si.

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// graphicsHighActive: preset ligado?
func graphicsHighActive(s Settings) bool {
	return s.GraphicsQuality == "alta"
}

// highGraphicsVideoCfg monta o cs2_video.txt de qualidade alta
// para a sessão isolada, na resolução/modo de gravação do app.
func highGraphicsVideoCfg(s Settings) string {
	fullscreen, coop, noBorder := "1", "0", "1"
	switch s.DisplayMode {
	case "windowed":
		fullscreen, coop, noBorder = "0", "0", "0"
	case "borderless":
		fullscreen, coop, noBorder = "0", "1", "1"
	}
	kv := [][2]string{
		{"setting.defaultres", fmt.Sprint(s.Width)},
		{"setting.defaultresheight", fmt.Sprint(s.Height)},
		{"setting.fullscreen", fullscreen},
		{"setting.coop_fullscreen", coop},
		{"setting.nowindowborder", noBorder},
		{"setting.mat_vsync", "0"},
		{"setting.cpu_level", "3"},
		{"setting.gpu_mem_level", "3"},
		{"setting.gpu_level", "3"},
		{"Autoconfig", "2"}, // valores customizados, sem autoconfig por cima
		// Vídeo avançado em alta (valores do formato do jogo):
		{"setting.videocfg_shadow_quality", "3"},   // Muito alta
		{"setting.videocfg_dynamic_shadows", "1"},  // Todas
		{"setting.videocfg_texture_detail", "2"},   // Alta
		{"setting.r_texturefilteringquality", "5"}, // Anisotropic 16x
		{"setting.shaderquality", "1"},             // Alto
		{"setting.videocfg_particle_detail", "3"},  // Muito alto
		{"setting.videocfg_ao_detail", "2"},        // Alto
		{"setting.videocfg_hdr_detail", "-1"},      // HDR Qualidade
		{"setting.videocfg_fsr_detail", "0"},       // FSR desligado (nativo)
		{"setting.msaa_samples", "8"},              // MSAA 8x
		{"setting.r_csgo_cmaa_enable", "0"},
	}
	var b strings.Builder
	b.WriteString("\"video.cfg\"\n{\n")
	for _, p := range kv {
		fmt.Fprintf(&b, "\t%q\t\t%q\n", p[0], p[1])
	}
	b.WriteString("}\n")
	return b.String()
}

// writeHighGraphicsCfg semeia o cs2_video.txt na pasta isolada da
// sessão (cfgRoot/cfg). Devolve o caminho escrito.
func writeHighGraphicsCfg(cfgRoot string, s Settings) (string, error) {
	dir := filepath.Join(cfgRoot, "cfg")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(dir, "cs2_video.txt")
	if err := os.WriteFile(path, []byte(highGraphicsVideoCfg(s)), 0o644); err != nil {
		return "", err
	}
	return path, nil
}
