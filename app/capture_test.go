package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A versão no código acompanha o productVersion do wails.json,
// para o manifesto das capturas nunca mentir a versão.
func TestAppVersionMatchesWailsJSON(t *testing.T) {
	b, err := os.ReadFile("wails.json")
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		Info struct {
			ProductVersion string `json:"productVersion"`
		} `json:"info"`
	}
	if err := json.Unmarshal(b, &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.Info.ProductVersion != appVersion {
		t.Fatalf("appVersion %q != productVersion %q", appVersion, cfg.Info.ProductVersion)
	}
}

// Só as telas da lista fechada podem ser capturadas — nenhum nome
// arbitrário (e nenhum caminho) chega ao disco.
func TestCapturePromoScreenWhitelist(t *testing.T) {
	a := &App{captureDir: t.TempDir()}
	for _, bad := range []string{"", "../evil", "config", "setup", "biblioteca.png"} {
		if _, err := a.CapturePromoScreen(bad); err == nil {
			t.Fatalf("tela %q deveria ser recusada", bad)
		}
	}
	// Sem sessão iniciada, nem tela válida captura.
	b := &App{}
	if _, err := b.CapturePromoScreen("biblioteca"); err == nil {
		t.Fatal("sem sessão deveria falhar")
	}
}

func TestFinishPromoCaptureManifest(t *testing.T) {
	dir := t.TempDir()
	a := &App{captureDir: dir}
	shots := []CaptureShot{{Screen: "biblioteca", File: "01-biblioteca.png", Width: 1920, Height: 1080}}
	skipped := []CaptureSkip{{Screen: "downloads", Reason: "partidas não listadas"}}
	res, err := a.FinishPromoCapture(shots, skipped)
	if err != nil {
		t.Fatal(err)
	}
	if res.Folder != dir || res.Manifest.AppVersion != appVersion ||
		len(res.Manifest.Shots) != 1 || len(res.Manifest.Skipped) != 1 {
		t.Fatalf("resultado inesperado: %+v", res)
	}
	data, err := os.ReadFile(filepath.Join(dir, "manifesto.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m CaptureManifest
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	if m.Shots[0].Width != 1920 || m.Skipped[0].Screen != "downloads" {
		t.Fatalf("manifesto gravado errado: %+v", m)
	}
	readme, err := os.ReadFile(filepath.Join(dir, "LEIA-ME-capturas.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"01-biblioteca.png", "downloads", "Nada foi enviado"} {
		if !strings.Contains(string(readme), want) {
			t.Fatalf("LEIA-ME sem %q:\n%s", want, readme)
		}
	}
}
