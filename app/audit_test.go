package main

// Regressões da auditoria de 2026-12-11: tetos de tamanho em
// download/descompressão e override de ambiente restrito.

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCopyLimited(t *testing.T) {
	var buf bytes.Buffer
	if _, err := copyLimited(&buf, strings.NewReader("12345"), 5, "teste"); err != nil {
		t.Fatalf("no limite deveria passar: %v", err)
	}
	buf.Reset()
	if _, err := copyLimited(&buf, strings.NewReader("123456"), 5, "teste"); err == nil {
		t.Error("acima do limite deveria falhar")
	}
}

func TestExtractZipEntryLimit(t *testing.T) {
	old := maxExtractEntryBytes
	maxExtractEntryBytes = 10
	defer func() { maxExtractEntryBytes = old }()
	dir := t.TempDir()
	zipPath := filepath.Join(dir, "bomb.zip")
	if err := writeTestZip(zipPath, map[string]string{"big.bin": strings.Repeat("A", 100)}); err != nil {
		t.Fatal(err)
	}
	if err := extractZip(zipPath, filepath.Join(dir, "out"), ""); err == nil {
		t.Error("entrada acima do teto deveria ser rejeitada")
	}
}

func TestExtractZipTotalLimit(t *testing.T) {
	oldEntry, oldTotal := maxExtractEntryBytes, maxExtractTotalBytes
	maxExtractEntryBytes, maxExtractTotalBytes = 100, 15
	defer func() { maxExtractEntryBytes, maxExtractTotalBytes = oldEntry, oldTotal }()
	dir := t.TempDir()
	zipPath := filepath.Join(dir, "many.zip")
	if err := writeTestZip(zipPath, map[string]string{
		"a.bin": strings.Repeat("A", 10),
		"b.bin": strings.Repeat("B", 10),
	}); err != nil {
		t.Fatal(err)
	}
	if err := extractZip(zipPath, filepath.Join(dir, "out"), ""); err == nil {
		t.Error("soma acima do teto deveria ser rejeitada")
	}
}

func TestExtractDemoSizeLimit(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	old := maxDemoBytes
	maxDemoBytes = 16
	defer func() { maxDemoBytes = old }()
	src := filepath.Join(t.TempDir(), "grande.dem.gz")
	writeFakeDemo(t, src, "gz")
	if _, err := extractDemo(src, "match-grande"); err == nil {
		t.Error("demo descompactada acima do teto deveria ser rejeitada")
	}
}

func TestEnvOverrideOnlyExistingFile(t *testing.T) {
	t.Setenv("CS2CLIPEI_FFMPEG", filepath.Join(t.TempDir(), "nao-existe.exe"))
	if got := ffmpegExe(); strings.Contains(got, "nao-existe") {
		t.Errorf("override inexistente não deveria ser honrado: %s", got)
	}
	real := filepath.Join(t.TempDir(), "ffmpeg.exe")
	if err := os.WriteFile(real, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CS2CLIPEI_FFMPEG", real)
	if got := ffmpegExe(); got != real {
		t.Errorf("override existente deveria ser honrado: %s", got)
	}
}
