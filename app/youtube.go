package main

// Upload para o YouTube pela API oficial (v0.20.0): YouTube Data
// API v3 com OAuth 2.0 do PRÓPRIO usuário. Ele cria as credenciais
// (OAuth client "Desktop") no Google Cloud dele e cola client ID +
// secret nas settings locais — nada de credencial nossa embutida,
// nada de automatizar login/cookie. O consentimento acontece no
// navegador, na conta dele, e o retorno cai num servidor loopback
// temporário (127.0.0.1, porta efêmera) com state + PKCE. O refresh
// token fica num arquivo próprio (0600) na pasta de dados, nunca em
// log/repo. Upload resumível em chunks com progresso e retomada.
//
// Limite conhecido: projeto do Google Cloud ainda não verificado /
// sem auditoria da API pode ter uploads forçados a privado pelo
// YouTube até a verificação — por isso o padrão é privado e a UI
// avisa. Passo a passo em docs/YOUTUBE-UPLOAD.md.

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	"image/jpeg"
	_ "image/png"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// vars (não consts) para os testes apontarem para servidor local.
var (
	youtubeAuthURL   = "https://accounts.google.com/o/oauth2/v2/auth"
	youtubeTokenURL  = "https://oauth2.googleapis.com/token"
	youtubeAPIBase   = "https://www.googleapis.com/youtube/v3"
	youtubeUploadURL = "https://www.googleapis.com/upload/youtube/v3/videos"
	// thumbnails.set aceita o mesmo escopo youtube.upload já
	// concedido — conectar de novo não é necessário (v0.30.0).
	youtubeThumbnailURL = "https://www.googleapis.com/upload/youtube/v3/thumbnails/set"
)

const youtubeScope = "https://www.googleapis.com/auth/youtube.upload"

type youtubeToken struct {
	RefreshToken string `json:"refreshToken"`
	AccessToken  string `json:"accessToken"`
	ExpiryUnix   int64  `json:"expiryUnix"`
	ChannelTitle string `json:"channelTitle"`
}

func youtubeTokenPath() string {
	return filepath.Join(dataDir(), "youtube-token.json")
}

func loadYoutubeToken() (youtubeToken, bool) {
	b, err := os.ReadFile(youtubeTokenPath())
	if err != nil {
		return youtubeToken{}, false
	}
	var t youtubeToken
	if json.Unmarshal(b, &t) != nil || t.RefreshToken == "" {
		return youtubeToken{}, false
	}
	return t, true
}

