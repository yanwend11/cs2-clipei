package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Synthetic-media tests for the final delivery: HLAE writes each take
// as video.mp4 (no sound) + audio.wav; the app must deliver clips
// with audio and ONE video with all clips and audio.

func requireFFmpeg(t *testing.T) {
	t.Helper()
	ff, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg not in PATH")
	}
	fp, err := exec.LookPath("ffprobe")
	if err != nil {
		t.Skip("ffprobe not in PATH")
	}
	t.Setenv("CS2CLIPEI_FFMPEG", ff)
	t.Setenv("CS2CLIPEI_FFPROBE", fp)
}

func genSilentVideo(t *testing.T, path string, seconds string) {
	t.Helper()
	cmd := exec.Command("ffmpeg", "-y", "-f", "lavfi", "-i",
		"testsrc=size=320x240:rate=30:duration="+seconds,
		"-c:v", "libx264", "-pix_fmt", "yuv420p", path)
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("gen video: %v\n%s", err, b)
	}
}

func genWav(t *testing.T, path string, seconds string) {
	t.Helper()
	cmd := exec.Command("ffmpeg", "-y", "-f", "lavfi", "-i",
		"sine=frequency=440:duration="+seconds, path)
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("gen wav: %v\n%s", err, b)
	}
}

func testApp(outputDir string) *App {
	a := &App{store: &store{settings: defaultSettings()}, cancel: map[string]context.CancelFunc{}}
	a.store.settings.OutputDir = outputDir
	a.store.settings.Width, a.store.settings.Height, a.store.settings.FPS = 320, 240, 30
	return a
}

// Mux: mute video.mp4 + shorter audio.wav -> one MP4 with AAC audio,
// duration kept at the video length (apad + -shortest).
func TestFinalizeClipMuxesAudio(t *testing.T) {
	requireFFmpeg(t)
	dir := t.TempDir()
	take := filepath.Join(dir, "take0001")
	if err := os.MkdirAll(take, 0o755); err != nil {
		t.Fatal(err)
	}
	genSilentVideo(t, filepath.Join(take, "video.mp4"), "2")
	genWav(t, filepath.Join(take, "audio.wav"), "1") // shorter than video

	a := testApp(dir)
	job := &Job{ID: "job-test-mux"}
	out := filepath.Join(dir, "clip.mp4")
	if err := a.finalizeClip(context.Background(), job, take, out, normalizeSettings(a.store.settings), ""); err != nil {
		t.Fatalf("finalizeClip: %v (logs: %s)", err, strings.Join(job.Logs, " | "))
	}
	info, err := probeMedia(context.Background(), out)
	if err != nil {
		t.Fatal(err)
	}
	if !info.hasVideo || !info.hasAudio {
		t.Errorf("output streams video=%v audio=%v, want both", info.hasVideo, info.hasAudio)
	}
	if info.duration < 1.7 || info.duration > 2.4 {
		t.Errorf("duration %.2fs, want ~2s (video length, audio padded)", info.duration)
	}
}

// No WAV at all: clip still gets an (silent) AAC track so it is never
// delivered mute and concat stream-copy stays uniform.
func TestFinalizeClipWithoutWavGetsSilentTrack(t *testing.T) {
	requireFFmpeg(t)
	dir := t.TempDir()
	take := filepath.Join(dir, "take0001")
	if err := os.MkdirAll(take, 0o755); err != nil {
		t.Fatal(err)
	}
	genSilentVideo(t, filepath.Join(take, "video.mp4"), "1")

	a := testApp(dir)
	job := &Job{ID: "job-test-silent"}
	out := filepath.Join(dir, "clip.mp4")
	if err := a.finalizeClip(context.Background(), job, take, out, normalizeSettings(a.store.settings), ""); err != nil {
		t.Fatalf("finalizeClip: %v", err)
	}
	info, err := probeMedia(context.Background(), out)
	if err != nil {
		t.Fatal(err)
	}
	if !info.hasAudio {
		t.Errorf("expected silent audio track, got none")
	}
}

// Concat: 3 muxed clips -> ONE video, duration ≈ sum, audio present,
// named cs2-clipei-<mapa>-<jogador>-<data>.mp4 in the output folder.
func TestConcatOutputsSingleVideoWithAudio(t *testing.T) {
	requireFFmpeg(t)
	dir := t.TempDir()
	a := testApp(dir)
	s := normalizeSettings(a.store.settings)

	var clips []string
	for i, secs := range []string{"1", "2", "1"} {
		take := filepath.Join(dir, "take", string(rune('a'+i)))
		if err := os.MkdirAll(take, 0o755); err != nil {
			t.Fatal(err)
		}
		genSilentVideo(t, filepath.Join(take, "video.mp4"), secs)
		genWav(t, filepath.Join(take, "audio.wav"), secs)
		out := filepath.Join(dir, "clip"+string(rune('1'+i))+".mp4")
		job := &Job{ID: "job-test-clip"}
		if err := a.finalizeClip(context.Background(), job, take, out, s, ""); err != nil {
			t.Fatalf("finalize clip %d: %v", i, err)
		}
		clips = append(clips, out)
	}

	job := &Job{ID: "job-test-concat"}
	out, err := a.concatOutputs(context.Background(), job, clips, "de_dust2", "jogador")
	if err != nil {
		t.Fatalf("concatOutputs: %v (logs: %s)", err, strings.Join(job.Logs, " | "))
	}
	if !strings.HasPrefix(filepath.Base(out), "cs2-clipei-de_dust2-jogador-") {
		t.Errorf("unexpected single-video name: %s", out)
	}
	info, err := probeMedia(context.Background(), out)
	if err != nil {
		t.Fatal(err)
	}
	if !info.hasVideo || !info.hasAudio {
		t.Errorf("single video streams video=%v audio=%v, want both", info.hasVideo, info.hasAudio)
	}
	if info.duration < 3.4 || info.duration > 4.6 {
		t.Errorf("duration %.2fs, want ~4s (1+2+1)", info.duration)
	}
	// Individual clips remain in the output folder.
	for _, c := range clips {
		if _, err := os.Stat(c); err != nil {
			t.Errorf("individual clip missing after concat: %s", c)
		}
	}
}

func TestMuxArgsShape(t *testing.T) {
	joined := strings.Join(muxArgs("video.mp4", "audio.wav", "out.mp4"), " ")
	for _, want := range []string{"-map 0:v:0", "-map 1:a:0", "-c:v copy", "aac", "apad", "-shortest"} {
		if !strings.Contains(joined, want) {
			t.Errorf("mux args missing %q: %s", want, joined)
		}
	}
	joined = strings.Join(muxArgs("video.mp4", "", "out.mp4"), " ")
	if !strings.Contains(joined, "anullsrc") {
		t.Errorf("mux without wav should add silent track: %s", joined)
	}
}
