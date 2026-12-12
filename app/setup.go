package main

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"time"
)

// Pinned third-party tools. Downloaded only on explicit user action in
// the UI, always from the official source, always hash-checked.
//
// HLAE: official advancedfx GitHub release. Upstream publishes GPG
// signatures (.asc) but no SHA-256; the hash below was computed from
// the file downloaded from the official release on 2026-12-10.
// FFmpeg: gyan.dev essentials build (the Windows build ffmpeg.org
// links to); hash matches the .sha256 published next to the archive,
// re-verified against a real download on 2026-12-10. The same file is
// mirrored on the author's GitHub (GyanD/codexffmpeg release 9.1) with
// an identical SHA-256 digest, verified via the GitHub API on
// 2026-12-11; the mirror is tried first because gyan.dev can be slow,
// with gyan.dev kept as fallback. The pinned hash is checked either
// way, so the source cannot change what gets installed.
type pinnedTool struct {
	Name    string
	Version string
	// URLs are tried in order across attempts (primary, fallback, ...).
	URLs   []string
	SHA256 string
	// exeRel is the executable path inside the extracted archive root.
	ExeRel string
	// stripPrefix removes this leading folder when extracting.
	StripPrefix string
}

var pinnedHLAE = pinnedTool{
	Name:    "HLAE",
	Version: "2.193.2",
	URLs:    []string{"https://github.com/advancedfx/advancedfx/releases/download/v2.193.2/hlae_2_193_2.zip"},
	SHA256:  "44eec643c4abbe2965b17a0b5e0a9afce5cb77f437b1907a5dd359c021e0dd86",
	ExeRel:  "HLAE.exe",
}

var pinnedFFmpeg = pinnedTool{
	Name:    "FFmpeg",
	Version: "9.1",
	URLs: []string{
		"https://github.com/GyanD/codexffmpeg/releases/download/9.1/ffmpeg-9.1-essentials_build.zip",
		"https://www.gyan.dev/ffmpeg/builds/packages/ffmpeg-9.1-essentials_build.zip",
	},
	SHA256:      "b9bbbb3acece000cbeec994f856649354e52c773807841e78908374b24d658fd",
	ExeRel:      filepath.Join("bin", "ffmpeg.exe"),
	StripPrefix: "ffmpeg-9.1-essentials_build/",
}

func hlaeExe() string  { return filepath.Join(toolsDir(), "hlae", pinnedHLAE.ExeRel) }
func hlaeHook() string { return filepath.Join(toolsDir(), "hlae", "x64", "AfxHookSource2.dll") }

// CS2CLIPEI_FFMPEG/CS2CLIPEI_FFPROBE: override avançado documentado
// no LEIA-ME; só é honrado se apontar para um arquivo existente.
// Quem controla o ambiente do processo já controla a sessão do
// usuário, mas o override nunca deve apontar para algo inexistente
// e furar silenciosamente o caminho hash-conferido do setup.
func ffmpegExe() string {
	if v := os.Getenv("CS2CLIPEI_FFMPEG"); v != "" && fileExists(v) {
		return v
	}
	return filepath.Join(toolsDir(), "ffmpeg", pinnedFFmpeg.ExeRel)
}

