package main

// Detecção de batida da música em Go puro (v0.26.0, etapa 1 do
// fragmovie): o FFmpeg do setup decodifica a música para PCM mono
// 22050 Hz e aqui rodamos STFT -> fluxo espectral (onset envelope)
// -> autocorrelação para o BPM -> programação dinâmica (princípio
// do Ellis/librosa) para a grade de batidas, mais a detecção do
// "drop" (maior salto de energia). Sem dependência nova, sem
// download: algumas centenas de linhas testáveis com áudio
// sintético de BPM conhecido.
//
// Funciona bem em música de tempo constante (eletrônica/phonk/trap,
// o repertório típico de fragmovie). Limites honestos: tempo
// variável, intro sem bateria ou batida quebrada podem gerar grade
// errada — por isso a UI mostra o BPM detectado, permite ajuste
// manual de BPM/offset e a sincronização degrada graciosamente
// (sem batida confiável, a compilação sai com intro + cortes).

import (
	"context"
	"encoding/binary"
	"fmt"
	"math"
	"os/exec"
	"sort"
)

const (
	beatSampleRate = 22050
	beatFrame      = 1024 // janela da STFT
	beatHop        = 512  // ~23 ms entre frames do envelope
)

// BeatInfo é o resultado da análise da música.
type BeatInfo struct {
	BPM        float64   // batidas por minuto detectadas (0 = falhou)
	Beats      []float64 // tempos (s) das batidas, na música
	Strong     []bool    // batida forte (downbeat, 1 a cada 4)
	DropAt     float64   // tempo (s) do drop; -1 = nenhum claro
	Duration   float64   // duração da música (s)
	Confidence float64   // 0..1 (força da autocorrelação no período)
	Peaks      []float64 // forma de onda: RMS normalizado 0..1 em ~160 bins (UI + ordem pela música)
}

// MusicAnalysis é o resumo para a UI (sem a grade inteira).
type MusicAnalysis struct {
	BPM        float64 `json:"bpm"`
	Beats      int     `json:"beats"`
	DropAt     float64 `json:"dropAt"`
	Duration   float64 `json:"duration"`
	Confidence float64   `json:"confidence"`
	Peaks      []float64 `json:"peaks"`
	Detail     string    `json:"detail"`
}

// decodePCM decodifica um arquivo de áudio/vídeo para PCM mono
// float32 na taxa pedida, usando o FFmpeg do setup.
func decodePCM(ctx context.Context, path string, sampleRate int) ([]float32, error) {
	cmd := exec.CommandContext(ctx, ffmpegExe(), "-v", "error", "-i", path,
		"-vn", "-ac", "1", "-ar", fmt.Sprint(sampleRate), "-f", "f32le", "-")
	hideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("decodificar áudio: %w", err)
	}
	n := len(out) / 4
	samples := make([]float32, n)
	for i := 0; i < n; i++ {
		bits := binary.LittleEndian.Uint32(out[i*4:])
		samples[i] = math.Float32frombits(bits)
	}
	return samples, nil
}

// AnalyzeMusic analisa a batida da música escolhida (botão na aba
// Compilação). Erro claro se o arquivo não decodificar; BPM 0 com
// Detail explicando se nenhuma grade confiável foi encontrada.
func (a *App) AnalyzeMusic(path string) (MusicAnalysis, error) {
	if path == "" || !fileExists(path) {
		return MusicAnalysis{}, fmt.Errorf("escolha o arquivo de música primeiro")
	}
	info, err := analyzeMusicFile(context.Background(), path)
	if err != nil {
		return MusicAnalysis{}, err
	}
	ma := MusicAnalysis{
		BPM: info.BPM, Beats: len(info.Beats), DropAt: info.DropAt,
		Duration: info.Duration, Confidence: info.Confidence,
		Peaks: info.Peaks,
	}
	if info.BPM <= 0 {
		ma.Detail = "Nenhuma batida confiável detectada — a sincronização fica desligada (intro e cortes continuam)."
	} else {
		ma.Detail = fmt.Sprintf("%.0f BPM detectados, %d batidas", info.BPM, len(info.Beats))
		if info.DropAt >= 0 {
			ma.Detail += fmt.Sprintf(", drop em %s", fmtClock(info.DropAt))
		}
		ma.Detail += ". Se estiver errado, ajuste BPM/offset manualmente."
	}
	return ma, nil
}

