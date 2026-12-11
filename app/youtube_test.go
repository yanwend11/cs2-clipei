package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNormalizeYoutubeUpload(t *testing.T) {
	if _, _, err := normalizeYoutubeUpload(YoutubeUploadRequest{}); err == nil {
		t.Error("sem título deveria falhar")
	}
	req, tags, err := normalizeYoutubeUpload(YoutubeUploadRequest{
		Title: " Fragmovie ", Tags: "cs2, dust2 ,, awp",
	})
	if err != nil || req.Privacy != "private" || len(tags) != 3 {
		t.Errorf("defaults: %+v %v %v", req, tags, err)
	}
	if _, _, err := normalizeYoutubeUpload(YoutubeUploadRequest{
		Title: "x", Privacy: "secreto",
	}); err == nil {
		t.Error("visibilidade inválida deveria falhar")
	}
}

func TestParseYoutubeRange(t *testing.T) {
	if got := parseYoutubeRange("bytes=0-12345", 999); got != 12346 {
		t.Errorf("range: %d", got)
	}
	if got := parseYoutubeRange("", 999); got != 999 {
		t.Errorf("fallback: %d", got)
	}
}

// Upload resumível contra servidor local: inicia sessão, recebe
// 308 com Range parcial, retoma do offset e conclui com ID.
func TestUploadYoutubeResumableMock(t *testing.T) {
	dir := t.TempDir()
	video := filepath.Join(dir, "compilacao.mp4")
	// 9 MiB força dois chunks de 8 MiB.
	if err := os.WriteFile(video, make([]byte, 9<<20), 0o644); err != nil {
		t.Fatal(err)
	}
	var ranges []string
	var metaTitle, metaPrivacy string
	mux := http.NewServeMux()
	mux.HandleFunc("/upload", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("uploadType") != "resumable" {
			t.Errorf("uploadType: %s", r.URL.RawQuery)
		}
		if r.Header.Get("Authorization") != "Bearer token-teste" {
			t.Errorf("auth: %s", r.Header.Get("Authorization"))
		}
		var meta struct {
			Snippet struct {
				Title string   `json:"title"`
				Tags  []string `json:"tags"`
			} `json:"snippet"`
			Status struct {
				Privacy string `json:"privacyStatus"`
			} `json:"status"`
		}
		_ = json.NewDecoder(r.Body).Decode(&meta)
		metaTitle, metaPrivacy = meta.Snippet.Title, meta.Status.Privacy
		w.Header().Set("Location", "http://"+r.Host+"/session")
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("/session", func(w http.ResponseWriter, r *http.Request) {
		ranges = append(ranges, r.Header.Get("Content-Range"))
		_, _ = io.Copy(io.Discard, r.Body)
		if len(ranges) == 1 {
			// Confirma só parte do primeiro chunk.
			w.Header().Set("Range", "bytes=0-4194303")
			w.WriteHeader(308)
			return
		}
		if strings.HasSuffix(r.Header.Get("Content-Range"), fmt.Sprintf("-%d/%d", (9<<20)-1, 9<<20)) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"abc123"}`))
			return
		}
		w.Header().Set("Range", fmt.Sprintf("bytes=0-%d", (8<<20)-1))
		w.WriteHeader(308)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	old := youtubeUploadURL
	youtubeUploadURL = srv.URL + "/upload"
	defer func() { youtubeUploadURL = old }()

	var lastPct int
	id, err := uploadYoutubeResumable(context.Background(), "token-teste",
		YoutubeUploadRequest{Path: video, Title: "Fragmovie", Privacy: "private"},
		[]string{"cs2"}, func(pct int) { lastPct = pct })
	if err != nil {
		t.Fatalf("upload mock: %v (ranges %v)", err, ranges)
	}
	if id != "abc123" || lastPct != 100 {
		t.Errorf("id=%q pct=%d", id, lastPct)
	}
	if metaTitle != "Fragmovie" || metaPrivacy != "private" {
		t.Errorf("meta: %q %q", metaTitle, metaPrivacy)
	}
	// Retomada honrou o Range confirmado (4194304).
	if len(ranges) < 2 || !strings.HasPrefix(ranges[1], "bytes 4194304-") {
		t.Errorf("ranges: %v", ranges)
	}
}
