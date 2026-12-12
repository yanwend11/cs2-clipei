package main

import (
	"strings"
	"testing"
)

// v0.25.0: gravação 1280x960 (4:3, a do Yan) com saída 1920x1080.
func TestOutputScaleFilter43Para1080p(t *testing.T) {
	base := Settings{Width: 1280, Height: 960, OutputResolution: "1920x1080"}
	cases := map[string]string{
		"barras":  "scale=1920:1080:force_original_aspect_ratio=decrease:flags=lanczos,pad=1920:1080:(ow-iw)/2:(oh-ih)/2:black,setsar=1",
		"esticar": "scale=1920:1080:flags=lanczos,setsar=1",
		"crop":    "scale=1920:1080:force_original_aspect_ratio=increase:flags=lanczos,crop=1920:1080,setsar=1",
		"":        "scale=1920:1080:force_original_aspect_ratio=decrease:flags=lanczos,pad=1920:1080:(ow-iw)/2:(oh-ih)/2:black,setsar=1",
	}
	for fit, want := range cases {
		s := base
		s.OutputFit = fit
		if got := outputScaleFilter(s); got != want {
			t.Errorf("fit %q: %q, esperado %q", fit, got, want)
		}
	}
}

func TestOutputScaleFilterSemEscala(t *testing.T) {
	// Saída igual à gravação: nenhum filtro, encode idêntico.
	for _, s := range []Settings{
		{Width: 1920, Height: 1080, OutputResolution: "mesma"},
		{Width: 1920, Height: 1080, OutputResolution: "1920x1080"},
		{Width: 1280, Height: 960, OutputResolution: "mesma"},
		{Width: 1280, Height: 960}, // legado sem normalize: não inventa upscale
	} {
		if got := outputScaleFilter(s); got != "" {
			t.Errorf("%+v: filtro %q, esperado vazio", s, got)
		}
	}
}

func TestOutputScaleFilterMesmoAspectoEMaior(t *testing.T) {
	// 720p -> 1080p e 960 -> 1440p/4K: escala simples lanczos.
	s := Settings{Width: 1280, Height: 720, OutputResolution: "1920x1080", OutputFit: "barras"}
	if got := outputScaleFilter(s); got != "scale=1920:1080:flags=lanczos,setsar=1" {
		t.Errorf("720p->1080p: %q", got)
	}
	s = Settings{Width: 1280, Height: 960, OutputResolution: "2560x1440", OutputFit: "esticar"}
	if got := outputScaleFilter(s); got != "scale=2560:1440:flags=lanczos,setsar=1" {
		t.Errorf("960->1440p esticar: %q", got)
	}
	if w, h := outputSize(Settings{Width: 1280, Height: 960, OutputResolution: "3840x2160"}); w != 3840 || h != 2160 {
		t.Errorf("outputSize 4K: %dx%d", w, h)
	}
}

// Migração: settings antigo (sem outputResolution) gravando abaixo
// de 1080 vira saída 1080p; gravando em 1080+ fica "mesma".
func TestNormalizeMigraResolucaoSaida(t *testing.T) {
	s := normalizeSettings(Settings{Width: 1280, Height: 960})
	if s.Width != 1280 || s.Height != 960 {
		t.Errorf("gravação mudou na migração: %dx%d", s.Width, s.Height)
	}
	if s.OutputResolution != "1920x1080" || s.OutputFit != "barras" {
		t.Errorf("migração 960: saída %q fit %q", s.OutputResolution, s.OutputFit)
	}
	s = normalizeSettings(Settings{Width: 1920, Height: 1080})
	if s.OutputResolution != "mesma" {
		t.Errorf("migração 1080: saída %q, esperado mesma", s.OutputResolution)
	}
	s = normalizeSettings(Settings{Width: 2560, Height: 1440})
	if s.OutputResolution != "mesma" {
		t.Errorf("migração 1440: saída %q, esperado mesma (sem downscale)", s.OutputResolution)
	}
	// Escolha explícita é respeitada, inclusive voltar para "mesma"
	// gravando em 960 e valor inválido vira "mesma".
	s = normalizeSettings(Settings{Width: 1280, Height: 960, OutputResolution: "mesma", OutputFit: "esticar"})
	if s.OutputResolution != "mesma" || s.OutputFit != "esticar" {
		t.Errorf("escolha explícita: %q/%q", s.OutputResolution, s.OutputFit)
	}
	s = normalizeSettings(Settings{Width: 1280, Height: 960, OutputResolution: "9999x9999", OutputFit: "x"})
	if s.OutputResolution != "mesma" || s.OutputFit != "barras" {
		t.Errorf("inválido: %q/%q", s.OutputResolution, s.OutputFit)
	}
}