func fmtClock(sec float64) string {
	m := int(sec) / 60
	s := int(sec) % 60
	return fmt.Sprintf("%d:%02d", m, s)
}

func analyzeMusicFile(ctx context.Context, path string) (BeatInfo, error) {
	samples, err := decodePCM(ctx, path, beatSampleRate)
	if err != nil {
		return BeatInfo{}, err
	}
	return analyzeBeats(samples, beatSampleRate), nil
}

// analyzeBeats é o núcleo puro (testável sem FFmpeg).
func analyzeBeats(samples []float32, sampleRate int) BeatInfo {
	dur := float64(len(samples)) / float64(sampleRate)
	info := BeatInfo{DropAt: -1, Duration: dur}
	info.Peaks = waveformPeaks(samples, 160)
	if dur < 4 {
		return info
	}
	env := onsetEnvelope(samples)
	if len(env) < 100 {
		return info
	}
	period, conf := estimatePeriod(env, sampleRate)
	if period <= 0 {
		return info
	}
	frames := trackBeats(env, period)
	if len(frames) < 4 {
		return info
	}
	hopSec := float64(beatHop) / float64(sampleRate)
	info.BPM = 60 / (period * hopSec)
	info.Confidence = conf
	for _, f := range frames {
		info.Beats = append(info.Beats, float64(f)*hopSec)
	}
	info.Strong = strongBeats(env, frames)
	info.DropAt = detectDrop(samples, sampleRate)
	return info
}

// onsetEnvelope: fluxo espectral com retificação de meia-onda sobre
// magnitudes em log — picos onde energia nova entra (bateria, ataque
// de nota). Normalizado pelo percentil 95 para a DP não depender do
// volume da música.
func onsetEnvelope(samples []float32) []float64 {
	frames := (len(samples) - beatFrame) / beatHop
	if frames < 1 {
		return nil
	}
	window := make([]float64, beatFrame)
	for i := range window {
		window[i] = 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(beatFrame-1))
	}
	env := make([]float64, frames)
	var prev []float64
	re := make([]float64, beatFrame)
	im := make([]float64, beatFrame)
	for f := 0; f < frames; f++ {
		off := f * beatHop
		for i := 0; i < beatFrame; i++ {
			re[i] = float64(samples[off+i]) * window[i]
			im[i] = 0
		}
		fft(re, im)
		mag := make([]float64, beatFrame/2)
		for i := range mag {
			mag[i] = math.Sqrt(math.Hypot(re[i], im[i]))
		}
		if prev != nil {
			sum := 0.0
			for i := range mag {
				if d := mag[i] - prev[i]; d > 0 {
					// Peso maior nos graves: quem marca a batida é
					// kick/baixo; chapéu agudo no contratempo tem
					// fluxo espectral forte e roubaria a fase
					// (grade deslocada de meio período).
					freq := float64(i) * beatSampleRate / beatFrame
					sum += d * (0.05 + 0.95/(1+(freq/180)*(freq/180)))
				}
			}
			env[f] = sum
		}
		prev = mag
	}
	// Suavização leve (média móvel de 3) e normalização robusta.
	smooth := make([]float64, len(env))
	for i := range env {
		s, n := 0.0, 0
		for j := i - 1; j <= i+1; j++ {
			if j >= 0 && j < len(env) {
				s += env[j]
				n++
			}
		}
		smooth[i] = s / float64(n)
	}
	sorted := append([]float64(nil), smooth...)
	sort.Float64s(sorted)
	p95 := sorted[int(0.95*float64(len(sorted)-1))]
	if p95 <= 0 {
		return smooth
	}
	for i := range smooth {
		smooth[i] /= p95
		if smooth[i] > 2 {
			smooth[i] = 2
		}
	}
	return smooth
}

