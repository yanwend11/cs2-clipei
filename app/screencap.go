package main

// Captura automática da gravação (v0.23.0): com o toggle ligado
// em Configurações → Sobre, o app grava a tela durante a sessão
// de render (CS2 abrindo via HLAE e gravando os clips sozinho) e
// gera, numa pasta de capturas local, o vídeo acelerado em
// timelapse + uma cópia do clip final — a cena "clica → CS2 grava
// sozinho → clip pronto" do vídeo de apresentação.
//
// Privacidade/controle: desligado por padrão, aviso claro na UI,
// nada sai do PC sozinho e os arquivos ficam só na pasta local.
// Falha na captura de tela NUNCA derruba a renderização: vira
// aviso no job.log e o render segue igual.
//
// Performance: gdigrab a 15 fps com largura máxima de 1280px e
// x264 veryfast — custo de CPU modesto e constante, pensado para
// não disputar com a gravação frame a frame do HLAE (que é quem
// manda no ritmo da sessão). Sem áudio.

import (
	"context"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const (
	screenCaptureFPS      = 15
	screenCaptureMaxWidth = 1280
	// Duração alvo do timelapse; o fator se adapta à sessão.
	timelapseTargetSec = 12.0
	timelapseMinFactor = 4
	timelapseMaxFactor = 16
)

// screenCaptureArgs monta o FFmpeg que grava a tela (Windows,
// gdigrab). MP4 fragmentado: se o processo for morto no meio, o
// arquivo continua legível até o último fragmento.
func screenCaptureArgs(output string) []string {
	return []string{
		"-y",
		"-f", "gdigrab",
		"-framerate", fmt.Sprint(screenCaptureFPS),
		"-draw_mouse", "1",
		"-i", "desktop",
		"-vf", fmt.Sprintf("scale=min(%d\\,iw):-2", screenCaptureMaxWidth),
		"-an",
		"-c:v", "libx264",
		"-preset", "veryfast",
		"-crf", "23",
		"-pix_fmt", "yuv420p",
		"-movflags", "frag_keyframe+empty_moov+default_base_moof",
		output,
	}
}

// timelapseFactor escolhe a aceleração para a sessão caber em
// ~12s, limitada a 4–16x (sessão curta não vira piscada, sessão
// longa não vira vídeo de um minuto).
func timelapseFactor(durationSec float64) int {
	if durationSec <= 0 {
		return timelapseMinFactor
	}
	f := int(math.Round(durationSec / timelapseTargetSec))
	if f < timelapseMinFactor {
		f = timelapseMinFactor
	}
	if f > timelapseMaxFactor {
		f = timelapseMaxFactor
	}
	return f
}

// timelapseArgs acelera a gravação e carimba "Nx" no canto
// superior direito quando há fonte do sistema (sem fonte, sai
// sem carimbo — nunca falha por isso).
func timelapseArgs(input, output string, factor int, fontPath string) []string {
	vf := fmt.Sprintf("setpts=PTS/%d,fps=30", factor)
	if fontPath != "" {
		vf += fmt.Sprintf(",drawtext=fontfile='%s':text='%dx':expansion=none:fontsize=36:fontcolor=white:borderw=2:bordercolor=0x12141a:x=w-text_w-24:y=20",
			filterPathEscape(fontPath), factor)
	}
	return []string{
		"-y", "-i", input,
		"-vf", vf,
		"-an",
		"-c:v", "libx264",
		"-preset", "veryfast",
		"-crf", "20",
		"-pix_fmt", "yuv420p",
		"-movflags", "+faststart",
		output,
	}
}

type screenCapture struct {
	dir     string // pasta de capturas desta sessão
	rawPath string // vídeo bruto da tela
	cmd     *exec.Cmd
	stdin   io.WriteCloser
	done    chan error
	out     *strings.Builder
	started time.Time
	stopped bool
}

// startScreenCapture cria a pasta de capturas na pasta de saída e
// começa a gravar a tela. Erro aqui é só aviso para quem chama.
func startScreenCapture(outputDir string) (*screenCapture, error) {
	if runtime.GOOS != "windows" {
		return nil, fmt.Errorf("captura de tela só no Windows (gdigrab)")
	}
	base := outputDir
	if strings.TrimSpace(base) == "" {
		base = defaultOutputDir()
	}
	dir := filepath.Join(base, "capturas-video-"+time.Now().Format("20060102-150405"))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("criar pasta de capturas: %w", err)
	}
	sc := &screenCapture{
		dir:     dir,
		rawPath: filepath.Join(dir, "07-gravacao-tela.mp4"),
		out:     &strings.Builder{},
		started: time.Now(),
	}
	cmd := exec.Command(ffmpegExe(), screenCaptureArgs(sc.rawPath)...)
	hideWindow(cmd)
	cmd.Stdout = sc.out
	cmd.Stderr = sc.out
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("captura de tela: %w", err)
	}
	sc.stdin = stdin
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("captura de tela não iniciou: %w", err)
	}
	sc.cmd = cmd
	sc.done = make(chan error, 1)
	go func() { sc.done <- cmd.Wait() }()
	return sc, nil
}

