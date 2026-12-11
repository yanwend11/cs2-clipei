package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestScreenCaptureArgs(t *testing.T) {
	args := screenCaptureArgs(`C:\saida\07-gravacao-tela.mp4`)
	joined := strings.Join(args, " ")
	for _, want := range []string{
		"-f gdigrab", "-framerate 15", "-i desktop", "-an",
		"scale=min(1280\\,iw):-2", "libx264", "frag_keyframe",
		`C:\saida\07-gravacao-tela.mp4`,
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("screenCaptureArgs sem %q: %s", want, joined)
		}
	}
	if args[len(args)-1] != `C:\saida\07-gravacao-tela.mp4` {
		t.Errorf("saída deve ser o último argumento: %v", args)
	}
}

func TestTimelapseFactor(t *testing.T) {
	cases := []struct {
		duration float64
		want     int
	}{
		{0, 4}, {-5, 4}, {30, 4}, {48, 4}, {60, 5}, {96, 8},
		{120, 10}, {180, 15}, {192, 16}, {600, 16},
	}
	for _, c := range cases {
		if got := timelapseFactor(c.duration); got != c.want {
			t.Errorf("timelapseFactor(%.0f) = %d, esperado %d", c.duration, got, c.want)
		}
		// Duração resultante perto do alvo quando o fator não satura.
		if c.duration >= 48 && c.duration <= 192 {
			out := c.duration / float64(timelapseFactor(c.duration))
			if out < 9 || out > 15 {
				t.Errorf("timelapse de %.0fs sai com %.1fs, fora de 9–15s", c.duration, out)
			}
		}
	}
}

func TestTimelapseArgs(t *testing.T) {
	comFonte := strings.Join(timelapseArgs("in.mp4", "out.mp4", 8, `C:\Windows\Fonts\arialbd.ttf`), " ")
	for _, want := range []string{"setpts=PTS/8", "fps=30", "drawtext=", "text='8x'", "+faststart", "out.mp4"} {
		if !strings.Contains(comFonte, want) {
			t.Errorf("timelapseArgs com fonte sem %q: %s", want, comFonte)
		}
	}
	semFonte := strings.Join(timelapseArgs("in.mp4", "out.mp4", 16, ""), " ")
	if strings.Contains(semFonte, "drawtext") {
		t.Errorf("sem fonte não deve ter drawtext: %s", semFonte)
	}
	if !strings.Contains(semFonte, "setpts=PTS/16") {
		t.Errorf("timelapseArgs sem fonte errado: %s", semFonte)
	}
}

func TestCopyFile(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "clip.mp4")
	dst := filepath.Join(dir, "09-clip-final.mp4")
	if err := os.WriteFile(src, []byte("video"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := copyFile(src, dst); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(dst)
	if err != nil || string(data) != "video" {
		t.Errorf("cópia errada: %q, %v", data, err)
	}
	if err := copyFile(filepath.Join(dir, "nada.mp4"), dst); err == nil {
		t.Errorf("origem inexistente deve dar erro")
	}
}

// Desligado por padrão: settings antigas (sem o campo) e o
// normalize não ligam a captura sozinhos.
func TestRecordScreenCaptureDefaultOff(t *testing.T) {
	if normalizeSettings(Settings{}).RecordScreenCapture {
		t.Error("captura de tela deve ser desligada por padrão")
	}
}
