package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yanwend11/cs2-clipei/core/sequences"
)

func mirvPovSeqs() []sequences.Sequence {
	return []sequences.Sequence{
		{ID: "seq-001", StartTick: 6400, EndTick: 6912, Round: 3},
		{ID: "seq-002", StartTick: 12800, EndTick: 13312, Round: 5},
	}
}

// Opção desligada (padrão): cfg sem nenhum mirv_pov — caminho padrão
// idêntico ao de antes da integração.
func TestMirvPovCfgOffByDefault(t *testing.T) {
	cfg := buildBatchRenderCfg(`C:\demos\match.dem`, "jogador", "76561198000000001", 5,
		"cs2clipei-record/batch-1", mirvPovSeqs(), normalizeSettings(Settings{}))
	if strings.Contains(cfg, "mirv_pov") {
		t.Fatalf("cfg com mirv_pov desligado contém mirv_pov:\n%s", cfg)
	}
	// v0.3.1: a barra da demo também não pode ser gravada no
	// caminho padrão.
	if !strings.Contains(cfg, "demo_ui_mode 0") {
		t.Fatal("cfg padrão precisa desligar a barra da demo (demo_ui_mode 0)")
	}
}

// Opção ligada: mirv_pov 1 uma única vez, depois do spec lock
// pós-seek e antes do primeiro record start; mirv_pov 0 no fim;
// buy menu/scoreboard desligados; voz team por padrão.
func TestMirvPovCfgOnOrder(t *testing.T) {
	s := normalizeSettings(Settings{MirvPov: true})
	cfg := buildBatchRenderCfg(`C:\demos\match.dem`, "jogador", "76561198000000001", 5,
		"cs2clipei-record/batch-1", mirvPovSeqs(), s)
	if n := strings.Count(cfg, "mirv_pov 1"); n != 1 {
		t.Fatalf("mirv_pov 1 aparece %d vezes, want 1", n)
	}
	on := strings.Index(cfg, "mirv_pov 1")
	firstRecord := strings.Index(cfg, "CS2CLIPEI_CLIP_START 1")
	if on < 0 || firstRecord < 0 || on > firstRecord {
		t.Fatal("mirv_pov 1 precisa vir antes do primeiro record start")
	}
	// Spec lock do ponto pós-seek (seekTick+32 = 6400-256+32) antes.
	lock := strings.Index(cfg, "mirv_cmd addAtTick 6176")
	if lock < 0 || lock > on {
		t.Fatal("mirv_pov 1 precisa vir depois do spec lock pós-seek (tick 6176)")
	}
	if !strings.Contains(cfg, "mirv_pov_voice team") ||
		!strings.Contains(cfg, "mirv_pov_buymenu 0") ||
		!strings.Contains(cfg, "mirv_pov_scoreboard 0") {
		t.Fatal("voz team e buy menu/scoreboard desligados precisam estar no cfg")
	}
	off := strings.Index(cfg, "mirv_pov 0")
	lastEnd := strings.LastIndex(cfg, "mirv_streams record end")
	if off < 0 || off < lastEnd {
		t.Fatal("mirv_pov 0 precisa vir depois do último record end")
	}
	// Sem o preset de espectador brigando com o fork.
	if strings.Contains(cfg, "HudSpectator") || strings.Contains(cfg, "cl_radar_always_centered") {
		t.Fatal("cfg mirv_pov não deve reaplicar o preset de espectador")
	}
	// v0.3.1 (teste real): o fork não esconde a barra de controle
	// da demo nem os convars de espectador — demo_ui_mode 0 precisa
	// estar no cfg ANTES do playdemo (e reaplicado nos prepares) e
	// antes do primeiro record, senão a timeline é gravada.
	if !strings.Contains(cfg, "demo_ui_mode 0") {
		t.Fatal("cfg mirv_pov precisa desligar a barra da demo (demo_ui_mode 0)")
	}
	if strings.Index(cfg, "demo_ui_mode 0") > strings.Index(cfg, "playdemo") {
		t.Fatal("demo_ui_mode 0 precisa vir antes do playdemo")
	}
	for _, want := range []string{"cl_spec_show_bindings 0", "cl_spec_stats 0",
		"cl_drawhud_specvote 0", "cl_drawhud 1", "spec_show_xray 0"} {
		if !strings.Contains(cfg, want) {
			t.Fatalf("cfg mirv_pov precisa conter %q", want)
		}
	}
	for _, line := range strings.Split(cfg, "\n") {
		if len(line) > 500 {
			t.Fatalf("linha de cfg longa demais (%d): %s", len(line), line)
		}
	}
}