// stop encerra a gravação pedindo "q" ao FFmpeg (fecha o MP4
// direito); se não responder em 10s, mata — o MP4 fragmentado
// continua legível. Idempotente.
func (sc *screenCapture) stop() {
	if sc == nil || sc.stopped {
		return
	}
	sc.stopped = true
	_, _ = io.WriteString(sc.stdin, "q")
	_ = sc.stdin.Close()
	select {
	case <-sc.done:
	case <-time.After(10 * time.Second):
		_ = sc.cmd.Process.Kill()
		<-sc.done
	}
}

// finish gera o timelapse e copia o clip final para a pasta de
// capturas. Devolve linhas para o job.log; erro vira aviso, nunca
// derruba o render.
func (a *App) finishScreenCapture(ctx context.Context, job *Job, sc *screenCapture, clipPath string) {
	sc.stop()
	info, err := probeMedia(ctx, sc.rawPath)
	if err != nil || !info.hasVideo || info.duration <= 0 {
		a.jobLog(job, "Captura de tela: gravação não gerou vídeo válido ("+sc.rawPath+"). Saída do FFmpeg (fim):\n"+tailLines(sc.out.String(), 10))
		return
	}
	factor := timelapseFactor(info.duration)
	timelapsePath := filepath.Join(sc.dir, fmt.Sprintf("08-gravacao-timelapse-%dx.mp4", factor))
	args := timelapseArgs(sc.rawPath, timelapsePath, factor, findEditFont())
	if err := a.runFFmpeg(ctx, job, "Timelapse da captura de tela", args); err != nil {
		a.jobLog(job, "Captura de tela: timelapse falhou ("+err.Error()+"); o vídeo bruto ficou em "+sc.rawPath)
		return
	}
	a.jobLog(job, fmt.Sprintf("Captura de tela pronta: sessão de %.0fs gravada em %s e timelapse %dx (~%.0fs) em %s.",
		info.duration, sc.rawPath, factor, info.duration/float64(factor), timelapsePath))
	if clipPath == "" {
		a.jobLog(job, "Captura de tela: nenhum clip finalizou nesta sessão, então não há clip para copiar para a pasta de capturas.")
		return
	}
	dest := filepath.Join(sc.dir, "09-clip-final.mp4")
	if err := copyFile(clipPath, dest); err != nil {
		a.jobLog(job, "Captura de tela: não consegui copiar o clip final para a pasta de capturas ("+err.Error()+"); ele continua em "+clipPath)
		return
	}
	a.jobLog(job, "Captura de tela: clip final copiado para "+dest+" — pasta pronta para montar a cena (timelapse + clip): "+sc.dir)
}