func saveYoutubeToken(t youtubeToken) error {
	if err := os.MkdirAll(dataDir(), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(t, "", "  ")
	if err != nil {
		return err
	}
	tmp := youtubeTokenPath() + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	_ = os.Chmod(tmp, 0o600)
	return os.Rename(tmp, youtubeTokenPath())
}

// YoutubeStatus é o estado da conexão mostrado na aba Compilação.
type YoutubeStatus struct {
	Configured   bool   `json:"configured"` // client ID/secret preenchidos
	Connected    bool   `json:"connected"`  // refresh token guardado
	ChannelTitle string `json:"channelTitle"`
	Detail       string `json:"detail"`
}

func (a *App) YoutubeStatus() YoutubeStatus {
	s := normalizeSettings(a.store.settings)
	st := YoutubeStatus{Configured: s.YoutubeClientID != "" && s.YoutubeClientSecret != ""}
	if t, ok := loadYoutubeToken(); ok {
		st.Connected = true
		st.ChannelTitle = t.ChannelTitle
	}
	switch {
	case !st.Configured:
		st.Detail = "Cole o client ID e o secret do seu projeto no Google Cloud (passo a passo em Detalhes)."
	case !st.Connected:
		st.Detail = "Clique em Conectar conta e autorize no navegador."
	default:
		st.Detail = "Conta conectada. Uploads novos nascem privados por padrão."
	}
	return st
}

// ytAuthPending guarda o fluxo OAuth em andamento (state + PKCE).
type ytAuthPending struct {
	state    string
	verifier string
	redirect string
	server   *http.Server
}

func randToken(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func pkceChallenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// StartYoutubeAuth abre o consentimento do Google no navegador e
// aguarda o retorno no loopback. Devolve a URL aberta (a UI só
// mostra o estado; o sucesso chega pelo evento youtube:changed).
func (a *App) StartYoutubeAuth() (string, error) {
	s := normalizeSettings(a.store.settings)
	if s.YoutubeClientID == "" || s.YoutubeClientSecret == "" {
		return "", fmt.Errorf("preencha o client ID e o secret do Google Cloud antes de conectar")
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	pending := &ytAuthPending{
		state:    randToken(16),
		verifier: randToken(32),
		redirect: fmt.Sprintf("http://127.0.0.1:%d/callback", ln.Addr().(*net.TCPAddr).Port),
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/callback", func(w http.ResponseWriter, r *http.Request) {
		a.handleYoutubeCallback(w, r, pending)
	})
	pending.server = &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}

	a.mu.Lock()
	if a.ytPending != nil && a.ytPending.server != nil {
		_ = a.ytPending.server.Close()
	}
	a.ytPending = pending
	a.mu.Unlock()

	go func() {
		_ = pending.server.Serve(ln)
	}()
	// O fluxo expira em 5 minutos; depois disso o loopback fecha.
	go func() {
		time.Sleep(5 * time.Minute)
		_ = pending.server.Close()
	}()

	q := url.Values{
		"client_id":             {s.YoutubeClientID},
		"redirect_uri":          {pending.redirect},
		"response_type":         {"code"},
		"scope":                 {youtubeScope},
		"state":                 {pending.state},
		"code_challenge":        {pkceChallenge(pending.verifier)},
		"code_challenge_method": {"S256"},
		"access_type":           {"offline"},
		"prompt":                {"consent"},
	}
	authURL := youtubeAuthURL + "?" + q.Encode()
	if a.ctx != nil {
		runtime.BrowserOpenURL(a.ctx, authURL)
	}
	return authURL, nil
}

func (a *App) handleYoutubeCallback(w http.ResponseWriter, r *http.Request, pending *ytAuthPending) {
	defer func() { go pending.server.Close() }()
	page := func(msg string) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprintf(w, "<!doctype html><html lang=\"pt-BR\"><body style=\"font-family:sans-serif;background:#0a0a0b;color:#eef1f7;padding:40px\"><h2>cs2-clipei</h2><p>%s</p></body></html>", msg)
	}
	if r.URL.Query().Get("state") != pending.state {
		page("Estado inválido — feche esta aba e tente conectar de novo pelo app.")
		return
	}
	code := r.URL.Query().Get("code")
	if code == "" {
		page("Autorização cancelada — feche esta aba e tente de novo pelo app, se quiser.")
		return
	}
	s := normalizeSettings(a.store.settings)
	tok, err := exchangeYoutubeCode(context.Background(), s, code, pending.redirect, pending.verifier)
	if err != nil {
		page("Não consegui concluir a conexão. Volte ao app e tente de novo.")
		a.emit("youtube:error", err.Error())
		return
	}
	if title, err := fetchYoutubeChannel(context.Background(), tok.AccessToken); err == nil {
		tok.ChannelTitle = title
	}
	if err := saveYoutubeToken(tok); err != nil {
		page("Não consegui guardar a conexão. Volte ao app e tente de novo.")
		a.emit("youtube:error", err.Error())
		return
	}
	page("Conta do YouTube conectada. Pode fechar esta aba e voltar ao cs2-clipei.")
	a.emit("youtube:changed", a.YoutubeStatus())
}

type oauthTokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int    `json:"expires_in"`
	Error        string `json:"error"`
	ErrorDesc    string `json:"error_description"`
}