func TestMirvPovVoiceOff(t *testing.T) {
	s := normalizeSettings(Settings{MirvPov: true, MirvPovVoiceOff: true})
	cfg := buildBatchRenderCfg(`C:\demos\match.dem`, "jogador", "76561198000000001", 5,
		"cs2clipei-record/batch-1", mirvPovSeqs(), s)
	if !strings.Contains(cfg, "mirv_pov_voice off") {
		t.Fatal("voz desligada precisa virar mirv_pov_voice off")
	}
}

// Clip colado no início da demo: ainda liga o mirv_pov (tick 64).
func TestMirvPovCfgClipAtDemoStart(t *testing.T) {
	seqs := []sequences.Sequence{{ID: "seq-001", StartTick: 100, EndTick: 612, Round: 1}}
	cfg := buildBatchRenderCfg(`C:\demos\match.dem`, "jogador", "76561198000000001", 5,
		"cs2clipei-record/batch-1", seqs, normalizeSettings(Settings{MirvPov: true}))
	if !strings.Contains(cfg, "mirv_pov 1") {
		t.Fatal("clip no início da demo também precisa ligar o mirv_pov")
	}
	if strings.Index(cfg, "mirv_pov 1") > strings.Index(cfg, "CS2CLIPEI_CLIP_START 1") {
		t.Fatal("mirv_pov 1 precisa vir antes do record start")
	}
}

// Overlay: extrai por cima preservando os outros arquivos da pasta
// (a DLL do fork sobre a cópia do HLAE oficial em x64/).
func TestDownloadOverlayPreservesExisting(t *testing.T) {
	shrinkDownloadTimers(t)
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range map[string]string{
		"AfxHookSource2.dll": "fork dll",
		"LICENSE":            "agpl",
	} {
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
	sum := sha256.Sum256(buf.Bytes())
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(buf.Bytes())
	}))
	defer srv.Close()

	dest := filepath.Join(t.TempDir(), "x64")
	if err := os.MkdirAll(dest, 0o755); err != nil {
		t.Fatal(err)
	}
	keep := filepath.Join(dest, "outro-arquivo-do-hlae.txt")
	if err := os.WriteFile(keep, []byte("oficial"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dest, "AfxHookSource2.dll"), []byte("oficial"), 0o644); err != nil {
		t.Fatal(err)
	}
	tool := pinnedTool{Name: "mirv_pov", Version: "t", URLs: []string{srv.URL},
		SHA256: hex.EncodeToString(sum[:]), ExeRel: "AfxHookSource2.dll"}
	if err := downloadAndExtractOverlay(tool, dest, func(string) {}, nil); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(keep); string(b) != "oficial" {
		t.Fatal("overlay apagou arquivo existente da pasta")
	}
	if b, _ := os.ReadFile(filepath.Join(dest, "AfxHookSource2.dll")); string(b) != "fork dll" {
		t.Fatal("overlay não substituiu a DLL")
	}
	if !fileExists(filepath.Join(dest, "LICENSE")) {
		t.Fatal("licença do zip não foi mantida junto da DLL")
	}
	if _, err := os.Stat(dest + ".tmp"); !os.IsNotExist(err) {
		t.Fatal("staging do overlay ficou para trás")
	}
}

// Hash pinado do zip/DLL e URLs são os da release analisada; a DLL
// AGPL nunca é embutida (sem go:embed dela no pacote).
func TestMirvPovPinned(t *testing.T) {
	if pinnedMirvPov.SHA256 != mirvPovZipSHA256 || len(mirvPovZipSHA256) != 64 {
		t.Fatal("hash do zip do mirv_pov não pinado")
	}
	if len(mirvPovDLLSHA256) != 64 {
		t.Fatal("hash da DLL do mirv_pov não pinado")
	}
	if !strings.HasPrefix(mirvPovZipURL, "https://github.com/WangChuDi/advancedfx/releases/download/") {
		t.Fatal("DLL precisa baixar direto do GitHub do fork")
	}
	if !strings.Contains(mirvPovSourceURL, "source.zip") {
		t.Fatal("fonte correspondente precisa estar linkada")
	}
}
