package main

// Testes v0.33.0: ordem pela música, flash na kill com
// intensidade e speed ramp removido (sempre desligado).

import (
	"strings"
	"testing"
)

func TestOrdemPelaMusicaDropRespiroEFechamento(t *testing.T) {
	// Música 60s: calma no começo, drop aos 30s, energia alta
	// depois, respiro perto dos 50s.
	peaks := make([]float64, 160)
	for i := range peaks {
		sec := float64(i) / 160 * 60
		switch {
		case sec < 28:
			peaks[i] = 0.25
		case sec < 48:
			peaks[i] = 0.95
		default:
			peaks[i] = 0.3
		}
	}
	info := BeatInfo{BPM: 143, DropAt: 30, Duration: 60, Peaks: peaks}
	durations := []float64{10, 10, 10, 10, 10, 10}
	weights := []float64{1, 5, 2, 1.5, 3, 1} // clip 1 = melhor jogada
	perm, reasons, _ := orderByMusic(durations, weights, info)

	// Melhor jogada (índice 1) no slot do drop (30-40s = slot 3).
	if perm[3] != 1 || reasons[3] != "no drop" {
		t.Errorf("drop: perm=%v reasons=%v", perm, reasons)
	}
	// Permutação completa, sem repetir nem perder clip.
	seen := map[int]bool{}
	for _, idx := range perm {
		if seen[idx] {
			t.Fatalf("clip repetido na ordem: %v", perm)
		}
		seen[idx] = true
	}
	if len(seen) != len(durations) {
		t.Fatalf("ordem perdeu clip: %v", perm)
	}
	// Abertura não é o clip mais fraco; motivos legíveis.
	if weights[perm[0]] <= 1 {
		t.Errorf("abertura fraca demais: perm=%v", perm)
	}
	if reasons[0] != "abertura" || reasons[len(reasons)-1] != "fechamento" {
		t.Errorf("motivos: %v", reasons)
	}
	// Determinística: prévia e compilação veem a mesma ordem.
	perm2, _, _ := orderByMusic(durations, weights, info)
	for i := range perm {
		if perm[i] != perm2[i] {
			t.Fatalf("ordem não determinística: %v vs %v", perm, perm2)
		}
	}
}

func TestOrdemPelaMusicaSemEnergiaMantemManual(t *testing.T) {
	perm, _, _ := orderByMusic([]float64{8, 8, 8, 8}, []float64{4, 1, 3, 2}, BeatInfo{})
	for i, idx := range perm {
		if idx != i {
			t.Fatalf("sem peaks deveria manter a ordem manual: %v", perm)
		}
	}
	perm, _, _ = orderByMusic([]float64{8, 8}, []float64{1, 5},
		BeatInfo{Duration: 30, Peaks: []float64{0.2, 0.9}})
	if perm[0] != 0 || perm[1] != 1 {
		t.Fatalf("menos de 3 clips mantém a ordem: %v", perm)
	}
}

func TestFlashNaKillIntensidadeEDesligado(t *testing.T) {
	s := defaultSettings()
	plan := compilationPlan{
		Clips: []string{"a.mp4"}, Durations: []float64{10},
		HasAudio: []bool{true}, Anchors: []float64{5},
	}
	for _, tc := range []struct {
		flash string
		want  string
	}{
		{"suave", "0.080*"},
		{"padrao", "0.160*"},
		{"forte", "0.280*"},
	} {
		req := normalizeCompilation(CompilationRequest{KillFlash: tc.flash}, s)
		f := compilationFilterComplex(req, s, plan)
		if !strings.Contains(f, "[vflash]") || !strings.Contains(f, tc.want) ||
			!strings.Contains(f, "abs(t-") {
			t.Errorf("flash %s: filtro sem envelope esperado: %s", tc.flash, f)
		}
	}
	req := normalizeCompilation(CompilationRequest{KillFlash: "desligado"}, s)
	if f := compilationFilterComplex(req, s, plan); strings.Contains(f, "[vflash]") {
		t.Errorf("flash desligado não deveria entrar no grafo: %s", f)
	}
	// Inválido/ausente cai no padrão perceptível.
	if got := normalizeCompilation(CompilationRequest{}, s).KillFlash; got != "padrao" {
		t.Errorf("flash padrão = %q, esperado padrao", got)
	}
}

func TestSpeedRampRemovidoSempreDesligado(t *testing.T) {
	s := defaultSettings()
	if s.CompSpeedRamp != "desligado" {
		t.Errorf("default CompSpeedRamp = %q", s.CompSpeedRamp)
	}
	// Settings antigos com ligado são forçados a desligado.
	if got := normalizeSettings(Settings{CompSpeedRamp: "ligado"}).CompSpeedRamp; got != "desligado" {
		t.Errorf("migração speed ramp = %q", got)
	}
	if got := normalizeCompilation(CompilationRequest{SpeedRamp: "ligado"}, s).SpeedRamp; got != "desligado" {
		t.Errorf("pedido speed ramp = %q", got)
	}
	// Ordem: padrão minha, inválido cai em minha.
	if got := normalizeCompilation(CompilationRequest{}, s).OrderMode; got != "minha" {
		t.Errorf("orderMode padrão = %q", got)
	}
	if got := normalizeCompilation(CompilationRequest{OrderMode: "musica"}, s).OrderMode; got != "musica" {
		t.Errorf("orderMode musica = %q", got)
	}
}

func TestWaveformPeaksNormalizados(t *testing.T) {
	samples := make([]float32, 22050*10)
	for i := range samples {
		if i > len(samples)/2 {
			samples[i] = 0.8
		} else {
			samples[i] = 0.1
		}
	}
	peaks := waveformPeaks(samples, 160)
	if len(peaks) != 160 {
		t.Fatalf("peaks = %d bins", len(peaks))
	}
	if peaks[10] > 0.3 || peaks[150] < 0.9 {
		t.Errorf("peaks não refletem energia: início %.2f fim %.2f", peaks[10], peaks[150])
	}
	for _, p := range peaks {
		if p < 0 || p > 1 {
			t.Fatalf("peak fora de 0..1: %v", p)
		}
	}
}
