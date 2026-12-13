package main

// Download automático da demo da FACEIT a partir do app (v0.44.0),
// decisão do usuário: nada de extensão; ao clicar "Baixar demo" o
// app abre o Edge/Chrome instalado com um PERFIL DEDICADO e
// isolado (pasta própria do app, sessão persiste entre usos),
// navega até a sala da partida e clica em "Watch demo" via CDP
// (Chrome DevTools Protocol) em porta local temporária. O arquivo
// cai numa pasta controlada pelo app, que descompacta, valida e
// importa para a Biblioteca sozinho.
//
// Login: na primeira vez o usuário loga na janela do navegador
// dedicado (e resolve CAPTCHA/2FA se aparecer) — o app só espera,
// nunca guarda senha, nunca contorna CAPTCHA e nunca lê cookies.
// A verificação da Cloudflare ("Confirme que é humano") é
// detectada e pausa o fluxo com instrução na UI; a liberação fica
// salva no perfil dedicado, então nas próximas vezes tende a não
// pedir de novo.
// O clique acontece só na partida solicitada, após contagem
// regressiva cancelável na UI. Se qualquer etapa falhar, o fluxo
// manual anterior continua disponível (abrir a sala no navegador
// padrão + clicar + detecção automática).
//
// Nota de Termos: a FACEIT proíbe scripts automatizados na letra
// dos Termos; extensões populares que clicam pelo usuário
// (auto-accept etc.) são toleradas na prática há anos. O usuário
// aceitou essa zona cinzenta explicitamente. O caminho 100%
// oficial continua sendo a Downloads API aprovada
// (docs/FACEIT-DOWNLOADS-API.md).

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// ---------- cliente CDP mínimo ----------

