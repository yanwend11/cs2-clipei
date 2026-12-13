package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// Servidor CDP falso: simula a sala da FACEIT (login -> botão
// "Watch demo" -> download) sem conta nem navegador de verdade.
type fakeCDP struct {
	t           *testing.T
	downloadDir string
	mu          sync.Mutex
	probeCount  int
	clicks      []map[string]any
	navigatedTo string
	downloadSet bool
	browserConn *websocket.Conn
}

func (f *fakeCDP) handleWS(isBrowser bool) http.HandlerFunc {
	up := websocket.Upgrader{}
	return func(w http.ResponseWriter, r *http.Request) {
		conn, err := up.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		if isBrowser {
			f.mu.Lock()
			f.browserConn = conn
			f.mu.Unlock()
		}
		for {
			_, raw, err := conn.ReadMessage()
			if err != nil {
				return
			}
			var msg struct {
				ID     int             `json:"id"`
				Method string          `json:"method"`
				Params json.RawMessage `json:"params"`
			}
			if json.Unmarshal(raw, &msg) != nil {
				continue
			}
			result := f.dispatch(isBrowser, msg.Method, msg.Params)
			resp, _ := json.Marshal(map[string]any{"id": msg.ID, "result": result})
			f.mu.Lock()
			_ = conn.WriteMessage(websocket.TextMessage, resp)
			f.mu.Unlock()
		}
	}
}

func (f *fakeCDP) dispatch(isBrowser bool, method string, params json.RawMessage) any {
	f.mu.Lock()
	defer f.mu.Unlock()
	switch method {
	case "Browser.setDownloadBehavior":
		f.downloadSet = true
	case "Page.navigate":
		var p struct {
			URL string `json:"url"`
		}
		_ = json.Unmarshal(params, &p)
		f.navigatedTo = p.URL
	case "Runtime.evaluate":
		f.probeCount++
		probe := faceitPageProbe{URL: "https://www.faceit.com/en/cs2/room/1-abc", Ready: "complete"}
		if f.probeCount == 1 {
			probe.Login = true // primeira sondagem: tela de login
		} else {
			probe.Found = true
			probe.Text = "watch demo"
			probe.X, probe.Y = 640, 420
		}
		b, _ := json.Marshal(probe)
		return map[string]any{"result": map[string]any{"value": string(b)}}
	case "Input.dispatchMouseEvent":
		var p map[string]any
		_ = json.Unmarshal(params, &p)
		f.clicks = append(f.clicks, p)
		if p["type"] == "mouseReleased" {
			go f.finishDownload()
		}
	}
	return map[string]any{}
}

func (f *fakeCDP) finishDownload() {
	time.Sleep(50 * time.Millisecond)
	name := "1-abc.dem.zst"
	_ = os.WriteFile(filepath.Join(f.downloadDir, name), []byte("fake-demo-bytes"), 0o644)
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.browserConn == nil {
		return
	}
	for _, ev := range []map[string]any{
		{"method": "Browser.downloadWillBegin", "params": map[string]any{"suggestedFilename": name}},
		{"method": "Browser.downloadProgress", "params": map[string]any{"state": "inProgress", "receivedBytes": 10, "totalBytes": 15}},
		{"method": "Browser.downloadProgress", "params": map[string]any{"state": "completed", "receivedBytes": 15, "totalBytes": 15}},
	} {
		b, _ := json.Marshal(ev)
		_ = f.browserConn.WriteMessage(websocket.TextMessage, b)
	}
}

