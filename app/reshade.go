package main

import (
	"archive/zip"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ReShade experimental (v0.31.0): pós-processamento com o preset
// .ini do próprio usuário, só na sessão de gravação de demo.
//
// Desenho (mesmo padrão do mirv_pov): nada embutido nem
// redistribuído. O setup baixa, com versão e SHA-256 pinados e
// conferidos, de fontes oficiais, para uma pasta separada
// (tools/reshade):
//
//  1. ReShade 6.8.0 build "full add-on support"
//     (ReShade_Setup_6.8.0_Addon.exe do reshade.me — a build
//     padrão tem add-on limitado e não carrega o addon do HLAE;
//     a build full é a que o próprio site marca como não
//     assinada, por isso o hash pinado importa). Do instalador
//     conferido extraímos só a ReShade64.dll (zip embutido no
//     .exe, o mesmo conteúdo que abrir o instalador num
//     arquivador mostra) e gravamos como tools/reshade/dxgi.dll,
//     com o hash da DLL também pinado e conferido de novo antes
//     de cada sessão.
//  2. ReShade_advancedfx.addon 1.4.1 (github.com/advancedfx/
//     ReShade_advancedfx, o addon oficial que conecta o
//     mirv_streams do HLAE ao ReShade — sem ele o efeito aparece
//     na tela mas não necessariamente entra na gravação; com ele
//     o HLAE renderiza os efeitos na captura, "mirv_reshade"
//     ligado por padrão quando presente).
//
// Injeção: a dxgi.dll entra como -hookDllPath adicional do HLAE
// customLoader, só na sessão demo-only (-insecure) que o app já
// abre — nenhum arquivo vai para a pasta do CS2. Nomeada
// dxgi.dll numa pasta própria, o ReShade inicializa com base
// path nessa pasta (dll_main.cpp do crosire/reshade: módulo
// dxgi/d3d* não usa a pasta do executável como base nem exige
// ReShade.ini ao lado do jogo) e registra os hooks de
// DirectX/DXGI do sistema; o ReShade.ini que geramos fica ao
// lado da DLL, apontando para o preset do usuário. Os addons
// (*.addon) são procurados na base path, onde o
// ReShade_advancedfx.addon fica.
//
// Falha degrada: preset ausente, download/hash falhando ou
// config não gravável = aviso no log e render SEM ReShade,
// nunca erro do render. Se o CS2 fechar/crashar com o ReShade
// ligado, o erro do job manda desligar a opção e tentar de novo
// pelo caminho padrão. Desligado = linha de lançamento e cfg
// idênticos aos de antes.
const (
	reshadeVersion       = "6.8.0 (full add-on support)"
	reshadeSetupURL      = "https://reshade.me/downloads/ReShade_Setup_6.8.0_Addon.exe"
	reshadeSetupSHA256   = "afe4c8f13048306307983b8b3d41d5bf00a86820440b0e57dea10950e1176445"
	reshadeDLLSHA256     = "0cee63f9c9f13f3ac909c5b4903f4dbb4b719a7ab3b4f13b0deaf83c814b94f7"
	reshadeAddonVersion  = "1.4.1"
	reshadeAddonZipURL   = "https://github.com/advancedfx/ReShade_advancedfx/releases/download/v1.4.1/ReShade_advancedfx_1_4_1.zip"
	reshadeAddonZipSHA   = "54cad3ae31d67164bf0d9c7c608c6291d10ffff949fe98dafb2afe1830ac29ad"
	reshadeAddonFileSHA  = "3b2e7c9f751551de75afb94a69bb5ee972380afc797fb196e9cd281113b70e74"
	reshadeAddonZipEntry = "x64/ReShade_advancedfx.addon"
)

// Hashes conferidos com download real das fontes oficiais em
// 2026-12-12 (instalador 4.318.424 bytes; ReShade64.dll dentro
// dele 5.592.064 bytes; zip do addon com x64/ReShade_advancedfx.
// addon de 35.840 bytes).
var pinnedReshadeSetup = pinnedTool{
	Name:    "ReShade " + reshadeVersion,
	Version: reshadeVersion,
	URLs:    []string{reshadeSetupURL},
	SHA256:  reshadeSetupSHA256,
}

var pinnedReshadeAddon = pinnedTool{
	Name:    "ReShade_advancedfx addon " + reshadeAddonVersion,
	Version: reshadeAddonVersion,
	URLs:    []string{reshadeAddonZipURL},
	SHA256:  reshadeAddonZipSHA,
}

func reshadeDir() string   { return filepath.Join(toolsDir(), "reshade") }
func reshadeDLL() string   { return filepath.Join(reshadeDir(), "dxgi.dll") }
func reshadeAddon() string { return filepath.Join(reshadeDir(), "ReShade_advancedfx.addon") }
func reshadeIni() string   { return filepath.Join(reshadeDir(), "ReShade.ini") }
func reshadeLog() string   { return filepath.Join(reshadeDir(), "ReShade.log") }

// reshadeInstalled: DLL e addon presentes com exatamente os
// hashes pinados (uma DLL trocada/corrompida nunca é injetada
// em silêncio).
func reshadeInstalled() bool {
	dllHash, err := fileSHA256(reshadeDLL())
	if err != nil || !strings.EqualFold(dllHash, reshadeDLLSHA256) {
		return false
	}
	addonHash, err := fileSHA256(reshadeAddon())
	return err == nil && strings.EqualFold(addonHash, reshadeAddonFileSHA)
}

func reshadeStatus() ToolStatus {
	st := ToolStatus{
		Name:    "ReShade (experimental)",
		Version: reshadeVersion + " + addon advancedfx " + reshadeAddonVersion,
		Path:    reshadeDLL(),
	}
	st.Installed = reshadeInstalled()
	if !st.Installed {
		st.Detail = "Opcional: baixa o ReShade oficial do reshade.me e o addon ReShade_advancedfx do GitHub do advancedfx, com hashes conferidos, numa pasta separada. Ligue a opção em Efeitos visuais e rode o setup."
	}
	return st
}

// installReshade baixa e monta tools/reshade (dxgi.dll +
// ReShade_advancedfx.addon), hashes conferidos em cada etapa.
func installReshade(logf func(string), progress func(DownloadProgress)) error {
	if reshadeInstalled() {
		logf("ReShade " + reshadeVersion + " + addon advancedfx " + reshadeAddonVersion + " já instalado em " + reshadeDir() + " (hashes conferidos).")
		return nil
	}
	if err := os.MkdirAll(reshadeDir(), 0o755); err != nil {
		return err
	}
	logf("Baixando o ReShade " + reshadeVersion + " do reshade.me (build full add-on support, necessária para o addon do HLAE) …")
	setupBytes, err := downloadPinnedBytes(pinnedReshadeSetup, logf, progress)
	if err != nil {
		return fmt.Errorf("instalador do ReShade: %w", err)
	}
	dllBytes, err := extractEmbeddedZipEntry(setupBytes, "ReShade64.dll")
	if err != nil {
		return fmt.Errorf("extrair a ReShade64.dll do instalador oficial: %w", err)
	}
	if got := sha256Hex(dllBytes); !strings.EqualFold(got, reshadeDLLSHA256) {
		return fmt.Errorf("SHA-256 da ReShade64.dll não confere (esperado %s, obtido %s); não vou usar essa DLL", reshadeDLLSHA256, got)
	}
	if err := writeFileAtomic(reshadeDLL(), dllBytes); err != nil {
		return err
	}
	logf("ReShade instalado como " + reshadeDLL() + " (DLL SHA-256 conferido). Nenhum arquivo vai para a pasta do CS2.")
	logf("Baixando o addon ReShade_advancedfx " + reshadeAddonVersion + " do GitHub do advancedfx (conecta o ReShade à gravação do HLAE) …")
	addonZip, err := downloadPinnedBytes(pinnedReshadeAddon, logf, progress)
	if err != nil {
		return fmt.Errorf("addon ReShade_advancedfx: %w", err)
	}
	addonBytes, err := extractZipEntry(addonZip, reshadeAddonZipEntry)
	if err != nil {
		return fmt.Errorf("extrair o addon do zip oficial: %w", err)
	}
	if got := sha256Hex(addonBytes); !strings.EqualFold(got, reshadeAddonFileSHA) {
		return fmt.Errorf("SHA-256 do ReShade_advancedfx.addon não confere (esperado %s, obtido %s); não vou usar esse addon", reshadeAddonFileSHA, got)
	}
	if err := writeFileAtomic(reshadeAddon(), addonBytes); err != nil {
		return err
	}
	logf("Addon ReShade_advancedfx instalado em " + reshadeAddon() + " (SHA-256 conferido).")
	return nil
}

func writeFileAtomic(path string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// extractZipEntry lê uma entrada de um zip em memória, com teto
// de tamanho (mesma proteção da extração de ferramentas).
func extractZipEntry(zipBytes []byte, entry string) ([]byte, error) {
	zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		return nil, err
	}
	for _, f := range zr.File {
		if f.Name != entry {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		defer rc.Close()
		var buf bytes.Buffer
		if _, err := copyLimited(&buf, rc, maxExtractEntryBytes, "entrada do zip "+entry); err != nil {
			return nil, err
		}
		return buf.Bytes(), nil
	}
	return nil, fmt.Errorf("zip não contém %s", entry)
}

// extractEmbeddedZipEntry extrai uma entrada do zip embutido num
// executável (o instalador do ReShade é um .exe .NET com um zip
// contendo ReShade32.dll/ReShade64.dll). Procura assinaturas
// PK\x03\x04 e tenta abrir o zip a partir de cada uma; só aceita
// a entrada pedida, e quem chama confere o hash do resultado —
// um offset errado nunca vira DLL instalada.
func extractEmbeddedZipEntry(exeBytes []byte, entry string) ([]byte, error) {
	sig := []byte{'P', 'K', 0x03, 0x04}
	for off := 0; ; {
		i := bytes.Index(exeBytes[off:], sig)
		if i < 0 {
			break
		}
		off += i
		if b, err := extractZipEntry(exeBytes[off:], entry); err == nil && len(b) > 0 {
			return b, nil
		}
		off += len(sig)
	}
	return nil, fmt.Errorf("zip embutido com %s não encontrado no instalador", entry)
}

// reshadeEffectPaths monta os caminhos de busca de shaders/
// texturas a partir da pasta do preset do usuário: a própria
// pasta e os layouts comuns de distribuição de preset
// (reshade-shaders/Shaders, Shaders), recursivos (**), só os que
// existem. Sem shader encontrável o preset não tem efeito — o
// log da sessão avisa onde procurou.
func reshadeSearchPaths(presetPath, kind string) []string {
	dir := filepath.Dir(presetPath)
	candidates := []string{
		dir,
		filepath.Join(dir, "reshade-shaders", kind),
		filepath.Join(dir, kind),
	}
	var out []string
	seen := map[string]bool{}
	for _, c := range candidates {
		if st, err := os.Stat(c); err != nil || !st.IsDir() || seen[c] {
			continue
		}
		seen[c] = true
		if c == dir {
			out = append(out, c)
		} else {
			out = append(out, c+`\**`)
		}
	}
	if len(out) == 0 {
		out = append(out, dir)
	}
	return out
}

// reshadeIniContent é o ReShade.ini gerado ao lado da DLL para a
// sessão: preset do usuário como preset inicial/atual, busca de
// efeitos/texturas a partir da pasta dele, addon na base path e
// overlay sem banner de tutorial nem mensagens (nada disso pode
// aparecer na gravação). Chaves conferidas no fonte do
// crosire/reshade (runtime.cpp/runtime_gui.cpp/dll_main.cpp).
func reshadeIniContent(presetPath string) string {
	var b strings.Builder
	b.WriteString("; Gerado pelo cs2-clipei para a sessao de gravacao de demo.\n")
	b.WriteString("[GENERAL]\n")
	fmt.Fprintf(&b, "PresetPath=%s\n", presetPath)
	fmt.Fprintf(&b, "StartupPresetPath=%s\n", presetPath)
	fmt.Fprintf(&b, "EffectSearchPaths=%s\n", strings.Join(reshadeSearchPaths(presetPath, "Shaders"), ","))
	fmt.Fprintf(&b, "TextureSearchPaths=%s\n", strings.Join(reshadeSearchPaths(presetPath, "Textures"), ","))
	b.WriteString("[ADDON]\nAddonPath=.\n")
	b.WriteString("[OVERLAY]\nTutorialProgress=99\nShowPresetName=0\nShowFrameTime=0\nShowScreenshotMessage=0\n")
	return b.String()
}

// prepareReshadeSession valida tudo antes do lançamento e grava
// o ReShade.ini da sessão. Erro aqui NÃO derruba o render: quem
// chama loga o aviso e segue sem ReShade.
func prepareReshadeSession(s Settings, logf func(string), progress func(DownloadProgress)) (string, error) {
	preset := strings.TrimSpace(s.ReshadePresetPath)
	if preset == "" {
		return "", fmt.Errorf("nenhum preset .ini escolhido (Configurações → Efeitos visuais → ReShade)")
	}
	if !strings.EqualFold(filepath.Ext(preset), ".ini") {
		return "", fmt.Errorf("o preset escolhido não é um arquivo .ini: %s", preset)
	}
	if !fileExists(preset) {
		return "", fmt.Errorf("preset não encontrado: %s", preset)
	}
	if !reshadeInstalled() {
		logf("ReShade experimental ligado e ainda não instalado; instalando na pasta separada " + reshadeDir() + " …")
		if err := installReshade(logf, progress); err != nil {
			return "", err
		}
	}
	if err := writeFileAtomic(reshadeIni(), []byte(reshadeIniContent(preset))); err != nil {
		return "", fmt.Errorf("gravar o ReShade.ini da sessão: %w", err)
	}
	// Log antigo fora: o que sobrar é evidência desta sessão.
	_ = os.Remove(reshadeLog())
	return reshadeDLL(), nil
}

// reshadeLogTail lê o fim do ReShade.log da sessão (evidência de
// que o ReShade inicializou, carregou o preset e o addon).
func reshadeLogTail(maxLines int) string {
	b, err := os.ReadFile(reshadeLog())
	if err != nil || len(b) == 0 {
		return ""
	}
	if len(b) > 64<<10 {
		b = b[len(b)-(64<<10):]
	}
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	if len(lines) > maxLines {
		lines = lines[len(lines)-maxLines:]
	}
	for i := range lines {
		lines[i] = strings.TrimSpace(lines[i])
	}
	return strings.Join(lines, "\n")
}