// ffprobeExe sits next to ffmpeg.exe in the gyan.dev essentials build;
// used to validate muxed/concatenated outputs (duration + audio stream).
func ffprobeExe() string {
	if v := os.Getenv("CS2CLIPEI_FFPROBE"); v != "" && fileExists(v) {
		return v
	}
	name := "ffprobe"
	if strings.HasSuffix(strings.ToLower(ffmpegExe()), ".exe") {
		name = "ffprobe.exe"
	}
	return filepath.Join(filepath.Dir(ffmpegExe()), name)
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

func (a *App) setupStatus() SetupStatus {
	st := SetupStatus{DataDir: dataDir(), ToolsDir: toolsDir()}
	cs2 := a.store.settings.CS2Path
	if cs2 == "" || !fileExists(cs2) {
		cs2 = detectCS2()
	}
	st.CS2 = ToolStatus{Name: "Counter-Strike 2", Installed: cs2 != "" && fileExists(cs2), Path: cs2}
	if !st.CS2.Installed {
		st.CS2.Detail = "Não encontrado via Steam. Instale o CS2 ou informe o caminho nas configurações."
	}
	st.HLAE = ToolStatus{Name: "HLAE", Version: pinnedHLAE.Version, Path: hlaeExe(),
		Installed: fileExists(hlaeExe()) && fileExists(hlaeHook())}
	if !st.HLAE.Installed {
		st.HLAE.Detail = "Baixa do GitHub oficial do advancedfx, com hash conferido."
	}
	st.FFmpeg = ToolStatus{Name: "FFmpeg", Version: pinnedFFmpeg.Version, Path: ffmpegExe(),
		Installed: fileExists(ffmpegExe())}
	if !st.FFmpeg.Installed {
		st.FFmpeg.Detail = "Baixa do espelho oficial no GitHub (GyanD) ou do gyan.dev, com hash conferido."
	}
	st.MirvPov = mirvPovStatus()
	st.Reshade = reshadeStatus()
	return st
}

// installTools downloads and extracts HLAE and FFmpeg into the app's own
// tools folder (no admin). Progress is reported via log callback and,
// during downloads, via progress callback (may be nil).
func installTools(logf func(string), progress func(DownloadProgress), withMirvPov, withReshade bool) error {
	for _, t := range []pinnedTool{pinnedHLAE, pinnedFFmpeg} {
		dest := filepath.Join(toolsDir(), strings.ToLower(t.Name))
		if fileExists(filepath.Join(dest, t.ExeRel)) {
			logf(fmt.Sprintf("%s %s já instalado.", t.Name, t.Version))
			continue
		}
		logf(fmt.Sprintf("Baixando %s %s …", t.Name, t.Version))
		if err := downloadAndExtract(t, dest, logf, progress); err != nil {
			return fmt.Errorf("%s: %w", t.Name, err)
		}
		logf(fmt.Sprintf("%s %s instalado em %s", t.Name, t.Version, dest))
	}
	if err := ensureHlaeFFmpeg(); err != nil {
		logf("Aviso: não consegui copiar o FFmpeg para a pasta do HLAE: " + err.Error())
	}
	// mirv_pov experimental: só baixa (DLL AGPL do fork, pasta
	// separada) quando a opção está ligada nas Configurações.
	if withMirvPov {
		if err := installMirvPov(logf, progress); err != nil {
			return err
		}
	}
	// ReShade experimental: idem, só com a opção ligada
	// (pasta separada tools/reshade, hashes pinados).
	if withReshade {
		if err := installReshade(logf, progress); err != nil {
			return err
		}
	}
	return nil
}

// hlaeFFmpegExe is where HLAE's mirv_streams FFmpeg presets look for
// ffmpeg.exe: <hlae>/ffmpeg/bin (advancedfx wiki Source2:mirv_streams:
// "You have installed/extracted it correctly if ffmpeg.exe exists in
// the ffmpeg\bin folder"). Without it the preset fails inside CS2
// (AFXERROR: Failed writing image) and recording produces NO file,
// while the demo still plays through the clips.
func hlaeFFmpegExe() string {
	return filepath.Join(toolsDir(), "hlae", "ffmpeg", "bin", "ffmpeg.exe")
}

// ensureHlaeFFmpeg copies our pinned FFmpeg into the HLAE folder.
// It must run before every render, not only at tool-install time:
// tools installed by an older app version (or a cleaned HLAE folder)
// would otherwise leave the preset without an encoder and every clip
// would silently produce nothing.
func ensureHlaeFFmpeg() error {
	return ensureFFmpegIn(filepath.Join(toolsDir(), "hlae"))
}

// ensureFFmpegIn copies our pinned FFmpeg into <hlaeDir>/ffmpeg/bin,
// where HLAE's mirv_streams presets look for it. Used for both the
// official HLAE folder and the separate mirv_pov folder.
func ensureFFmpegIn(hlaeDir string) error {
	src, dst := ffmpegExe(), filepath.Join(hlaeDir, "ffmpeg", "bin", "ffmpeg.exe")
	// A same-size copy is trusted; a truncated/partial copy from an
	// interrupted earlier run must not silently break every preset.
	if ds, err := os.Stat(dst); err == nil {
		if ss, err := os.Stat(src); err == nil && ds.Size() == ss.Size() && ds.Size() > 0 {
			return nil
		}
	}
	if !fileExists(src) {
		return fmt.Errorf("FFmpeg não encontrado em %s; rode o setup", src)
	}
	return copyFile(src, dst)
}

// Download tuning. The inactivity timeout (not a total timeout) is what
// catches a stalled connection: a slow but moving download may take as
// long as it needs. Vars (not consts) so tests can shrink them.
var (
	downloadMaxAttempts       = 3
	downloadInactivityTimeout = 30 * time.Second
	downloadRetryBackoff      = 2 * time.Second
)

// Tetos de tamanho (auditoria 2026-12-11, achado 1): generosos para
// o uso real (FFmpeg zip ~114 MB, demo ~250 MB), mas um arquivo
// malicioso/gigante não enche o disco. Vars para testes encolherem.
var (
	maxToolArchiveBytes    int64 = 512 << 20 // zip de ferramenta baixado
	maxExtractEntryBytes   int64 = 1 << 30   // por entrada do zip
	maxExtractTotalBytes   int64 = 2 << 30   // soma das entradas
	maxDemoBytes           int64 = 2 << 30   // demo descompactada
	maxFaceitDownloadBytes int64 = 2 << 30   // URL assinada baixada
)

// copyLimited copia no máximo max bytes; exceder é erro claro, não
// truncamento silencioso.
func copyLimited(dst io.Writer, src io.Reader, max int64, what string) (int64, error) {
	n, err := io.Copy(dst, io.LimitReader(src, max+1))
	if err != nil {
		return n, err
	}
	if n > max {
		return n, fmt.Errorf("%s excede o limite de %d MB; arquivo descartado", what, max>>20)
	}
	return n, nil
}

// downloadAndExtract downloads the pinned archive (retrying across the
// tool's URLs), verifies the SHA-256, and only then extracts. A partial
// or corrupt download is discarded and never installed.
func downloadAndExtract(t pinnedTool, dest string, logf func(string), progress func(DownloadProgress)) error {
	return downloadAndExtractMode(t, dest, logf, progress, false)
}

// downloadAndExtractOverlay is downloadAndExtract extracting OVER an
// existing folder without deleting its other files (the mirv_pov DLL
// zip goes over the official HLAE copy in tools/hlae-pov/x64, whose
// other files must survive). Hash is still verified before extract.
func downloadAndExtractOverlay(t pinnedTool, dest string, logf func(string), progress func(DownloadProgress)) error {
	return downloadAndExtractMode(t, dest, logf, progress, true)
}

func downloadAndExtractMode(t pinnedTool, dest string, logf func(string), progress func(DownloadProgress), overlay bool) error {
	var lastErr error
	for attempt := 1; attempt <= downloadMaxAttempts; attempt++ {
		url := t.URLs[(attempt-1)%len(t.URLs)]
		if attempt > 1 {
			logf(fmt.Sprintf("Tentativa %d de %d para o %s: %s", attempt, downloadMaxAttempts, t.Name, url))
			time.Sleep(downloadRetryBackoff)
		}
		err := downloadOnce(t, url, dest, attempt, logf, progress, overlay)
		if err == nil {
			return nil
		}
		lastErr = err
		logf(fmt.Sprintf("Download do %s falhou (tentativa %d/%d): %v", t.Name, attempt, downloadMaxAttempts, err))
	}
	return fmt.Errorf("não consegui baixar depois de %d tentativas: %w", downloadMaxAttempts, lastErr)
}

// downloadPinnedBytes baixa o arquivo pinado (retry entre URLs,
// watchdog de inatividade, teto de tamanho e SHA-256 conferido) e
// devolve os bytes. Para arquivos que não são um zip instalável
// direto (instalador do ReShade, zip do addon), quem chama extrai
// o que precisa dos bytes já conferidos.
func downloadPinnedBytes(t pinnedTool, logf func(string), progress func(DownloadProgress)) ([]byte, error) {
	var lastErr error
	for attempt := 1; attempt <= downloadMaxAttempts; attempt++ {
		url := t.URLs[(attempt-1)%len(t.URLs)]
		if attempt > 1 {
			logf(fmt.Sprintf("Tentativa %d de %d para o %s: %s", attempt, downloadMaxAttempts, t.Name, url))
			time.Sleep(downloadRetryBackoff)
		}
		tmpPath, err := downloadOnceToTemp(t, url, attempt, logf, progress)
		if err == nil {
			b, rerr := os.ReadFile(tmpPath)
			_ = os.Remove(tmpPath)
			if rerr == nil {
				return b, nil
			}
			err = rerr
		}
		lastErr = err
		logf(fmt.Sprintf("Download do %s falhou (tentativa %d/%d): %v", t.Name, attempt, downloadMaxAttempts, err))
	}
	return nil, fmt.Errorf("não consegui baixar depois de %d tentativas: %w", downloadMaxAttempts, lastErr)
}

// downloadOnceToTemp baixa uma tentativa para um arquivo temporário
// e confere o SHA-256 pinado antes de devolver o caminho (quem
// chama apaga). Hash errado = arquivo descartado, nunca instalado.
func downloadOnceToTemp(t pinnedTool, url string, attempt int, logf func(string), progress func(DownloadProgress)) (string, error) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	transport := &http.Transport{
		ResponseHeaderTimeout: 30 * time.Second,
		TLSHandshakeTimeout:   15 * time.Second,
	}
	client := &http.Client{Transport: transport} // no total timeout: inactivity watchdog below
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download retornou HTTP %d", resp.StatusCode)
	}
	tmp, err := os.CreateTemp("", "cs2clipei-*.zip")
	if err != nil {
		return "", err
	}
	pr := &progressReader{
		r: resp.Body, tool: t.Name, total: resp.ContentLength,
		attempt: attempt, maxAttempts: downloadMaxAttempts, emit: progress,
	}
	pr.lastActivity.Store(time.Now().UnixNano())
	stopWatchdog := make(chan struct{})
	defer close(stopWatchdog)
	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-stopWatchdog:
				return
			case now := <-ticker.C:
				if now.Sub(time.Unix(0, pr.lastActivity.Load())) > downloadInactivityTimeout {
					cancel()
					return
				}
			}
		}
	}()
	h := sha256.New()
	_, copyErr := copyLimited(io.MultiWriter(tmp, h), pr, maxToolArchiveBytes, "download da ferramenta")
	if cerr := tmp.Close(); copyErr == nil {
		copyErr = cerr
	}
	pr.emitFinal()
	if copyErr != nil {
		_ = os.Remove(tmp.Name())
		if ctx.Err() != nil {
			return "", fmt.Errorf("conexão ficou %s sem enviar dados (timeout de inatividade)", downloadInactivityTimeout)
		}
		return "", copyErr
	}
	got := hex.EncodeToString(h.Sum(nil))
	if !strings.EqualFold(got, t.SHA256) {
		_ = os.Remove(tmp.Name())
		return "", fmt.Errorf("SHA-256 não confere (esperado %s, obtido %s); download descartado", t.SHA256, got)
	}
	logf(fmt.Sprintf("Hash SHA-256 do %s conferido.", t.Name))
	return tmp.Name(), nil
}