func TestFaceitAutoDownloadFlow(t *testing.T) {
	downloadDir := t.TempDir()
	fake := &fakeCDP{t: t, downloadDir: downloadDir}
	mux := http.NewServeMux()
	var srv *httptest.Server
	wsBase := func() string { return "ws" + strings.TrimPrefix(srv.URL, "http") }
	mux.HandleFunc("/json/version", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"webSocketDebuggerUrl": wsBase() + "/browser"})
	})
	mux.HandleFunc("/json/list", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode([]map[string]any{
			{"type": "page", "webSocketDebuggerUrl": wsBase() + "/page"},
		})
	})
	mux.HandleFunc("/browser", fake.handleWS(true))
	mux.HandleFunc("/page", fake.handleWS(false))
	srv = httptest.NewServer(mux)
	defer srv.Close()

	browser, page, err := connectFaceitAuto(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer browser.close()
	defer page.close()

	var statuses []string
	cfg := defaultFaceitAutoConfig(downloadDir, func(status, message string) {
		statuses = append(statuses, status)
	})
	cfg.pollInterval = 20 * time.Millisecond
	cfg.countdownSec = 1
	cfg.loginTimeout = 5 * time.Second
	cfg.buttonTimeout = 5 * time.Second
	cfg.downloadStartTimeout = 5 * time.Second
	cfg.downloadTimeout = 10 * time.Second

	session := &faceitAutoSession{browser: browser, page: page, cfg: cfg}
	path, err := session.run(context.Background(), "https://www.faceit.com/en/cs2/room/1-abc")
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(path) != "1-abc.dem.zst" {
		t.Fatalf("arquivo inesperado: %s", path)
	}
	fake.mu.Lock()
	defer fake.mu.Unlock()
	if !fake.downloadSet {
		t.Fatal("Browser.setDownloadBehavior não foi chamado")
	}
	if fake.navigatedTo != "https://www.faceit.com/en/cs2/room/1-abc" {
		t.Fatalf("navegou para %q", fake.navigatedTo)
	}
	released := 0
	for _, c := range fake.clicks {
		if c["type"] == "mouseReleased" {
			released++
			if c["x"] != 640.0 || c["y"] != 420.0 {
				t.Fatalf("clique fora do botão: %v", c)
			}
		}
	}
	if released != 1 {
		t.Fatalf("esperava 1 clique, veio %d (%v)", released, fake.clicks)
	}
	joined := strings.Join(statuses, ",")
	for _, want := range []string{"opening", "login", "countdown", "clicking", "downloading"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("status %q não emitido; emitidos: %s", want, joined)
		}
	}
}

func TestFaceitAutoCancelDuringCountdown(t *testing.T) {
	downloadDir := t.TempDir()
	fake := &fakeCDP{t: t, downloadDir: downloadDir}
	fake.probeCount = 1 // pula a tela de login da simulação
	mux := http.NewServeMux()
	var srv *httptest.Server
	wsBase := func() string { return "ws" + strings.TrimPrefix(srv.URL, "http") }
	mux.HandleFunc("/json/version", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"webSocketDebuggerUrl": wsBase() + "/browser"})
	})
	mux.HandleFunc("/json/list", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode([]map[string]any{{"type": "page", "webSocketDebuggerUrl": wsBase() + "/page"}})
	})
	mux.HandleFunc("/browser", fake.handleWS(true))
	mux.HandleFunc("/page", fake.handleWS(false))
	srv = httptest.NewServer(mux)
	defer srv.Close()

	browser, page, err := connectFaceitAuto(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer browser.close()
	defer page.close()

	ctx, cancel := context.WithCancel(context.Background())
	cfg := defaultFaceitAutoConfig(downloadDir, func(status, message string) {
		if status == "countdown" {
			cancel()
		}
	})
	cfg.pollInterval = 20 * time.Millisecond
	cfg.countdownSec = 3
	session := &faceitAutoSession{browser: browser, page: page, cfg: cfg}
	if _, err := session.run(ctx, "https://www.faceit.com/en/cs2/room/1-abc"); err == nil {
		t.Fatal("cancelamento na contagem deveria interromper")
	}
	fake.mu.Lock()
	defer fake.mu.Unlock()
	if len(fake.clicks) != 0 {
		t.Fatalf("clicou mesmo cancelado: %v", fake.clicks)
	}
}

func TestFaceitBrowserArgsIsolatedProfile(t *testing.T) {
	args := strings.Join(faceitBrowserArgs(`C:\app\faceit-browser`), " ")
	for _, want := range []string{
		`--user-data-dir=C:\app\faceit-browser`,
		"--remote-debugging-address=127.0.0.1",
		"--remote-debugging-port=0",
	} {
		if !strings.Contains(args, want) {
			t.Fatalf("argumento %q ausente em %q", want, args)
		}
	}
	if strings.Contains(args, "0.0.0.0") {
		t.Fatal("porta de depuração não pode escutar fora do localhost")
	}
}

func TestFaceitProbeJSFindsWatchDemo(t *testing.T) {
	for _, want := range []string{"watch demo", "baixar demo", "recaptcha", "password"} {
		if !strings.Contains(faceitProbeJS, want) {
			t.Fatalf("sonda não cobre %q", want)
		}
	}
}
