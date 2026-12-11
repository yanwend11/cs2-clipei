package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// mirv_pov experimental (v0.3.0): HUD/radar/voz de POV de verdade em
// demo GOTV, via fork aberto do HLAE de WangChuDi/advancedfx.
//
// Licença e desenho (análise aprovada pelo Yan em 2026-12-11): a
// feature mirv_pov e suas modificações de integração são
// AGPL-3.0-only (podem derivar de MulNX_CS2, de Co1Swet), e a DLL
// combinada é distribuída sob essa licença. Por isso o cs2-clipei
// NUNCA embute nem redistribui esse binário: o setup baixa a DLL
// direto da release do fork no GitHub, com SHA-256 pinado e
// conferido antes de extrair, igual já faz com HLAE/FFmpeg oficiais.
// Quem distribui é o fork, que publica a fonte correspondente
// (AfxHookSource2-1426798be891-source.zip) na mesma release; os
// avisos de licença/crédito ficam na UI, no LEIA-ME e no CHANGELOG,
// e os arquivos de licença do zip são mantidos junto da DLL.
//
// A DLL é um substituto do AfxHookSource2.dll sobre uma instalação
// oficial completa do HLAE (não é um HLAE inteiro). Ela vai numa
// pasta separada (tools/hlae-pov) com cópia do HLAE oficial pinado
// (2.193.2, a release oficial vigente e compatível — o zip oficial
// traz resources/AfxHookSource2/snippets/mirv_script_voice.js, que o
// mirv_pov carrega), sem tocar na instalação padrão tools/hlae que
// já funciona. Opção desligada = caminho padrão idêntico ao de hoje.
const (
	mirvPovVersion = "prerelease-116 (1426798be891)"
	mirvPovZipURL  = "https://github.com/WangChuDi/advancedfx/releases/download/prerelease-116-1426798be89194de77a4affe99b6fa26b2954cce/AfxHookSource2-1426798be891-windows-x64.zip"
	// SHA-256 do zip: digest publicado pelo GitHub para o asset,
	// revalidado com download real em 2026-12-11.
	mirvPovZipSHA256 = "2226906176499a61d5230efeaf7efd5124201028178b6cc55ea6a803629584cb"
	// SHA-256 da AfxHookSource2.dll dentro do zip (5.934.080 bytes),
	// conferido no mesmo download; verificado de novo após extrair e
	// antes de cada sessão, para uma DLL trocada/corrompida nunca
	// ser injetada em silêncio.
	mirvPovDLLSHA256  = "2bc057db8028122bd7b2c1c839031c5b28e3bb661bdbc6b3240ee96c38b88ace"
	mirvPovReleaseURL = "https://github.com/WangChuDi/advancedfx/releases/tag/prerelease-116-1426798be89194de77a4affe99b6fa26b2954cce"
	mirvPovSourceURL  = "https://github.com/WangChuDi/advancedfx/releases/download/prerelease-116-1426798be89194de77a4affe99b6fa26b2954cce/AfxHookSource2-1426798be891-source.zip"
)

var pinnedMirvPov = pinnedTool{
	Name:    "mirv_pov (fork WangChuDi/advancedfx)",
	Version: mirvPovVersion,
	URLs:    []string{mirvPovZipURL},
	SHA256:  mirvPovZipSHA256,
	ExeRel:  "AfxHookSource2.dll",
}