func downloadOnce(t pinnedTool, url, dest string, attempt int, logf func(string), progress func(DownloadProgress), overlay bool) error {
	tmpPath, err := downloadOnceToTemp(t, url, attempt, logf, progress)
	if err != nil {
		return err
	}
	defer os.Remove(tmpPath)
	// Extract to a staging folder first, so a failed extraction never
	// leaves a half-installed tool behind. Normal mode swaps the
	// whole folder in; overlay mode copies the staged files over the
	// existing folder (mirv_pov DLL + licenses over the HLAE copy),
	// preserving everything else already there.
	staging := dest + ".tmp"
	_ = os.RemoveAll(staging)
	if err := extractZip(tmpPath, staging, t.StripPrefix); err != nil {
		_ = os.RemoveAll(staging)
		return err
	}
	if !fileExists(filepath.Join(staging, t.ExeRel)) {
		_ = os.RemoveAll(staging)
		return fmt.Errorf("arquivo baixado não contém %s", t.ExeRel)
	}
	if !overlay {
		_ = os.RemoveAll(dest)
		return os.Rename(staging, dest)
	}
	defer os.RemoveAll(staging)
	return copyTree(staging, dest)
}

// progressReader counts downloaded bytes, tracks activity for the
// inactivity watchdog, and emits throttled progress events with speed.
type progressReader struct {
	r            io.Reader
	tool         string
	total        int64
	attempt      int
	maxAttempts  int
	emit         func(DownloadProgress)
	downloaded   int64
	lastActivity atomic.Int64
	started      time.Time
	lastEmit     time.Time
	lastBytes    int64
	speed        float64 // bytes/s, exponentially smoothed
}

