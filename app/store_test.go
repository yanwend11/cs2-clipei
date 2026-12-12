package main

import (
	"encoding/json"
	"strings"
	"testing"
)

// Settings de versões anteriores trazem campos de features removidas
// (ReShade experimental e Plugin POV próprio, removidos na v0.35.0).
// Eles têm de carregar sem erro, ser ignorados na normalização e não
// voltar ao arquivo na próxima gravação — sem perder o resto.
func TestSettingsAntigosComCamposRemovidos(t *testing.T) {
	old := []byte(`{
		"outputDir": "D:\\clips",
		"hudPreset": "clean",
		"mirvPov": true,
		"povPlugin": true,
		"reshade": true,
		"reshadePresetPath": "C:\\presets\\meu.ini",
		"width": 1280,
		"height": 960
	}`)
	s := defaultSettings()
	if err := json.Unmarshal(old, &s); err != nil {
		t.Fatalf("settings antigos não carregaram: %v", err)
	}
	s = normalizeSettings(s)
	if s.OutputDir != `D:\clips` || s.HudPreset != "clean" || !s.MirvPov {
		t.Errorf("settings preservados errados: %+v", s)
	}
	if s.Width != 1280 || s.Height != 960 || s.OutputResolution != "1920x1080" {
		t.Errorf("migração de resolução quebrou: %+v", s)
	}
	b, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	for _, gone := range []string{"povPlugin", "reshade", "reshadePresetPath"} {
		if strings.Contains(string(b), gone) {
			t.Errorf("campo removido %q voltou na gravação: %s", gone, b)
		}
	}
}