func postYoutubeToken(ctx context.Context, form url.Values) (oauthTokenResponse, error) {
	var out oauthTokenResponse
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, youtubeTokenURL,
		strings.NewReader(form.Encode()))
	if err != nil {
		return out, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return out, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err := json.Unmarshal(body, &out); err != nil {
		return out, fmt.Errorf("resposta inesperada do Google (HTTP %d)", resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK || out.AccessToken == "" {
		msg := out.ErrorDesc
		if msg == "" {
			msg = out.Error
		}
		return out, fmt.Errorf("google recusou o token (HTTP %d): %s", resp.StatusCode, msg)
	}
	return out, nil
}

func exchangeYoutubeCode(ctx context.Context, s Settings, code, redirect, verifier string) (youtubeToken, error) {
	resp, err := postYoutubeToken(ctx, url.Values{
		"client_id":     {s.YoutubeClientID},
		"client_secret": {s.YoutubeClientSecret},
		"code":          {code},
		"code_verifier": {verifier},
		"grant_type":    {"authorization_code"},
		"redirect_uri":  {redirect},
	})
	if err != nil {
		return youtubeToken{}, err
	}
	if resp.RefreshToken == "" {
		return youtubeToken{}, fmt.Errorf("o Google não devolveu refresh token; revogue o acesso do app na conta e conecte de novo")
	}
	return youtubeToken{
		RefreshToken: resp.RefreshToken,
		AccessToken:  resp.AccessToken,
		ExpiryUnix:   time.Now().Add(time.Duration(resp.ExpiresIn) * time.Second).Unix(),
	}, nil
}

// youtubeAccessToken devolve um access token válido, renovando pelo
// refresh token quando preciso.
func (a *App) youtubeAccessToken(ctx context.Context) (string, error) {
	s := normalizeSettings(a.store.settings)
	tok, ok := loadYoutubeToken()
	if !ok {
		return "", fmt.Errorf("conta do YouTube não conectada")
	}
	if tok.AccessToken != "" && time.Now().Unix() < tok.ExpiryUnix-60 {
		return tok.AccessToken, nil
	}
	resp, err := postYoutubeToken(ctx, url.Values{
		"client_id":     {s.YoutubeClientID},
		"client_secret": {s.YoutubeClientSecret},
		"refresh_token": {tok.RefreshToken},
		"grant_type":    {"refresh_token"},
	})
	if err != nil {
		return "", err
	}
	tok.AccessToken = resp.AccessToken
	tok.ExpiryUnix = time.Now().Add(time.Duration(resp.ExpiresIn) * time.Second).Unix()
	if resp.RefreshToken != "" {
		tok.RefreshToken = resp.RefreshToken
	}
	_ = saveYoutubeToken(tok)
	return tok.AccessToken, nil
}

func fetchYoutubeChannel(ctx context.Context, accessToken string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		youtubeAPIBase+"/channels?part=snippet&mine=true", nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var body struct {
		Items []struct {
			Snippet struct {
				Title string `json:"title"`
			} `json:"snippet"`
		} `json:"items"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&body); err != nil {
		return "", err
	}
	if len(body.Items) == 0 {
		return "", fmt.Errorf("nenhum canal na conta")
	}
	return body.Items[0].Snippet.Title, nil
}

// DisconnectYoutube apaga o token guardado (o acesso continua
// revogável na conta Google do usuário).
func (a *App) DisconnectYoutube() YoutubeStatus {
	_ = os.Remove(youtubeTokenPath())
	st := a.YoutubeStatus()
	a.emit("youtube:changed", st)
	return st
}

// YoutubeUploadRequest é o formulário de upload da aba Compilação.
type YoutubeUploadRequest struct {
	Path        string `json:"path"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Tags        string `json:"tags"`    // separadas por vírgula
	Privacy     string `json:"privacy"` // private|unlisted|public
	// ThumbnailPath: PNG gerado ao lado da compilação (v0.30.0);
	// "" = sem miniatura personalizada. Enviada via
	// thumbnails.set depois do vídeo, com degradação graciosa.
	ThumbnailPath string `json:"thumbnailPath"`
}

func normalizeYoutubeUpload(req YoutubeUploadRequest) (YoutubeUploadRequest, []string, error) {
	req.Title = strings.TrimSpace(req.Title)
	if req.Title == "" {
		return req, nil, fmt.Errorf("dê um título ao vídeo")
	}
	if len([]rune(req.Title)) > 100 {
		return req, nil, fmt.Errorf("título do YouTube tem no máximo 100 caracteres")
	}
	if len([]rune(req.Description)) > 5000 {
		return req, nil, fmt.Errorf("descrição do YouTube tem no máximo 5000 caracteres")
	}
	switch req.Privacy {
	case "private", "unlisted", "public":
	case "":
		req.Privacy = "private"
	default:
		return req, nil, fmt.Errorf("visibilidade inválida: %s", req.Privacy)
	}
	var tags []string
	for _, t := range strings.Split(req.Tags, ",") {
		if t = strings.TrimSpace(t); t != "" {
			tags = append(tags, t)
		}
	}
	return req, tags, nil
}

// YoutubeSuggestion é o pré-preenchimento do formulário de
// upload a partir dos dados reais da compilação (v0.30.0):
// título/descrição/tags editáveis + miniatura gerada. Sem
// sidecar (compilação antiga), devolve o básico e a miniatura
// ao lado do vídeo, se existir — nunca inventa placar/K-D.
type YoutubeSuggestion struct {
	Title            string `json:"title"`
	Description      string `json:"description"`
	Tags             string `json:"tags"`
	ThumbnailPath    string `json:"thumbnailPath"`
	ThumbnailPreview string `json:"thumbnailPreview"` // data URL jpeg ou ""
}

func (a *App) YoutubeSuggestion(videoPath string) YoutubeSuggestion {
	var facts compilationFacts
	thumbPath := ""
	if meta, ok := readCompilationMeta(videoPath); ok {
		facts = aggregateFacts(meta)
		if meta.Thumbnail != "" {
			candidate := filepath.Join(filepath.Dir(videoPath), meta.Thumbnail)
			if fileExists(candidate) {
				thumbPath = candidate
			}
		}
	}
	if thumbPath == "" && fileExists(thumbnailPathFor(videoPath)) {
		thumbPath = thumbnailPathFor(videoPath)
	}
	title, description, tags := suggestYoutubeTexts(facts)
	sug := YoutubeSuggestion{Title: title, Description: description, Tags: tags,
		ThumbnailPath: thumbPath}
	if thumbPath != "" {
		sug.ThumbnailPreview = thumbnailPreviewDataURL(thumbPath)
	}
	return sug
}

// StartYoutubeUpload enfileira o upload como job (Fila, progresso,
// cancelável) e devolve o job.
func (a *App) StartYoutubeUpload(req YoutubeUploadRequest) (Job, error) {
	req, tags, err := normalizeYoutubeUpload(req)
	if err != nil {
		return Job{}, err
	}
	if !fileExists(req.Path) {
		return Job{}, fmt.Errorf("vídeo não encontrado: %s", req.Path)
	}
	if _, ok := loadYoutubeToken(); !ok {
		return Job{}, fmt.Errorf("conecte a conta do YouTube antes de enviar")
	}
	job := &Job{
		ID:        fmt.Sprintf("job-%d-youtube", time.Now().UnixNano()),
		Title:     "YouTube · " + req.Title,
		Status:    "queued",
		CreatedAt: time.Now().Format(time.RFC3339),
		Logs:      []string{},
		BatchID:   fmt.Sprintf("youtube-%d", time.Now().UnixNano()),
		Index:     1, Total: 1,
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.mu.Lock()
	a.jobs = append([]*Job{job}, a.jobs...)
	a.cancel[job.ID] = cancel
	a.mu.Unlock()
	a.emit("job:changed", *job)
	go a.runYoutubeUpload(ctx, cancel, job, req, tags)
	return *job, nil
}

func (a *App) runYoutubeUpload(ctx context.Context, cancel context.CancelFunc, job *Job, req YoutubeUploadRequest, tags []string) {
	defer cancel()
	fail := func(err error) {
		if ctx.Err() != nil {
			job.Error = "Upload cancelado pelo usuário."
			a.setJobStatus(job, "cancelled", job.Progress)
		} else {
			job.Error = err.Error()
			a.jobLog(job, "Erro: "+job.Error)
			a.setJobStatus(job, "error", job.Progress)
		}
		a.writeJobLog(job)
	}
	a.setJobStatus(job, "preparing", 2)
	access, err := a.youtubeAccessToken(ctx)
	if err != nil {
		fail(err)
		return
	}
	a.jobLog(job, fmt.Sprintf("Enviando %s para o YouTube (%s)…", filepath.Base(req.Path), req.Privacy))
	if req.Privacy != "private" {
		a.jobLog(job, "Aviso: se o projeto do Google Cloud ainda não foi verificado/auditado, o YouTube pode manter o vídeo privado até a verificação.")
	}
	videoID, err := uploadYoutubeResumable(ctx, access, req, tags, func(pct int) {
		if pct != job.Progress {
			a.setJobStatus(job, "encoding", pct)
		}
	})
	if err != nil {
		fail(err)
		return
	}
	job.Output = "https://www.youtube.com/watch?v=" + videoID
	a.jobLog(job, "Upload concluído: "+job.Output+" (o YouTube ainda processa as qualidades por alguns minutos)")
	// Miniatura gerada (v0.30.0): enviada depois do vídeo; se a
	// API recusar (canal sem verificação para miniatura
	// personalizada, cota etc.), o upload continua valendo e o
	// log explica — degradação graciosa, nunca erro do job.
	if req.ThumbnailPath != "" {
		if !fileExists(req.ThumbnailPath) {
			a.jobLog(job, "Miniatura não encontrada ("+req.ThumbnailPath+"); vídeo enviado sem miniatura personalizada.")
		} else if err := uploadYoutubeThumbnail(ctx, access, videoID, req.ThumbnailPath); err != nil {
			a.jobLog(job, "YouTube recusou a miniatura personalizada ("+err.Error()+"); o vídeo está no ar sem ela — dá para aplicar o PNG manualmente no YouTube Studio.")
		} else {
			a.jobLog(job, "Miniatura personalizada aplicada: "+filepath.Base(req.ThumbnailPath))
		}
	}
	a.setJobStatus(job, "done", 100)
	a.writeJobLog(job)
	a.emit("youtube:uploaded", job.Output)
}

// uploadYoutubeResumable faz o upload resumível oficial: inicia a
// sessão, envia em chunks de 8 MiB honrando o Range do 308 e
// retoma do ponto confirmado em erro transitório.
func uploadYoutubeResumable(ctx context.Context, accessToken string, req YoutubeUploadRequest, tags []string, progress func(int)) (string, error) {
	f, err := os.Open(req.Path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return "", err
	}
	size := st.Size()
	if size == 0 {
		return "", fmt.Errorf("arquivo de vídeo vazio")
	}

	meta := map[string]any{
		"snippet": map[string]any{
			"title":       req.Title,
			"description": req.Description,
			"tags":        tags,
			"categoryId":  "20", // Gaming
		},
		"status": map[string]any{
			"privacyStatus":           req.Privacy,
			"selfDeclaredMadeForKids": false,
		},
	}
	metaJSON, _ := json.Marshal(meta)
	initReq, err := http.NewRequestWithContext(ctx, http.MethodPost,
		youtubeUploadURL+"?uploadType=resumable&part=snippet,status",
		strings.NewReader(string(metaJSON)))
	if err != nil {
		return "", err
	}
	initReq.Header.Set("Authorization", "Bearer "+accessToken)
	initReq.Header.Set("Content-Type", "application/json; charset=UTF-8")
	initReq.Header.Set("X-Upload-Content-Length", strconv.FormatInt(size, 10))
	initReq.Header.Set("X-Upload-Content-Type", "video/mp4")
	client := &http.Client{} // sem timeout total: vídeo longo em rede lenta
	resp, err := client.Do(initReq)
	if err != nil {
		return "", err
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		return "", fmt.Errorf("YouTube recusou iniciar o upload (HTTP %d): %s",
			resp.StatusCode, strings.TrimSpace(string(body)))
	}
	sessionURL := resp.Header.Get("Location")
	if sessionURL == "" {
		return "", fmt.Errorf("YouTube não devolveu a URL da sessão de upload")
	}

	const chunk = 8 << 20 // múltiplo de 256 KiB, como a API pede
	var offset int64
	failures := 0
	for offset < size {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		end := offset + chunk
		if end > size {
			end = size
		}
		buf := make([]byte, end-offset)
		if _, err := f.ReadAt(buf, offset); err != nil && err != io.EOF {
			return "", err
		}
		putReq, err := http.NewRequestWithContext(ctx, http.MethodPut, sessionURL,
			strings.NewReader(string(buf)))
		if err != nil {
			return "", err
		}
		putReq.Header.Set("Content-Length", strconv.FormatInt(end-offset, 10))
		putReq.Header.Set("Content-Range",
			fmt.Sprintf("bytes %d-%d/%d", offset, end-1, size))
		resp, err := client.Do(putReq)
		if err != nil {
			failures++
			if failures > 5 {
				return "", fmt.Errorf("upload interrompido pela rede: %w", err)
			}
			if !sleepCtx(ctx, time.Duration(failures)*2*time.Second) {
				return "", ctx.Err()
			}
			if confirmed, qerr := queryYoutubeOffset(ctx, client, sessionURL, size); qerr == nil {
				offset = confirmed
			}
			continue
		}
		respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		status := resp.StatusCode
		rangeHdr := resp.Header.Get("Range")
		resp.Body.Close()
		switch {
		case status == http.StatusOK || status == http.StatusCreated:
			var done struct {
				ID string `json:"id"`
			}
			if err := json.Unmarshal(respBody, &done); err != nil || done.ID == "" {
				return "", fmt.Errorf("upload terminou sem ID do vídeo na resposta")
			}
			progress(100)
			return done.ID, nil
		case status == 308: // Resume Incomplete
			failures = 0
			offset = parseYoutubeRange(rangeHdr, end)
			progress(int(offset * 100 / size))
		case status >= 500:
			failures++
			if failures > 5 {
				return "", fmt.Errorf("YouTube respondeu HTTP %d repetidamente no upload", status)
			}
			if !sleepCtx(ctx, time.Duration(failures)*2*time.Second) {
				return "", ctx.Err()
			}
			if confirmed, qerr := queryYoutubeOffset(ctx, client, sessionURL, size); qerr == nil {
				offset = confirmed
			}
		default:
			return "", fmt.Errorf("YouTube recusou o upload (HTTP %d): %s",
				status, strings.TrimSpace(string(respBody)))
		}
	}
	return "", fmt.Errorf("upload terminou sem confirmação do YouTube")
}

// parseYoutubeRange lê "bytes=0-12345" do 308 e devolve o próximo
// offset; sem Range válido, assume o chunk inteiro confirmado.
func parseYoutubeRange(hdr string, fallback int64) int64 {
	hdr = strings.TrimSpace(strings.TrimPrefix(hdr, "bytes="))
	parts := strings.Split(hdr, "-")
	if len(parts) != 2 {
		return fallback
	}
	end, err := strconv.ParseInt(strings.TrimSpace(parts[1]), 10, 64)
	if err != nil || end < 0 {
		return fallback
	}
	return end + 1
}

func queryYoutubeOffset(ctx context.Context, client *http.Client, sessionURL string, size int64) (int64, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, sessionURL, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Length", "0")
	req.Header.Set("Content-Range", fmt.Sprintf("bytes */%d", size))
	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode == 308 {
		return parseYoutubeRange(resp.Header.Get("Range"), 0), nil
	}
	return 0, fmt.Errorf("consulta de offset respondeu HTTP %d", resp.StatusCode)
}

func sleepCtx(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

// thumbnailUploadBytes lê a miniatura para envio: a API aceita
// PNG/JPEG até 2 MB — frame fotográfico em PNG pode passar
// disso, então acima do teto ele vira JPEG em memória (o PNG ao
// lado do vídeo continua intacto).
func thumbnailUploadBytes(path string) ([]byte, string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, "", err
	}
	if len(b) == 0 {
		return nil, "", fmt.Errorf("miniatura vazia")
	}
	const maxThumbBytes = 2_000_000
	if len(b) <= maxThumbBytes {
		ct := "image/png"
		if strings.HasSuffix(strings.ToLower(path), ".jpg") ||
			strings.HasSuffix(strings.ToLower(path), ".jpeg") {
			ct = "image/jpeg"
		}
		return b, ct, nil
	}
	img, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, "", fmt.Errorf("miniatura grande demais e ilegível para converter: %w", err)
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 88}); err != nil {
		return nil, "", err
	}
	if buf.Len() > maxThumbBytes {
		return nil, "", fmt.Errorf("miniatura continua acima de 2 MB mesmo em JPEG")
	}
	return buf.Bytes(), "image/jpeg", nil
}

// uploadYoutubeThumbnail aplica a miniatura via thumbnails.set
// (upload simples de mídia, mesmo escopo youtube.upload).
func uploadYoutubeThumbnail(ctx context.Context, accessToken, videoID, path string) error {
	data, contentType, err := thumbnailUploadBytes(path)
	if err != nil {
		return err
	}
	url := youtubeThumbnailURL + "?videoId=" + videoID + "&uploadType=media"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Content-Length", strconv.Itoa(len(data)))
	client := &http.Client{Timeout: 2 * time.Minute}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return nil
}
