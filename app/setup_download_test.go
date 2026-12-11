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
	"testing"
	"time"
)

func testToolZip(t *testing.T) ([]byte, string) {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create("tool/tool.exe")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("fake exe")); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(buf.Bytes())
	return buf.Bytes(), hex.EncodeToString(sum[:])
}

func shrinkDownloadTimers(t *testing.T) {
	t.Helper()
	oldInactivity, oldBackoff := downloadInactivityTimeout, downloadRetryBackoff
	downloadInactivityTimeout = 300 * time.Millisecond
	downloadRetryBackoff = 10 * time.Millisecond
	t.Cleanup(func() {
		downloadInactivityTimeout, downloadRetryBackoff = oldInactivity, oldBackoff
	})
}

// Primary source fails, fallback serves the file: install succeeds,
// progress events fire, and the hash is verified before extraction.
func TestDownloadFallbackAndProgress(t *testing.T) {
	shrinkDownloadTimers(t)
	data, hash := testToolZip(t)
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "nope", http.StatusInternalServerError)
	}))
	defer bad.Close()
	good := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(data)
	}))
	defer good.Close()

	tool := pinnedTool{Name: "Tool", Version: "1", URLs: []string{bad.URL, good.URL},
		SHA256: hash, ExeRel: "tool.exe", StripPrefix: "tool/"}
	dest := filepath.Join(t.TempDir(), "tool")
	var events []DownloadProgress
	err := downloadAndExtract(tool, dest, func(string) {}, func(p DownloadProgress) {
		events = append(events, p)
	})
	if err != nil {
		t.Fatal(err)
	}
	if !fileExists(filepath.Join(dest, "tool.exe")) {
		t.Fatal("tool.exe not installed")
	}
	if len(events) == 0 {
		t.Fatal("no progress events emitted")
	}
	last := events[len(events)-1]
	if last.Downloaded != int64(len(data)) || last.Percent != 100 {
		t.Fatalf("final progress = %+v, want %d bytes at 100%%", last, len(data))
	}
	if last.Attempt != 2 {
		t.Fatalf("final attempt = %d, want 2 (fallback)", last.Attempt)
	}
}

// A connection that stalls mid-download hits the inactivity timeout,
// retries, and never installs a partial file.
func TestDownloadStallTimesOutAndDoesNotInstall(t *testing.T) {
	shrinkDownloadTimers(t)
	data, hash := testToolZip(t)
	stall := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(data[:4])
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		<-r.Context().Done() // hang until the client gives up
	}))
	defer stall.Close()

	tool := pinnedTool{Name: "Tool", Version: "1", URLs: []string{stall.URL},
		SHA256: hash, ExeRel: "tool.exe", StripPrefix: "tool/"}
	dest := filepath.Join(t.TempDir(), "tool")
	start := time.Now()
	err := downloadAndExtract(tool, dest, func(string) {}, nil)
	if err == nil {
		t.Fatal("expected error from stalled download")
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Fatalf("stall took %v; inactivity timeout not working", elapsed)
	}
	if _, statErr := os.Stat(dest); !os.IsNotExist(statErr) {
		t.Fatalf("partial download left something at %s", dest)
	}
	if _, statErr := os.Stat(dest + ".tmp"); !os.IsNotExist(statErr) {
		t.Fatalf("staging folder left behind at %s.tmp", dest)
	}
}

// A hash mismatch is discarded and retried, never extracted.
func TestDownloadHashMismatchDiscarded(t *testing.T) {
	shrinkDownloadTimers(t)
	data, _ := testToolZip(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(data)
	}))
	defer srv.Close()

	tool := pinnedTool{Name: "Tool", Version: "1", URLs: []string{srv.URL},
		SHA256: "0000000000000000000000000000000000000000000000000000000000000000",
		ExeRel: "tool.exe", StripPrefix: "tool/"}
	dest := filepath.Join(t.TempDir(), "tool")
	if err := downloadAndExtract(tool, dest, func(string) {}, nil); err == nil {
		t.Fatal("expected hash mismatch error")
	}
	if _, statErr := os.Stat(dest); !os.IsNotExist(statErr) {
		t.Fatalf("hash-mismatched download was installed at %s", dest)
	}
}