type cdpEvent struct {
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

type cdpClient struct {
	conn   *websocket.Conn
	mu     sync.Mutex
	nextID int
	pend   map[int]chan cdpResponse
	events chan cdpEvent
	done   chan struct{}
}

type cdpResponse struct {
	Result json.RawMessage
	Err    error
}

func dialCDP(wsURL string) (*cdpClient, error) {
	d := websocket.Dialer{HandshakeTimeout: 10 * time.Second}
	conn, _, err := d.Dial(wsURL, nil)
	if err != nil {
		return nil, err
	}
	c := &cdpClient{
		conn: conn, pend: map[int]chan cdpResponse{},
		events: make(chan cdpEvent, 64), done: make(chan struct{}),
	}
	go c.readLoop()
	return c, nil
}

func (c *cdpClient) readLoop() {
	defer close(c.done)
	for {
		_, raw, err := c.conn.ReadMessage()
		if err != nil {
			c.mu.Lock()
			for id, ch := range c.pend {
				ch <- cdpResponse{Err: fmt.Errorf("conexão com o navegador caiu")}
				delete(c.pend, id)
			}
			c.mu.Unlock()
			return
		}
		var msg struct {
			ID     int             `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
			Result json.RawMessage `json:"result"`
			Error  *struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal(raw, &msg) != nil {
			continue
		}
		if msg.ID != 0 {
			c.mu.Lock()
			ch := c.pend[msg.ID]
			delete(c.pend, msg.ID)
			c.mu.Unlock()
			if ch != nil {
				if msg.Error != nil {
					ch <- cdpResponse{Err: fmt.Errorf("%s", msg.Error.Message)}
				} else {
					ch <- cdpResponse{Result: msg.Result}
				}
			}
			continue
		}
		if msg.Method != "" {
			select {
			case c.events <- cdpEvent{Method: msg.Method, Params: msg.Params}:
			default: // evento demais: descarta, o polling cobre
			}
		}
	}
}

func (c *cdpClient) call(ctx context.Context, method string, params any) (json.RawMessage, error) {
	c.mu.Lock()
	c.nextID++
	id := c.nextID
	ch := make(chan cdpResponse, 1)
	c.pend[id] = ch
	c.mu.Unlock()
	payload, _ := json.Marshal(map[string]any{"id": id, "method": method, "params": params})
	c.mu.Lock()
	err := c.conn.WriteMessage(websocket.TextMessage, payload)
	c.mu.Unlock()
	if err != nil {
		return nil, err
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-c.done:
		select {
		case r := <-ch:
			return r.Result, r.Err
		default:
			return nil, fmt.Errorf("conexão com o navegador caiu")
		}
	case r := <-ch:
		return r.Result, r.Err
	}
}

func (c *cdpClient) close() { _ = c.conn.Close() }

// ---------- descoberta do navegador ----------

// faceitBrowserCandidates: Edge primeiro (vem no Windows 10/11),
// Chrome como alternativa. Perfil é sempre o dedicado do app —
// o navegador pessoal do usuário nunca é tocado.
func faceitBrowserCandidates() []string {
	var out []string
	for _, env := range []string{"ProgramFiles(x86)", "ProgramFiles", "LocalAppData"} {
		base := os.Getenv(env)
		if base == "" {
			continue
		}
		out = append(out,
			filepath.Join(base, "Microsoft", "Edge", "Application", "msedge.exe"),
			filepath.Join(base, "Google", "Chrome", "Application", "chrome.exe"),
		)
	}
	return out
}

func findFaceitBrowser() string {
	for _, p := range faceitBrowserCandidates() {
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return p
		}
	}
	return ""
}

func faceitBrowserArgs(profileDir string) []string {
	return []string{
		"--user-data-dir=" + profileDir,
		"--remote-debugging-address=127.0.0.1",
		"--remote-debugging-port=0", // porta livre; lida do DevToolsActivePort
		// Sem flags extras de automação: só perfil isolado + porta
		// local temporária. Nada de evasão de detecção de bot.
		"about:blank",
	}
}

// ---------- sessão automática ----------

type faceitAutoConfig struct {
	downloadDir          string
	emit                 func(status, message string)
	pollInterval         time.Duration
	countdownSec         int
	loginTimeout         time.Duration
	captchaTimeout       time.Duration
	buttonTimeout        time.Duration
	downloadStartTimeout time.Duration
	downloadTimeout      time.Duration
}

func defaultFaceitAutoConfig(downloadDir string, emit func(string, string)) faceitAutoConfig {
	return faceitAutoConfig{
		downloadDir:          downloadDir,
		emit:                 emit,
		pollInterval:         time.Second,
		countdownSec:         3,
		loginTimeout:         5 * time.Minute,
		captchaTimeout:       10 * time.Minute,
		buttonTimeout:        90 * time.Second,
		downloadStartTimeout: 60 * time.Second,
		downloadTimeout:      15 * time.Minute,
	}
}

type faceitPageProbe struct {
	URL      string  `json:"url"`
	Ready    string  `json:"ready"`
	Login    bool    `json:"login"`
	Captcha  bool    `json:"captcha"`
	Found    bool    `json:"found"`
	Disabled bool    `json:"disabled"`
	Text     string  `json:"text"`
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
}

// faceitProbeJS procura o botão de baixar a demo por texto e por
// atributos, com alternativas (idiomas/variações), e detecta tela
// de login/CAPTCHA para o app pausar e o usuário resolver.
const faceitProbeJS = `(() => {
  const norm = (s) => (s || '').replace(/\s+/g, ' ').trim().toLowerCase();
  const visible = (el) => {
    const r = el.getBoundingClientRect();
    const st = getComputedStyle(el);
    return r.width > 0 && r.height > 0 && st.visibility !== 'hidden' && st.display !== 'none';
  };
  const body = norm(document.body ? document.body.innerText.slice(0, 4000) : '');
  const title = norm(document.title);
  const captcha = !!document.querySelector('iframe[src*="recaptcha"], iframe[src*="hcaptcha"], iframe[src*="turnstile"], iframe[src*="challenges.cloudflare.com"], .cf-turnstile, #challenge-form, #challenge-stage, input[name="cf-turnstile-response"]')
    || ['just a moment', 'um momento'].includes(title)
    || ['verify you are human', 'verifique se você é humano', 'confirme que é humano',
        'confirm you are human', 'executando verificação de segurança',
        'performing security verification', 'verifica se você não é um bot',
        'verify you are not a bot', 'checking your browser']
        .some((phrase) => body.includes(phrase));
  const login = /\/login|\/sign-in|\/auth/.test(location.pathname)
    || !!document.querySelector('input[type="password"]')
    || body.includes('log in to faceit') || body.includes('entrar na faceit');
  const wanted = ['watch demo', 'download demo', 'assistir demo', 'baixar demo', 'ver demo'];
  let best = null;
  for (const el of document.querySelectorAll('a, button, [role="button"]')) {
    if (!visible(el)) continue;
    const text = norm(el.innerText || el.textContent);
    const label = norm(el.getAttribute('aria-label') || el.title || '');
    const href = norm(el.getAttribute('href') || '');
    let score = 0;
    for (const w of wanted) {
      if (text === w) score = Math.max(score, 100);
      else if (text.includes(w)) score = Math.max(score, 80);
      else if (label.includes(w)) score = Math.max(score, 60);
    }
    if (href.includes('demo') && (href.includes('download') || href.includes('.dem'))) score = Math.max(score, 50);
    if (score > 0 && (!best || score > best.score)) best = { el, score, text };
  }
  if (!best) return JSON.stringify({ url: location.href, ready: document.readyState, login, captcha, found: false });
  best.el.scrollIntoView({ block: 'center' });
  const r = best.el.getBoundingClientRect();
  return JSON.stringify({
    url: location.href, ready: document.readyState, login, captcha,
    found: true, text: best.text,
    disabled: !!best.el.disabled || best.el.getAttribute('aria-disabled') === 'true',
    x: r.left + r.width / 2, y: r.top + r.height / 2,
  });
})()`

type faceitAutoSession struct {
	browser *cdpClient
	page    *cdpClient
	cfg     faceitAutoConfig
}

// run navega até a sala, espera login/CAPTCHA se preciso, clica em
// "Watch demo" após a contagem e espera o download terminar na
// pasta controlada. Devolve o caminho do arquivo baixado.
func (s *faceitAutoSession) run(ctx context.Context, roomURL string) (string, error) {
	emit := s.cfg.emit
	// Downloads da janela dedicada caem na pasta do app, com eventos.
	if _, err := s.browser.call(ctx, "Browser.setDownloadBehavior", map[string]any{
		"behavior": "allow", "downloadPath": s.cfg.downloadDir, "eventsEnabled": true,
	}); err != nil {
		return "", fmt.Errorf("não consegui configurar a pasta de download do navegador: %w", err)
	}
	_, _ = s.page.call(ctx, "Page.enable", map[string]any{})
	emit("opening", "Abrindo a sala da partida no navegador dedicado do app…")
	if _, err := s.page.call(ctx, "Page.navigate", map[string]any{"url": roomURL}); err != nil {
		return "", fmt.Errorf("não consegui abrir a sala da partida: %w", err)
	}

	probe, err := s.waitForButton(ctx)
	if err != nil {
		return "", err
	}

	for i := s.cfg.countdownSec; i > 0; i-- {
		emit("countdown", fmt.Sprintf("Botão \"%s\" encontrado — clicando em %d… (Cancelar interrompe)", probe.Text, i))
		if !sleepCtx(ctx, time.Second) {
			return "", ctx.Err()
		}
	}
	// Re-sonda para clicar na posição atual (layout pode ter mexido).
	if p, err := s.probe(ctx); err == nil && p.Found && !p.Disabled {
		probe = p
	}
	emit("clicking", "Clicando em \"Watch demo\"…")
	for _, typ := range []string{"mouseMoved", "mousePressed", "mouseReleased"} {
		params := map[string]any{"type": typ, "x": probe.X, "y": probe.Y}
		if typ != "mouseMoved" {
			params["button"] = "left"
			params["clickCount"] = 1
		}
		if _, err := s.page.call(ctx, "Input.dispatchMouseEvent", params); err != nil {
			return "", fmt.Errorf("clique falhou: %w", err)
		}
	}
	return s.waitDownload(ctx)
}

func (s *faceitAutoSession) probe(ctx context.Context) (faceitPageProbe, error) {
	raw, err := s.page.call(ctx, "Runtime.evaluate", map[string]any{
		"expression": faceitProbeJS, "returnByValue": true,
	})
	if err != nil {
		return faceitPageProbe{}, err
	}
	var resp struct {
		Result struct {
			Value string `json:"value"`
		} `json:"result"`
		ExceptionDetails *struct {
			Text string `json:"text"`
		} `json:"exceptionDetails"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return faceitPageProbe{}, err
	}
	if resp.ExceptionDetails != nil {
		return faceitPageProbe{}, fmt.Errorf("erro ao ler a página")
	}
	var p faceitPageProbe
	if err := json.Unmarshal([]byte(resp.Result.Value), &p); err != nil {
		return faceitPageProbe{}, err
	}
	return p, nil
}

func (s *faceitAutoSession) waitForButton(ctx context.Context) (faceitPageProbe, error) {
	emit := s.cfg.emit
	buttonDeadline := time.Now().Add(s.cfg.buttonTimeout)
	// Fase humana (verificação/login): prazo generoso e fixo a
	// partir de quando a tela aparece — não renova a cada sondagem,
	// mas trocar de fase (verificação -> login) ganha prazo novo.
	phase := ""
	var phaseDeadline time.Time
	for {
		if err := ctx.Err(); err != nil {
			return faceitPageProbe{}, err
		}
		p, err := s.probe(ctx)
		if err == nil {
			switch {
			case p.Captcha:
				if phase != "captcha" {
					phase = "captcha"
					phaseDeadline = time.Now().Add(s.cfg.captchaTimeout)
					emit("captcha", "Confirme que é humano na janela do navegador — eu continuo sozinho depois. A liberação fica salva neste perfil do app, então nas próximas vezes tende a não pedir de novo. (Não contorno a verificação; Cancelar interrompe.)")
				}
			case p.Login:
				if phase != "login" {
					phase = "login"
					phaseDeadline = time.Now().Add(s.cfg.loginTimeout)
					emit("login", "Primeira vez: faça login na FACEIT na janela do navegador dedicado que abriu (a sessão fica salva só nesse perfil do app; sua senha nunca passa pelo cs2-clipei). Depois do login, o download continua sozinho.")
				}
			case p.Found && !p.Disabled:
				return p, nil
			default:
				if phase != "" {
					// Verificação/login resolvidos: a sala ainda está
					// carregando, prazo do botão recomeça daqui.
					phase = ""
					buttonDeadline = time.Now().Add(s.cfg.buttonTimeout)
				}
			}
		}
		now := time.Now()
		if phase == "captcha" && now.After(phaseDeadline) {
			return faceitPageProbe{}, fmt.Errorf("a verificação de segurança não foi concluída em %s — tente de novo ou use o fluxo manual abaixo (Prefiro clicar eu mesmo)", s.cfg.captchaTimeout.Round(time.Minute))
		}
		if phase == "login" && now.After(phaseDeadline) {
			return faceitPageProbe{}, fmt.Errorf("login não concluído na janela do navegador em %s — tente de novo ou use o fluxo manual abaixo (Prefiro clicar eu mesmo)", s.cfg.loginTimeout.Round(time.Minute))
		}
		if phase == "" && now.After(buttonDeadline) {
			return faceitPageProbe{}, fmt.Errorf("não achei o botão \"Watch demo\" na sala (a página pode ter mudado ou a demo ainda não está pronta) — use o fluxo manual abaixo (Prefiro clicar eu mesmo)")
		}
		if !sleepCtx(ctx, s.cfg.pollInterval) {
			return faceitPageProbe{}, ctx.Err()
		}
	}
}

func (s *faceitAutoSession) waitDownload(ctx context.Context) (string, error) {
	emit := s.cfg.emit
	before := snapshotDemoFiles([]string{s.cfg.downloadDir})
	startDeadline := time.Now().Add(s.cfg.downloadStartTimeout)
	downloadDeadline := time.Now().Add(s.cfg.downloadTimeout)
	started := false
	suggested := ""
	lastEmit := time.Time{}
	for {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		// Eventos de download do navegador (progresso real).
	drain:
		for {
			select {
			case ev := <-s.browser.events:
				switch ev.Method {
				case "Browser.downloadWillBegin":
					var p struct {
						SuggestedFilename string `json:"suggestedFilename"`
					}
					_ = json.Unmarshal(ev.Params, &p)
					suggested = p.SuggestedFilename
					started = true
					emit("downloading", "Download começou — baixando a demo…")
				case "Browser.downloadProgress":
					var p struct {
						State         string `json:"state"`
						ReceivedBytes int64  `json:"receivedBytes"`
						TotalBytes    int64  `json:"totalBytes"`
					}
					_ = json.Unmarshal(ev.Params, &p)
					started = true
					if p.State == "completed" {
						if path := newestDemoFile(s.cfg.downloadDir, before, suggested); path != "" {
							return path, nil
						}
					}
					if p.State == "canceled" {
						return "", fmt.Errorf("o navegador cancelou o download — tente de novo ou use o fluxo manual")
					}
					if time.Since(lastEmit) > 2*time.Second && p.ReceivedBytes > 0 {
						lastEmit = time.Now()
						if p.TotalBytes > 0 {
							emit("downloading", fmt.Sprintf("Baixando a demo… %.0f de %.0f MB", float64(p.ReceivedBytes)/(1<<20), float64(p.TotalBytes)/(1<<20)))
						} else {
							emit("downloading", fmt.Sprintf("Baixando a demo… %.0f MB recebidos", float64(p.ReceivedBytes)/(1<<20)))
						}
					}
				}
			default:
				break drain
			}
		}
		// Arquivo final na pasta (cobre navegador sem evento).
		if path := newestDemoFile(s.cfg.downloadDir, before, suggested); path != "" {
			if waitFileStable(ctx, path) {
				return path, nil
			}
			return "", ctx.Err()
		}
		// Progresso pelo arquivo parcial, se o evento não vier.
		for _, size := range snapshotPartialDownloads([]string{s.cfg.downloadDir}) {
			if size > 0 {
				started = true
				if time.Since(lastEmit) > 4*time.Second {
					lastEmit = time.Now()
					emit("downloading", fmt.Sprintf("Baixando a demo… %.0f MB recebidos", float64(size)/(1<<20)))
				}
			}
		}
		now := time.Now()
		if !started && now.After(startDeadline) {
			return "", fmt.Errorf("o download não começou depois do clique (login/CAPTCHA pendente ou botão mudou) — use o fluxo manual abaixo")
		}
		if now.After(downloadDeadline) {
			return "", fmt.Errorf("download demorou demais e foi interrompido — tente de novo")
		}
		if !sleepCtx(ctx, s.cfg.pollInterval) {
			return "", ctx.Err()
		}
	}
}

// newestDemoFile acha o arquivo de demo novo na pasta (nome
// sugerido pelo navegador tem prioridade).
func newestDemoFile(dir string, before map[string]int64, suggested string) string {
	if suggested != "" {
		p := filepath.Join(dir, filepath.Base(suggested))
		if info, err := os.Stat(p); err == nil && info.Size() > 0 && isDemoArchive(p) {
			return p
		}
	}
	best := ""
	var bestTime time.Time
	for path := range snapshotDemoFiles([]string{dir}) {
		if _, existed := before[path]; existed {
			continue
		}
		if info, err := os.Stat(path); err == nil && info.ModTime().After(bestTime) {
			best, bestTime = path, info.ModTime()
		}
	}
	return best
}

// ---------- lançamento do navegador dedicado ----------

type faceitBrowserProc struct {
	cmd     *exec.Cmd
	httpURL string // http://127.0.0.1:<porta>
}

func launchFaceitBrowser(ctx context.Context, browserPath, profileDir string) (*faceitBrowserProc, error) {
	if err := os.MkdirAll(profileDir, 0o755); err != nil {
		return nil, err
	}
	portFile := filepath.Join(profileDir, "DevToolsActivePort")
	_ = os.Remove(portFile) // resíduo de sessão anterior
	cmd := exec.Command(browserPath, faceitBrowserArgs(profileDir)...)
	hideWindow(cmd)
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("não consegui abrir o navegador (%s): %w", filepath.Base(browserPath), err)
	}
	proc := &faceitBrowserProc{cmd: cmd}
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		if err := ctx.Err(); err != nil {
			proc.kill()
			return nil, err
		}
		if b, err := os.ReadFile(portFile); err == nil {
			lines := strings.Split(strings.TrimSpace(string(b)), "\n")
			if len(lines) > 0 {
				if port, err := strconv.Atoi(strings.TrimSpace(lines[0])); err == nil && port > 0 {
					proc.httpURL = fmt.Sprintf("http://127.0.0.1:%d", port)
					return proc, nil
				}
			}
		}
		time.Sleep(250 * time.Millisecond)
	}
	proc.kill()
	return nil, fmt.Errorf("o navegador dedicado não respondeu (se uma janela dele já estiver aberta, feche e tente de novo)")
}

