package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHighGraphicsVideoCfg(t *testing.T) {
	s := defaultSettings()
	s.Width, s.Height, s.DisplayMode = 1280, 960, "fullscreen"
	cfg := highGraphicsVideoCfg(s)
	for _, want := range []string{
		`"setting.defaultres"`, `"1280"`, `"960"`,
		`"setting.videocfg_shadow_quality"`, `"setting.videocfg_texture_detail"`,
		`"setting.msaa_samples"`, `"8"`,
		`"setting.r_texturefilteringquality"`, `"5"`,
		`"setting.videocfg_fsr_detail"`, `"setting.videocfg_hdr_detail"`,
	} {
		if !strings.Contains(cfg, want) {
			t.Errorf("cs2_video.txt sem %s:\n%s", want, cfg)
		}
	}
	// Modo janela reflete no arquivo (não briga com o launch).
	s.DisplayMode = "windowed"
	if !strings.Contains(highGraphicsVideoCfg(s), "\"setting.fullscreen\"\t\t\"0\"") {
		t.Errorf("windowed deveria gravar fullscreen 0")
	}
}

func TestWriteHighGraphicsCfgIsolated(t *testing.T) {
	dir := t.TempDir()
	s := defaultSettings()
	path, err := writeHighGraphicsCfg(dir, s)
	if err != nil {
		t.Fatal(err)
	}
	if path != filepath.Join(dir, "cfg", "cs2_video.txt") {
		t.Errorf("caminho inesperado: %s", path)
	}
	if b, err := os.ReadFile(path); err != nil || len(b) == 0 {
		t.Errorf("arquivo não escrito: %v", err)
	}
}

func TestGraphicsQualityNormalize(t *testing.T) {
	// Settings antigos (campo ausente) migram para alta; escolha
	// explícita é respeitada; inválido volta para alta.
	if got := normalizeSettings(Settings{}).GraphicsQuality; got != "alta" {
		t.Errorf("padrão: %q", got)
	}
	if got := normalizeSettings(Settings{GraphicsQuality: "como-esta"}).GraphicsQuality; got != "como-esta" {
		t.Errorf("como-esta: %q", got)
	}
	if got := normalizeSettings(Settings{GraphicsQuality: "ultra"}).GraphicsQuality; got != "alta" {
		t.Errorf("inválido: %q", got)
	}
	// Compilação: preset antigo vazio migra, legado limpo.
	s := normalizeSettings(Settings{EditVertical: "blur", EditIntro: true, CompIntro: true, CompTextPosition: "inicio"})
	if s.CompPreset != "fragmovie" || s.CompIntro || s.CompTextPosition != "nenhum" || editEnabled(s) {
		t.Errorf("migração legada: %+v", s)
	}
	if got := normalizeSettings(Settings{CompPreset: "desligado"}).CompPreset; got != "desligado" {
		t.Errorf("desligado explícito: %q", got)
	}
}