// estimatePeriod: autocorrelação do envelope nos lags de 55–185 BPM
// com prior log-gaussiano centrado em ~120 BPM (evita escolher o
// dobro/metade do tempo sem evidência forte). Devolve o período em
// frames do envelope (com interpolação parabólica) e a confiança.
func estimatePeriod(env []float64, sampleRate int) (float64, float64) {
	hopSec := float64(beatHop) / float64(sampleRate)
	minLag := int(60.0 / 185 / hopSec)
	maxLag := int(60.0 / 55 / hopSec)
	if maxLag >= len(env)/2 {
		maxLag = len(env) / 2
	}
	if minLag < 4 || maxLag <= minLag {
		return 0, 0
	}
	mean := 0.0
	for _, v := range env {
		mean += v
	}
	mean /= float64(len(env))
	ac := make([]float64, maxLag+2)
	for lag := minLag; lag <= maxLag+1 && lag < len(env); lag++ {
		sum := 0.0
		for i := 0; i+lag < len(env); i++ {
			sum += (env[i] - mean) * (env[i+lag] - mean)
		}
		ac[lag] = sum / float64(len(env)-lag)
	}
	prior := func(lag int) float64 {
		bpm := 60 / (float64(lag) * hopSec)
		d := math.Log2(bpm / 120)
		return math.Exp(-0.5 * d * d / (0.9 * 0.9))
	}
	best, bestScore := 0, math.Inf(-1)
	for lag := minLag; lag <= maxLag; lag++ {
		if s := ac[lag] * prior(lag); s > bestScore {
			best, bestScore = lag, s
		}
	}
	if best == 0 || ac[best] <= 0 {
		return 0, 0
	}
	// Confiança: pico relativo à autocorrelação em lag 0 aproximada
	// pela variância do envelope.
	varSum := 0.0
	for _, v := range env {
		varSum += (v - mean) * (v - mean)
	}
	variance := varSum / float64(len(env))
	conf := 0.0
	if variance > 0 {
		conf = ac[best] / variance
		if conf > 1 {
			conf = 1
		}
		if conf < 0 {
			conf = 0
		}
	}
	// Interpolação parabólica para período fracionário.
	period := float64(best)
	if best > minLag && best < maxLag {
		a, b, c := ac[best-1], ac[best], ac[best+1]
		if denom := a - 2*b + c; denom != 0 {
			period += 0.5 * (a - c) / denom
		}
	}
	return period, conf
}

// trackBeats: programação dinâmica de Ellis — cada frame pode ser
// batida somando o onset local com a melhor batida anterior a
// ~1 período de distância, penalizando desvios do período. O
// backtrack a partir do melhor fim dá a grade inteira, que segue
// pequenas variações de tempo sem perder a fase.
func trackBeats(env []float64, period float64) []int {
	n := len(env)
	const tightness = 30.0
	cum := make([]float64, n)
	prev := make([]int, n)
	lo := int(0.5 * period)
	hi := int(1.5*period) + 1
	for i := 0; i < n; i++ {
		best, bestJ := math.Inf(-1), -1
		for j := i - hi; j <= i-lo; j++ {
			if j < 0 {
				continue
			}
			d := math.Log(float64(i-j) / period)
			if s := cum[j] - tightness*d*d; s > best {
				best, bestJ = s, j
			}
		}
		if bestJ < 0 {
			cum[i] = env[i]
			prev[i] = -1
		} else {
			cum[i] = env[i] + best
			prev[i] = bestJ
		}
	}
	// Melhor fim: maior cum no último período.
	end, endScore := n-1, math.Inf(-1)
	for i := n - 1; i >= 0 && i >= n-int(period)-1; i-- {
		if cum[i] > endScore {
			end, endScore = i, cum[i]
		}
	}
	var rev []int
	for i := end; i >= 0; i = prev[i] {
		rev = append(rev, i)
		if prev[i] < 0 {
			break
		}
	}
	beats := make([]int, len(rev))
	for i, f := range rev {
		beats[len(rev)-1-i] = f
	}
	return beats
}

// strongBeats marca 1 a cada 4 batidas (downbeat) escolhendo a fase
// com maior soma de onset nas batidas marcadas.
func strongBeats(env []float64, frames []int) []bool {
	strong := make([]bool, len(frames))
	bestPhase, bestSum := 0, math.Inf(-1)
	for phase := 0; phase < 4; phase++ {
		sum := 0.0
		for i := phase; i < len(frames); i += 4 {
			if frames[i] < len(env) {
				sum += env[frames[i]]
			}
		}
		if sum > bestSum {
			bestPhase, bestSum = phase, sum
		}
	}
	for i := bestPhase; i < len(frames); i += 4 {
		strong[i] = true
	}
	return strong
}

