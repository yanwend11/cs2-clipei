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

// Settings da v0.40.0 (slots sem stickers/charm) carregam na
// v0.41.0 com decoração vazia e o resto intacto.
func TestSettingsV040SemStickers(t *testing.T) {
	old := []byte(`{
		"skinSwap": true,
		"skinSlots": [
			{"slot":"arma","name":"AK-47 | Slate","weaponName":"AK-47",
			 "defIndex":7,"paint":1035,"seed":42,"wear":0.01}
		]
	}`)
	s := defaultSettings()
	if err := json.Unmarshal(old, &s); err != nil {
		t.Fatalf("settings v0.40 não carregaram: %v", err)
	}
	s = normalizeSettings(s)
	if len(s.SkinSlots) != 1 || s.SkinSlots[0].Paint != 1035 {
		t.Fatalf("slot antigo quebrou: %+v", s.SkinSlots)
	}
	if hasDecoration(s.SkinSlots[0]) {
		t.Fatal("decoração devia vir vazia em settings antigos")
	}
	if len(activeSkinSlots(s)) != 1 {
		t.Fatal("slot antigo devia continuar ativo")
	}
}