// O preset da gravação carrega a escala; o preset comum (concat,
// sobre clips já no tamanho final) não.
func TestRecordingPresetComEscala(t *testing.T) {
	s := Settings{Width: 1280, Height: 960, OutputResolution: "1920x1080", OutputFit: "barras",
		Quality: "alta", Encoder: "nvenc", FPS: 60}
	rec := recordingEncoderPreset(s)
	if !strings.Contains(rec, "pad=1920:1080") || !strings.Contains(rec, "format=yuv420p") {
		t.Errorf("preset gravação sem escala: %s", rec)
	}
	if strings.Contains(encoderPreset(s), "scale=") {
		t.Errorf("preset comum não pode escalar de novo: %s", encoderPreset(s))
	}
	// Sem upscale, preset da gravação == preset comum.
	s.OutputResolution = "mesma"
	if recordingEncoderPreset(s) != encoderPreset(s) {
		t.Errorf("sem upscale os presets divergem: %q vs %q", recordingEncoderPreset(s), encoderPreset(s))
	}
}

// Compilação segue a saída: gravação 4:3 com saída 1080p compila
// em 1920x1080; saída 1440p compila em 2560x1440.
func TestCompilationSizeSegueSaida(t *testing.T) {
	if w, h := compilationSize(Settings{Width: 1280, Height: 960, OutputResolution: "1920x1080"}); w != 1920 || h != 1080 {
		t.Errorf("compilação 960->1080: %dx%d", w, h)
	}
	if w, h := compilationSize(Settings{Width: 1280, Height: 960, OutputResolution: "2560x1440"}); w != 2560 || h != 1440 {
		t.Errorf("compilação 960->1440: %dx%d", w, h)
	}
	if w, h := compilationSize(Settings{Width: 1280, Height: 960, OutputResolution: "mesma"}); w != 1920 || h != 1080 {
		t.Errorf("compilação saída 4:3: %dx%d, esperado fallback 1080p", w, h)
	}
}

// Preset YouTube: encode com tags BT.709, keyframe de 2 s e
// profile high; compilação escala com lanczos (não bicubic).
func TestEncoderArgsYouTube(t *testing.T) {
	for _, enc := range []string{"x264", "nvenc", "amf", "qsv"} {
		got := encoderCodecArgs(Settings{Quality: "alta", Encoder: enc, FPS: 60})
		for _, want := range []string{"-g 120", "-colorspace bt709", "-color_primaries bt709", "-color_trc bt709"} {
			if !strings.Contains(got, want) {
				t.Errorf("%s: falta %q em %q", enc, want, got)
			}
		}
	}
	if got := encoderCodecArgs(Settings{Quality: "alta", Encoder: "x264", FPS: 60}); !strings.Contains(got, "-profile:v high") || !strings.Contains(got, "-crf 16") {
		t.Errorf("x264 alta: %q", got)
	}
	// FPS zero (settings de teste) não gera GOP zero.
	if got := encoderCodecArgs(Settings{Quality: "alta"}); !strings.Contains(got, "-g 120") {
		t.Errorf("fps zero: %q", got)
	}
}