// detectDrop: maior salto de energia RMS entre a janela anterior e
// a seguinte (2 s cada), fora dos primeiros 4 s. -1 se o salto for
// fraco (< 1,8x) — música já cheia desde o início não tem drop.
func detectDrop(samples []float32, sampleRate int) float64 {
	win := sampleRate / 10 // 100 ms
	n := len(samples) / win
	if n < 80 {
		return -1
	}
	rms := make([]float64, n)
	for i := 0; i < n; i++ {
		sum := 0.0
		for _, s := range samples[i*win : (i+1)*win] {
			sum += float64(s) * float64(s)
		}
		rms[i] = math.Sqrt(sum / float64(win))
	}
	const w = 20 // 2 s
	bestAt, bestRatio := -1, 1.8
	for i := 40; i+w < n; i++ {
		before, after := 0.0, 0.0
		for j := i - w; j < i; j++ {
			before += rms[j]
		}
		for j := i; j < i+w; j++ {
			after += rms[j]
		}
		before /= w
		after /= w
		if after < 0.05 {
			continue // trecho silencioso não é drop
		}
		if ratio := after / (before + 0.01); ratio > bestRatio {
			bestAt, bestRatio = i, ratio
		}
	}
	if bestAt < 0 {
		return -1
	}
	return float64(bestAt*win) / float64(sampleRate)
}

// fft radix-2 iterativa (re/im de mesmo tamanho, potência de 2).
func fft(re, im []float64) {
	n := len(re)
	for i, j := 1, 0; i < n; i++ {
		bit := n >> 1
		for ; j&bit != 0; bit >>= 1 {
			j &^= bit
		}
		j |= bit
		if i < j {
			re[i], re[j] = re[j], re[i]
			im[i], im[j] = im[j], im[i]
		}
	}
	for size := 2; size <= n; size <<= 1 {
		ang := -2 * math.Pi / float64(size)
		wr, wi := math.Cos(ang), math.Sin(ang)
		for i := 0; i < n; i += size {
			cr, ci := 1.0, 0.0
			for k := 0; k < size/2; k++ {
				ur, ui := re[i+k], im[i+k]
				vr := re[i+k+size/2]*cr - im[i+k+size/2]*ci
				vi := re[i+k+size/2]*ci + im[i+k+size/2]*cr
				re[i+k], im[i+k] = ur+vr, ui+vi
				re[i+k+size/2], im[i+k+size/2] = ur-vr, ui-vi
				cr, ci = cr*wr-ci*wi, cr*wi+ci*wr
			}
		}
	}
}

// manualBeats gera a grade a partir de BPM/offset manuais do
// usuário (correção quando a detecção erra): batidas a cada
// 60/BPM a partir do offset, fortes a cada 4.
func manualBeats(bpm, offsetSec, duration float64) BeatInfo {
	info := BeatInfo{DropAt: -1, Duration: duration, BPM: bpm, Confidence: 1}
	if bpm <= 0 || duration <= 0 {
		return info
	}
	period := 60 / bpm
	start := math.Mod(offsetSec, period)
	if start < 0 {
		start += period
	}
	for i, t := 0, start; t < duration; i, t = i+1, t+period {
		info.Beats = append(info.Beats, t)
		info.Strong = append(info.Strong, i%4 == 0)
	}
	return info
}

// waveformPeaks resume a música em bins de RMS normalizados pelo
// percentil 95 (0..1): é a forma de onda que a UI desenha e a
// curva de energia que a ordem pela música usa.
func waveformPeaks(samples []float32, bins int) []float64 {
	if len(samples) == 0 || bins <= 0 {
		return nil
	}
	peaks := make([]float64, bins)
	per := float64(len(samples)) / float64(bins)
	for b := 0; b < bins; b++ {
		start := int(float64(b) * per)
		end := int(float64(b+1) * per)
		if end > len(samples) {
			end = len(samples)
		}
		if end <= start {
			continue
		}
		sum := 0.0
		for _, s := range samples[start:end] {
			sum += float64(s) * float64(s)
		}
		peaks[b] = math.Sqrt(sum / float64(end-start))
	}
	sorted := append([]float64(nil), peaks...)
	sort.Float64s(sorted)
	p95 := sorted[int(0.95*float64(len(sorted)-1))]
	if p95 <= 0 {
		return peaks
	}
	for i := range peaks {
		peaks[i] /= p95
		if peaks[i] > 1 {
			peaks[i] = 1
		}
	}
	return peaks
}