func (p *faceitBrowserProc) kill() {
	if p.cmd != nil && p.cmd.Process != nil {
		_ = p.cmd.Process.Kill()
		_, _ = p.cmd.Process.Wait()
	}
}

// close pede o fechamento limpo via CDP e força se demorar — a
// porta de depuração morre junto, nada fica escutando.
func (p *faceitBrowserProc) close(browser *cdpClient) {
	if browser != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		_, _ = browser.call(ctx, "Browser.close", map[string]any{})
		cancel()
	}
	done := make(chan struct{})
	go func() {
		_, _ = p.cmd.Process.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		p.kill()
	}
}

var cdpHTTPClient = &http.Client{Timeout: 10 * time.Second}

func cdpGetJSON(httpURL, path string, out any) error {
	resp, err := cdpHTTPClient.Get(httpURL + path)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	return json.Unmarshal(body, out)
}

// connectFaceitAuto abre os dois canais CDP (browser + página).
func connectFaceitAuto(httpURL string) (browser, page *cdpClient, err error) {
	var version struct {
		WebSocketDebuggerURL string `json:"webSocketDebuggerUrl"`
	}
	if err := cdpGetJSON(httpURL, "/json/version", &version); err != nil || version.WebSocketDebuggerURL == "" {
		return nil, nil, fmt.Errorf("não consegui falar com o navegador dedicado")
	}
	browser, err = dialCDP(version.WebSocketDebuggerURL)
	if err != nil {
		return nil, nil, fmt.Errorf("não consegui falar com o navegador dedicado: %w", err)
	}
	deadline := time.Now().Add(15 * time.Second)
	for {
		var targets []struct {
			Type                 string `json:"type"`
			WebSocketDebuggerURL string `json:"webSocketDebuggerUrl"`
		}
		if err := cdpGetJSON(httpURL, "/json/list", &targets); err == nil {
			for _, t := range targets {
				if t.Type == "page" && t.WebSocketDebuggerURL != "" {
					page, err = dialCDP(t.WebSocketDebuggerURL)
					if err != nil {
						browser.close()
						return nil, nil, err
					}
					return browser, page, nil
				}
			}
		}
		if time.Now().After(deadline) {
			browser.close()
			return nil, nil, fmt.Errorf("a janela do navegador dedicado não abriu")
		}
		time.Sleep(300 * time.Millisecond)
	}
}

