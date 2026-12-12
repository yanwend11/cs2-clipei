package main

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Pins do ReShade experimental: fontes oficiais, hashes completos.
func TestReshadePinned(t *testing.T) {
	if !strings.HasPrefix(reshadeSetupURL, "https://reshade.me/downloads/ReShade_Setup_") ||
		!strings.HasSuffix(reshadeSetupURL, "_Addon.exe") {
		t.Fatalf("URL do instalador fora da fonte oficial/full add-on: %s", reshadeSetupURL)
	}
	if !strings.HasPrefix(reshadeAddonZipURL, "https://github.com/advancedfx/ReShade_advancedfx/releases/download/") {
		t.Fatalf("URL do addon fora do GitHub oficial: %s", reshadeAddonZipURL)
	}
	for name, h := range map[string]string{
		"setup": reshadeSetupSHA256, "dll": reshadeDLLSHA256,
		"addonZip": reshadeAddonZipSHA, "addon": reshadeAddonFileSHA,
	} {
		if len(h) != 64 {
			t.Fatalf("hash %s com %d chars", name, len(h))
		}
	}
	if reshadeDLL() == reshadeAddon() || filepath.Base(reshadeDLL()) != "dxgi.dll" {
		t.Fatalf("layout inesperado: %s / %s", reshadeDLL(), reshadeAddon())
	}
}

func makeZip(t *testing.T, entries map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range entries {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// Extração do zip embutido no instalador (com lixo e um PK falso
// antes) e do zip do addon.
func TestReshadeExtractEmbedded(t *testing.T) {
	inner := makeZip(t, map[string]string{
		"ReShade32.dll": "dll32",
		"ReShade64.dll": "dll64-conteudo",
	})
	exe := append([]byte("MZ lixo PK\x03\x04 falso "), inner...)
	got, err := extractEmbeddedZipEntry(exe, "ReShade64.dll")
	if err != nil || string(got) != "dll64-conteudo" {
		t.Fatalf("extractEmbedded = %q, %v", got, err)
	}
	if _, err := extractEmbeddedZipEntry(exe, "Nada.dll"); err == nil {
		t.Fatal("entrada ausente deveria falhar")
	}
	addonZip := makeZip(t, map[string]string{reshadeAddonZipEntry: "addon-bytes"})
	got, err = extractZipEntry(addonZip, reshadeAddonZipEntry)
	if err != nil || string(got) != "addon-bytes" {
		t.Fatalf("extractZipEntry = %q, %v", got, err)
	}
}

// ReShade.ini da sessão: preset do usuário, busca na pasta dele,
// addon na base path, overlay sem banner.
func TestReshadeIniContent(t *testing.T) {
	dir := t.TempDir()
	preset := filepath.Join(dir, "meu-preset.ini")
	if err := os.WriteFile(preset, []byte("[GENERAL]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "reshade-shaders", "Shaders"), 0o755); err != nil {
		t.Fatal(err)
	}
	ini := reshadeIniContent(preset)
	for _, want := range []string{
		"PresetPath=" + preset,
		"StartupPresetPath=" + preset,
		"EffectSearchPaths=" + dir,
		filepath.Join(dir, "reshade-shaders", "Shaders") + `\**`,
		"TextureSearchPaths=" + dir,
		"[ADDON]", "AddonPath=.",
		"TutorialProgress=99", "ShowPresetName=0",
	} {
		if !strings.Contains(ini, want) {
			t.Fatalf("ReShade.ini sem %q:\n%s", want, ini)
		}
	}
}

// Preparação degrada com erro claro (sem preset, preset ausente,
// extensão errada) — o render segue sem ReShade.
func TestReshadePrepareDegrades(t *testing.T) {
	logf := func(string) {}
	for _, s := range []Settings{
		{Reshade: true},
		{Reshade: true, ReshadePresetPath: filepath.Join(t.TempDir(), "sumiu.ini")},
		{Reshade: true, ReshadePresetPath: "preset.txt"},
	} {
		if dll, err := prepareReshadeSession(s, logf, nil); err == nil || dll != "" {
			t.Fatalf("prepare(%+v) = %q, %v; want erro e sem DLL", s, dll, err)
		}
	}
}

// Linha de lançamento: desligado idêntica à de sempre; ligado, a
// dxgi.dll entra antes do AfxHook e o plugin continua depois.
func TestReshadeHlaeArgsOrder(t *testing.T) {
	s := normalizeSettings(Settings{Width: 1280, Height: 960})
	off := hlaeArgs("", `C:\tools\hlae\x64\AfxHookSource2.dll`, "", `C:\Steam\cs2.exe`, `C:\jobs\mmcfg`, s)
	joinedOff := strings.Join(off, " ")
	if strings.Contains(joinedOff, "dxgi") || strings.Count(joinedOff, "-hookDllPath") != 1 {
		t.Fatalf("args desligado mudou: %q", off)
	}
	on := hlaeArgs(`C:\tools\reshade\dxgi.dll`, `C:\tools\hlae\x64\AfxHookSource2.dll`,
		`C:\tools\plugin\cs2clipei_pov.dll`, `C:\Steam\cs2.exe`, `C:\jobs\mmcfg`, s)
	joined := strings.Join(on, " ")
	iReshade := strings.Index(joined, `reshade\dxgi.dll`)
	iHook := strings.Index(joined, "AfxHookSource2.dll")
	iPlugin := strings.Index(joined, "cs2clipei_pov.dll")
	if !(iReshade >= 0 && iReshade < iHook && iHook < iPlugin) {
		t.Fatalf("ordem das DLLs errada: %q", on)
	}
	if strings.Count(joined, "-hookDllPath") != 3 {
		t.Fatalf("esperava 3 -hookDllPath: %q", on)
	}
	// cmdLine demo-only intacta.
	if !strings.Contains(joined, "-steam -insecure") {
		t.Fatalf("cmdLine mudou: %q", on)
	}
}

// Settings: padrão desligado, round-trip preserva, caminho
// gigante é limpo no normalize.
func TestReshadeSettingsRoundTrip(t *testing.T) {
	if d := normalizeSettings(Settings{}); d.Reshade || d.ReshadePresetPath != "" || d.SkyColor != "" {
		t.Fatalf("padrão deveria ser desligado: %+v", d)
	}
	s := normalizeSettings(Settings{Reshade: true, ReshadePresetPath: `C:\presets\cinema.ini`, SkyColor: "noite"})
	if !s.Reshade || s.ReshadePresetPath != `C:\presets\cinema.ini` || s.SkyColor != "noite" {
		t.Fatalf("round-trip perdeu campos: %+v", s)
	}
	if got := normalizeSettings(Settings{ReshadePresetPath: strings.Repeat("a", 2000)}).ReshadePresetPath; got != "" {
		t.Fatalf("caminho gigante não limpo: %d chars", len(got))
	}
}