func (pr *progressReader) Read(p []byte) (int, error) {
	n, err := pr.r.Read(p)
	if n > 0 {
		now := time.Now()
		if pr.started.IsZero() {
			pr.started = now
			pr.lastEmit = now
		}
		pr.downloaded += int64(n)
		pr.lastActivity.Store(now.UnixNano())
		if pr.emit != nil && now.Sub(pr.lastEmit) >= 250*time.Millisecond {
			if dt := now.Sub(pr.lastEmit).Seconds(); dt > 0 {
				inst := float64(pr.downloaded-pr.lastBytes) / dt
				if pr.speed == 0 {
					pr.speed = inst
				} else {
					pr.speed = 0.7*pr.speed + 0.3*inst
				}
			}
			pr.lastEmit = now
			pr.lastBytes = pr.downloaded
			pr.send()
		}
	}
	return n, err
}

func (pr *progressReader) send() {
	if pr.emit == nil {
		return
	}
	pct := 0.0
	if pr.total > 0 {
		pct = float64(pr.downloaded) / float64(pr.total) * 100
	}
	pr.emit(DownloadProgress{
		Tool: pr.tool, Downloaded: pr.downloaded, Total: pr.total,
		Percent: pct, BytesPerSecond: pr.speed,
		Attempt: pr.attempt, MaxAttempts: pr.maxAttempts,
	})
}