// ---------- método exposto à UI ----------

var faceitAutoCancel context.CancelFunc
var faceitAutoMu sync.Mutex

// DownloadFaceitDemoAuto é o "Baixar demo" automático: abre o
// navegador dedicado do app, clica em "Watch demo", baixa para a
// pasta controlada, descompacta e importa. Progresso e erros vão
// pelo evento faceit:progress; CancelFaceitAutoDownload interrompe.
func (a *App) DownloadFaceitDemoAuto(faceitURL, matchID string) error {
	u, err := url.Parse(normalizeFaceitURL(faceitURL))
	if err != nil || u.Scheme != "https" ||
		!(u.Host == "faceit.com" || strings.HasSuffix(u.Host, ".faceit.com")) {
		return fmt.Errorf("URL da partida inválida")
	}
	browserPath := findFaceitBrowser()
	if browserPath == "" {
		return fmt.Errorf("não achei o Microsoft Edge nem o Google Chrome instalado — use o fluxo manual abaixo")
	}
	ctx, cancel := context.WithCancel(context.Background())
	faceitAutoMu.Lock()
	if faceitAutoCancel != nil {
		faceitAutoCancel()
	}
	faceitAutoCancel = cancel
	faceitAutoMu.Unlock()
	a.CancelFaceitWatch() // um fluxo por vez

	go func() {
		defer cancel()
		emit := func(status, message string) {
			a.emit("faceit:progress", map[string]any{
				"matchId": matchID, "status": status, "message": message,
			})
		}
		profileDir := filepath.Join(dataDir(), "faceit-browser")
		downloadDir := filepath.Join(dataDir(), "faceit-downloads")
		if err := os.MkdirAll(downloadDir, 0o755); err != nil {
			emit("error", err.Error())
			return
		}
		emit("opening", "Abrindo o navegador dedicado do app (perfil isolado; seu navegador pessoal não é tocado)…")
		proc, err := launchFaceitBrowser(ctx, browserPath, profileDir)
		if err != nil {
			if ctx.Err() != nil {
				emit("error", "Download automático cancelado.")
			} else {
				emit("error", err.Error()+" — ou use o fluxo manual abaixo.")
			}
			return
		}
		browser, page, err := connectFaceitAuto(proc.httpURL)
		if err != nil {
			proc.kill()
			emit("error", err.Error()+" — ou use o fluxo manual abaixo.")
			return
		}
		session := &faceitAutoSession{
			browser: browser, page: page,
			cfg: defaultFaceitAutoConfig(downloadDir, emit),
		}
		path, err := session.run(ctx, u.String())
		page.close()
		proc.close(browser)
		browser.close()
		if err != nil {
			if ctx.Err() != nil {
				emit("error", "Download automático cancelado. Nada foi importado.")
			} else {
				emit("error", err.Error())
			}
			return
		}
		a.importFaceitFile(path, matchID)
	}()
	return nil
}

func (a *App) CancelFaceitAutoDownload() {
	faceitAutoMu.Lock()
	defer faceitAutoMu.Unlock()
	if faceitAutoCancel != nil {
		faceitAutoCancel()
		faceitAutoCancel = nil
	}
}