func hlaePovDir() string  { return filepath.Join(toolsDir(), "hlae-pov") }
func hlaePovExe() string  { return filepath.Join(hlaePovDir(), pinnedHLAE.ExeRel) }
func hlaePovHook() string { return filepath.Join(hlaePovDir(), "x64", "AfxHookSource2.dll") }
func hlaePovVoiceSnippet() string {
	return filepath.Join(hlaePovDir(), "resources", "AfxHookSource2", "snippets", "mirv_script_voice.js")
}
func hlaePovFFmpegExe() string {
	return filepath.Join(hlaePovDir(), "ffmpeg", "bin", "ffmpeg.exe")
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// mirvPovInstalled reports whether the separate hlae-pov folder is
// complete: official HLAE base (exe + voice snippet the fork loads)
// and the fork DLL with exactly the pinned hash.
func mirvPovInstalled() bool {
	if !fileExists(hlaePovExe()) || !fileExists(hlaePovVoiceSnippet()) {
		return false
	}
	hash, err := fileSHA256(hlaePovHook())
	return err == nil && strings.EqualFold(hash, mirvPovDLLSHA256)
}

func mirvPovStatus() ToolStatus {
	st := ToolStatus{
		Name:    "HUD POV mirv_pov (experimental)",
		Version: mirvPovVersion,
		Path:    hlaePovHook(),
	}
	st.Installed = mirvPovInstalled()
	if !st.Installed {
		st.Detail = "Opcional: baixa a DLL do fork WangChuDi/advancedfx (AGPL-3.0-only) direto do GitHub, com hash conferido, numa pasta separada. Ligue a opção abaixo e rode o setup."
	}
	return st
}

// installMirvPov monta tools/hlae-pov: base oficial do HLAE pinado
// (se faltar) + DLL do fork por cima em x64/ (licenças do zip
// mantidas junto), hash do zip conferido antes de extrair e hash da
// DLL conferido depois. Não toca em tools/hlae.
func installMirvPov(logf func(string), progress func(DownloadProgress)) error {
	if mirvPovInstalled() {
		logf("mirv_pov " + mirvPovVersion + " já instalado em " + hlaePovDir() + " (hash da DLL conferido).")
		return ensureFFmpegIn(hlaePovDir())
	}
	if !fileExists(hlaePovExe()) || !fileExists(hlaePovVoiceSnippet()) {
		logf(fmt.Sprintf("Baixando HLAE oficial %s para a pasta separada do mirv_pov (%s) …", pinnedHLAE.Version, hlaePovDir()))
		if err := downloadAndExtract(pinnedHLAE, hlaePovDir(), logf, progress); err != nil {
			return fmt.Errorf("base oficial do HLAE para o mirv_pov: %w", err)
		}
	}
	logf("Baixando a DLL do mirv_pov " + mirvPovVersion + " do GitHub do fork WangChuDi/advancedfx (AGPL-3.0-only; fonte correspondente: " + mirvPovSourceURL + ") …")
	if err := downloadAndExtractOverlay(pinnedMirvPov, filepath.Join(hlaePovDir(), "x64"), logf, progress); err != nil {
		return fmt.Errorf("DLL do mirv_pov: %w", err)
	}
	hash, err := fileSHA256(hlaePovHook())
	if err != nil {
		return fmt.Errorf("DLL do mirv_pov não encontrada após extrair: %w", err)
	}
	if !strings.EqualFold(hash, mirvPovDLLSHA256) {
		return fmt.Errorf("SHA-256 da DLL do mirv_pov não confere (esperado %s, obtido %s); não vou usar essa DLL", mirvPovDLLSHA256, hash)
	}
	logf("mirv_pov instalado em " + hlaePovDir() + " (DLL SHA-256 conferido: " + hash + ").")
	return ensureFFmpegIn(hlaePovDir())
}

// mirvPovEnableCommand é a linha agendada no cfg para ligar o POV:
// voz configurada antes de habilitar (padrão do fork é team; off
// restaura o roteamento original), buy menu/scoreboard explicitamente
// desligados (padrão do fork, mantido), e mirv_pov 1 por último.
func mirvPovEnableCommand(s Settings) string {
	voice := "team"
	if s.MirvPovVoiceOff {
		voice = "off"
	}
	return fmt.Sprintf("echo CS2CLIPEI_MIRV_POV_ON; mirv_pov_voice %s; mirv_pov_buymenu 0; mirv_pov_scoreboard 0; mirv_pov 1", voice)
}