func (pr *progressReader) emitFinal() { pr.send() }

func extractZip(zipPath, dest, stripPrefix string) error {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer r.Close()
	cleanDest := filepath.Clean(dest)
	var extractedTotal int64
	for _, f := range r.File {
		name := f.Name
		if stripPrefix != "" {
			if !strings.HasPrefix(name, stripPrefix) {
				continue
			}
			name = strings.TrimPrefix(name, stripPrefix)
		}
		if name == "" {
			continue
		}
		target := filepath.Join(cleanDest, filepath.FromSlash(name))
		if target != cleanDest && !strings.HasPrefix(target, cleanDest+string(os.PathSeparator)) {
			return fmt.Errorf("arquivo fora do destino no zip: %s", f.Name)
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
		if err != nil {
			rc.Close()
			return err
		}
		n, err := copyLimited(out, rc, maxExtractEntryBytes, "entrada do zip "+f.Name)
		rc.Close()
		if cerr := out.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return err
		}
		extractedTotal += n
		if extractedTotal > maxExtractTotalBytes {
			return fmt.Errorf("zip extraído excede o limite de %d MB; instalação descartada", maxExtractTotalBytes>>20)
		}
	}
	return nil
}

func copyFile(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}

// parseLibraryFolders extracts library paths from Steam's
// libraryfolders.vdf content.
func parseLibraryFolders(vdf string) []string {
	re := regexp.MustCompile(`"path"\s+"([^"]+)"`)
	var out []string
	for _, m := range re.FindAllStringSubmatch(vdf, -1) {
		out = append(out, strings.ReplaceAll(m[1], `\\`, `\`))
	}
	return out
}

// copyTree copies every file under src over dest, creating folders
// as needed and overwriting same-named files; other files in dest
// are left untouched.
func copyTree(src, dest string) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dest, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		return copyFile(path, target)
	})
}
