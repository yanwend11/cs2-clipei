package main

import (
	"math"
	"testing"
)

// synthMusic gera uma "música" sintética: kick (seno grave com
// decaimento) em cada batida, chapéu (ruído curto agudo) no
// contratempo, e um trecho quieto antes do drop opcional.
func synthMusic(bpm, durSec, dropAt float64) []float32 {
	sr := beatSampleRate
	n := int(durSec * float64(sr))
	out := make([]float32, n)
	period := 60 / bpm
	seed := uint32(12345)
	rand := func() float64 {
		seed = seed*1664525 + 1013904223
		return float64(seed>>8)/float64(1<<24)*2 - 1
	}
	addKick := func(at, amp float64) {
		start := int(at * float64(sr))
		for i := 0; i < sr/4 && start+i < n; i++ {
			t := float64(i) / float64(sr)
			freq := 55 + 90*math.Exp(-t*30)
			out[start+i] += float32(amp * (math.Sin(2*math.Pi*freq*t)*math.Exp(-t*9) + 0.5*math.Exp(-t*220)))
		}
	}
	addHat := func(at, amp float64) {
		start := int(at * float64(sr))
		for i := 0; i < sr/20 && start+i < n; i++ {
			t := float64(i) / float64(sr)
			out[start+i] += float32(amp * rand() * math.Exp(-t*60))
		}
	}
	for beat := 0; ; beat++ {
		at := float64(beat) * period
		if at >= durSec {
			break
		}
		amp := 0.9
		if dropAt >= 0 && at < dropAt {
			amp = 0.12 // construção quieta antes do drop
		}
		if beat%4 == 0 {
			addKick(at, amp)
		} else {
			addKick(at, amp*0.8)
		}
		addHat(at+period/2, amp*0.35)
	}
	return out
}

func TestAnalyzeBeatsSyntheticBPM(t *testing.T) {
	for _, bpm := range []float64{100, 120, 140, 160} {
		info := analyzeBeats(synthMusic(bpm, 30, -1), beatSampleRate)
		if info.BPM <= 0 {
			t.Fatalf("BPM %.0f: nenhuma batida detectada", bpm)
		}
		if math.Abs(info.BPM-bpm) > 3 {
			t.Errorf("BPM real %.0f, detectado %.1f", bpm, info.BPM)
		}
		if len(info.Beats) < 20 {
			t.Errorf("BPM %.0f: só %d batidas", bpm, len(info.Beats))
		}
		// Grade alinhada: batidas perto dos múltiplos do período.
		period := 60 / bpm
		aligned := 0
		for _, b := range info.Beats {
			phase := math.Mod(b, period)
			if phase < 0.06 || period-phase < 0.06 {
				aligned++
			}
		}
		if float64(aligned)/float64(len(info.Beats)) < 0.8 {
			t.Errorf("BPM %.0f: só %d/%d batidas na grade", bpm, aligned, len(info.Beats))
		}
		strong := 0
		for _, s := range info.Strong {
			if s {
				strong++
			}
		}
		if strong == 0 || strong > len(info.Beats)/2 {
			t.Errorf("BPM %.0f: %d batidas fortes de %d", bpm, strong, len(info.Beats))
		}
	}
}

func TestAnalyzeBeatsDrop(t *testing.T) {
	info := analyzeBeats(synthMusic(128, 40, 16), beatSampleRate)
	if math.Abs(info.BPM-128) > 3 {
		t.Fatalf("BPM detectado %.1f, esperado ~128", info.BPM)
	}
	if info.DropAt < 14 || info.DropAt > 18 {
		t.Errorf("drop detectado em %.1fs, esperado ~16s", info.DropAt)
	}
}

func TestAnalyzeBeatsSilence(t *testing.T) {
	info := analyzeBeats(make([]float32, beatSampleRate*10), beatSampleRate)
	if info.BPM != 0 {
		t.Errorf("silêncio gerou BPM %.1f", info.BPM)
	}
}

func TestManualBeats(t *testing.T) {
	info := manualBeats(120, 0.25, 10)
	if len(info.Beats) < 18 || len(info.Beats) > 21 {
		t.Fatalf("%d batidas em 10s a 120 BPM", len(info.Beats))
	}
	if math.Abs(info.Beats[0]-0.25) > 0.001 {
		t.Errorf("primeira batida em %.3f", info.Beats[0])
	}
	if !info.Strong[0] || info.Strong[1] {
		t.Errorf("fortes erradas: %v", info.Strong[:4])
	}
}

func TestFFT(t *testing.T) {
	// Seno puro na frequência do bin 8 de 1024: pico no bin 8.
	n := 1024
	re, im := make([]float64, n), make([]float64, n)
	for i := 0; i < n; i++ {
		re[i] = math.Sin(2 * math.Pi * 8 * float64(i) / float64(n))
	}
	fft(re, im)
	peak, peakMag := 0, 0.0
	for i := 0; i < n/2; i++ {
		if m := math.Hypot(re[i], im[i]); m > peakMag {
			peak, peakMag = i, m
		}
	}
	if peak != 8 {
		t.Errorf("pico FFT no bin %d, esperado 8", peak)
	}
}
