package main

// Modo captura para o vídeo de apresentação (v0.21.0): gera PNGs
// das telas do app com os dados reais já carregados no PC do
// usuário, numa pasta local pronta para ele enviar. Nada sai do PC
// sozinho — o app só escreve a pasta e mostra o caminho.
//
// A captura fotografa a janela real do app (PrintWindow no
// Windows), então o que sai é exatamente o que está na tela, sem
// biblioteca de renderização de DOM. Campos de credencial são
// escondidos pela interface durante a captura (classe
// "capture-mode" no frontend) e as telas capturadas são uma lista
// fechada de nomes — nenhum caminho arbitrário é aceito.

import (
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// appVersion acompanha o productVersion do wails.json (teste
// garante que os dois não divergem).
const appVersion = "0.22.0"

// captureScreens é a lista fechada de telas que o modo captura
// pode fotografar: nome lógico -> arquivo PNG na pasta.
var captureScreens = map[string]string{
	"biblioteca": "01-biblioteca.png",
	"momentos":   "02-momentos-de-kill.png",
	"downloads":  "03-downloads-faceit.png",
	"skins":      "04-skins.png",
	"efeitos":    "05-efeitos-visuais.png",
	"compilacao": "06-compilacao.png",
}

type CaptureShot struct {
	Screen string `json:"screen"`
	File   string `json:"file"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

type CaptureSkip struct {
	Screen string `json:"screen"`
	Reason string `json:"reason"`
}

type CaptureManifest struct {
	AppVersion string        `json:"appVersion"`
	CreatedAt  string        `json:"createdAt"`
	Folder     string        `json:"folder"`
	Shots      []CaptureShot `json:"shots"`
	Skipped    []CaptureSkip `json:"skipped"`
}

type CaptureResult struct {
	Folder   string          `json:"folder"`
	Manifest CaptureManifest `json:"manifest"`
}

// StartPromoCapture cria a pasta de capturas dentro da pasta de
// saída e devolve o caminho. Uma pasta nova por execução, com
// data/hora no nome, para não misturar capturas de versões
// diferentes.
func (a *App) StartPromoCapture() (string, error) {
	base := a.store.settings.OutputDir
	if strings.TrimSpace(base) == "" {
		base = defaultOutputDir()
	}
	dir := filepath.Join(base, "capturas-video-"+time.Now().Format("20060102-150405"))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("criar pasta de capturas: %w", err)
	}
	a.mu.Lock()
	a.captureDir = dir
	a.mu.Unlock()
	return dir, nil
}

// CapturePromoScreen fotografa a janela do app e salva o PNG da
// tela indicada na pasta da sessão de captura.
func (a *App) CapturePromoScreen(screen string) (CaptureShot, error) {
	file, ok := captureScreens[screen]
	if !ok {
		return CaptureShot{}, fmt.Errorf("tela de captura desconhecida: %q", screen)
	}
	a.mu.Lock()
	dir := a.captureDir
	a.mu.Unlock()
	if dir == "" {
		return CaptureShot{}, fmt.Errorf("sessão de captura não iniciada")
	}
	img, err := captureAppWindow()
	if err != nil {
		return CaptureShot{}, err
	}
	path := filepath.Join(dir, file)
	if err := writePNG(path, img); err != nil {
		return CaptureShot{}, err
	}
	b := img.Bounds()
	return CaptureShot{Screen: screen, File: file, Width: b.Dx(), Height: b.Dy()}, nil
}

// FinishPromoCapture grava o manifesto (JSON + um LEIA-ME curto)
// na pasta da sessão e devolve o resumo para a interface mostrar.
func (a *App) FinishPromoCapture(shots []CaptureShot, skipped []CaptureSkip) (CaptureResult, error) {
	a.mu.Lock()
	dir := a.captureDir
	a.mu.Unlock()
	if dir == "" {
		return CaptureResult{}, fmt.Errorf("sessão de captura não iniciada")
	}
	if shots == nil {
		shots = []CaptureShot{}
	}
	if skipped == nil {
		skipped = []CaptureSkip{}
	}
	manifest := CaptureManifest{
		AppVersion: appVersion,
		CreatedAt:  time.Now().Format(time.RFC3339),
		Folder:     dir,
		Shots:      shots,
		Skipped:    skipped,
	}
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return CaptureResult{}, err
	}
	if err := os.WriteFile(filepath.Join(dir, "manifesto.json"), data, 0o644); err != nil {
		return CaptureResult{}, fmt.Errorf("gravar manifesto: %w", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "LEIA-ME-capturas.md"),
		[]byte(captureReadme(manifest)), 0o644); err != nil {
		return CaptureResult{}, fmt.Errorf("gravar LEIA-ME das capturas: %w", err)
	}
	return CaptureResult{Folder: dir, Manifest: manifest}, nil
}

func captureReadme(m CaptureManifest) string {
	var b strings.Builder
	b.WriteString("# Capturas do cs2-clipei para o vídeo de apresentação\n\n")
	fmt.Fprintf(&b, "Geradas pelo app v%s em %s, com os dados reais deste PC.\n\n", m.AppVersion, m.CreatedAt)
	b.WriteString("## Telas capturadas\n\n")
	if len(m.Shots) == 0 {
		b.WriteString("- (nenhuma)\n")
	}
	for _, s := range m.Shots {
		fmt.Fprintf(&b, "- `%s` — %s (%d×%d)\n", s.File, s.Screen, s.Width, s.Height)
	}
	if len(m.Skipped) > 0 {
		b.WriteString("\n## Telas que faltaram\n\n")
		for _, s := range m.Skipped {
			fmt.Fprintf(&b, "- %s: %s\n", s.Screen, s.Reason)
		}
		b.WriteString("\nPara completar: prepare a tela indicada no app e rode \"Gerar capturas para vídeo\" de novo.\n")
	}
	b.WriteString("\n## Privacidade\n\n")
	b.WriteString("Nada foi enviado automaticamente. Campos de credencial (chave da FACEIT, " +
		"segredo do YouTube) são escondidos durante a captura. Confira as imagens e " +
		"envie esta pasta (zipada) para quem vai montar o vídeo.\n")
	return b.String()
}

func writePNG(path string, img image.Image) error {
	tmp := path + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return fmt.Errorf("criar captura: %w", err)
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return fmt.Errorf("codificar captura: %w", err)
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("fechar captura: %w", err)
	}
	return os.Rename(tmp, path)
}
