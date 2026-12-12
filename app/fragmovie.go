package main

// Planejamento da edição fragmovie (v0.26.0, etapa 1 aprovada):
// sincronizar kill/corte com a batida da música usando os offsets
// exatos das kills (metadado por clip) e a grade de batidas
// detectada em beat.go.
//
// Como a sincronização funciona (o desenho honesto):
//   - Não dá para alinhar TODA kill: os intervalos entre kills são
//     ditados pelo jogo, não pela música. Alinhamos a kill ÂNCORA
//     de cada clip (a de maior valor) a uma batida forte, ajustando
//     o trim do início do clip em até ±0,5 s (a margem pré-kill
//     absorve o ajuste, invisível para quem assiste).
//   - Os CORTES entre clips são quantizados para cair numa batida,
//     ajustando o trim do fim do clip em até ±0,5 s sem comer o
//     pós-kill mínimo.
//   - O DROP da música (maior salto de energia) é posicionado na
//     kill âncora do clip mais forte, deslocando o início da
//     música (atrim no stream em loop) — a intro toca sobre a
//     construção e o drop explode na melhor jogada.
//   - Punch-in/flash na kill âncora vende a batida mesmo quando o
//     alinhamento é aproximado (clip sem metadado).
//   - Speed ramp (v0.29.0, desligável): 0,6x nos 0,9 s antes da
//     kill âncora, 1x no tiro, com o stretch compensado no trim
//     inicial — kill, corte e drop continuam na batida.
//
// Tudo aqui é função pura sobre durações/offsets/grade — testável
// sem FFmpeg nem CS2.

import "math"

// clipSync é o plano de um clip na compilação fragmovie.
type clipSync struct {
	TrimStart float64 // cortar do início do clip (s)
	TrimEnd   float64 // fim do trecho usado (s no clip)
	Duration  float64 // duração final do trecho (já com o stretch do ramp)
	AnchorAt  float64 // tempo da kill âncora no vídeo final; -1 = sem âncora
	Aligned   bool    // âncora caiu numa batida forte
	// Speed ramp pré-kill (v0.29.0): janela [RampStart, RampEnd)
	// em segundos do clip FONTE tocada a RampSpeed (0 = sem
	// ramp). RampEnd é o offset da kill âncora: a câmera lenta
	// leve termina exatamente no tiro, que volta a 1x. O tempo
	// extra do stretch é compensado cortando o mesmo tanto a
	// mais do início (TrimStart maior), então Duration, AnchorAt
	// e o corte na batida NÃO mudam — a sincronia é preservada.
	RampStart float64
	RampEnd   float64
	RampSpeed float64
}

type fragPlan struct {
	Clips      []clipSync
	MusicStart float64 // deslocamento inicial da música (s)
	TotalSec   float64
	Anchors    []float64 // tempos das âncoras no vídeo final
}

// beatTimesInOutput gera os tempos de batida (e fortes) na linha do
// tempo do vídeo final, dado o deslocamento inicial da música e o
// loop dela: no tempo t do vídeo, a música está em
// (musicStart+t) mod musicDur.
func beatTimesInOutput(info BeatInfo, musicStart, totalSec float64) (beats []float64, strong []bool) {
	if len(info.Beats) == 0 || info.Duration <= 0 {
		return nil, nil
	}
	// Repetições do loop necessárias para cobrir o vídeo.
	reps := int((musicStart+totalSec)/info.Duration) + 1
	for r := 0; r < reps; r++ {
		for i, b := range info.Beats {
			t := float64(r)*info.Duration + b - musicStart
			if t < -0.001 || t > totalSec+1 {
				continue
			}
			beats = append(beats, t)
			strong = append(strong, i < len(info.Strong) && info.Strong[i])
		}
	}
	// Ordena (repetições já vêm em ordem, mas o -musicStart pode
	// embaralhar a primeira volta).
	for i := 1; i < len(beats); i++ {
		for j := i; j > 0 && beats[j] < beats[j-1]; j-- {
			beats[j], beats[j-1] = beats[j-1], beats[j]
			strong[j], strong[j-1] = strong[j-1], strong[j]
		}
	}
	return beats, strong
}

// nearestBeat devolve a batida mais perto de t dentro de ±window,
// preferindo fortes quando preferStrong. ok=false se nenhuma.
func nearestBeat(beats []float64, strong []bool, t, window float64, preferStrong bool) (float64, bool) {
	best, bestDist, found := 0.0, window+1, false
	for i, b := range beats {
		d := math.Abs(b - t)
		if d > window {
			continue
		}
		// Batida forte ganha um desconto de distância: vale andar
		// um pouco mais para cair no downbeat.
		eff := d
		if preferStrong && i < len(strong) && strong[i] {
			eff = d * 0.55
		}
		if eff < bestDist {
			best, bestDist, found = b, eff, true
		}
	}
	return best, found
}

const (
	syncWindowSec  = 0.5 // ajuste máximo de trim para alinhar
	minPreKillSec  = 1.2 // margem mínima antes da kill âncora
	minPostKillSec = 1.0 // margem mínima depois da kill âncora
	minClipSec     = 2.0
	// Speed ramp (v0.29.0): desacelera para 0,6x nos últimos
	// 0,9 s antes da kill âncora e volta a 1x no tiro. Leve de
	// propósito — é tempero, não câmera lenta de replay. O áudio
	// do jogo acompanha com atempo (pitch preservado) só nessa
	// janela; a música NÃO é afetada (trilha separada), então a
	// batida continua onde estava.
	rampSpeed      = 0.6
	rampWindowSec  = 0.9
	rampMinWinSec  = 0.35 // janela menor que isso nem se percebe: sem ramp
	rampMinLeadSec = 0.35 // trecho em 1x antes do ramp começar
)

// fragOptions são os interruptores do plano além da grade.
type fragOptions struct {
	TransitionSec float64 // sobreposição das transições (0 = corte seco)
	SpeedRamp     bool    // speed ramp pré-kill ligado
	// AnchorExact[i]: a âncora veio do metadado exato da demo.
	// Âncora aproximada (pico de áudio) não ganha ramp: desacelerar
	// no instante errado é pior que não desacelerar. nil = todas
	// exatas (testes/chamadas antigas).
	AnchorExact []bool
}

// applySpeedRamp encaixa o ramp num clip já planejado, sem mudar
// Duration nem AnchorAt: o stretch da janela
// (W/speed - W) é compensado cortando o mesmo tanto a mais do
// início do clip. Se não houver margem pré-kill suficiente para
// lead-in + janela + compensação, a janela encolhe; abaixo do
// mínimo, o clip fica sem ramp.
func applySpeedRamp(cs *clipSync, anchor, transitionSec float64) {
	if anchor < 0 || cs.Duration < minClipSec {
		return
	}
	if cs.TrimEnd-anchor < 0.2 {
		return // sem pós-kill para voltar a 1x dentro do trecho
	}
	lead := rampMinLeadSec
	if transitionSec+0.25 > lead {
		// O ramp não pode começar embaixo da transição de entrada.
		lead = transitionSec + 0.25
	}
	pre := anchor - cs.TrimStart // margem pré-kill dentro do trecho
	// pre precisa caber lead + janela + compensação:
	// W + W*(1/speed-1) = W/speed.
	w := rampWindowSec
	if maxW := (pre - lead) * rampSpeed; maxW < w {
		w = maxW
	}
	if w < rampMinWinSec {
		return
	}
	extra := w * (1/rampSpeed - 1)
	cs.TrimStart += extra
	cs.RampStart = anchor - w
	cs.RampEnd = anchor
	cs.RampSpeed = rampSpeed
}

// planFragmovie monta o plano de sincronização.
//
//	durations: duração de cada clip (s)
//	anchors:   offset da kill âncora em cada clip (-1 = sem)
//	weights:   peso de cada clip (kills/headshots) p/ o drop
//	info:      grade de batidas da música (BPM 0 = sem sincronia)
//	opts:      transição + speed ramp (ver fragOptions)
func planFragmovie(durations, anchors, weights []float64, info BeatInfo, opts fragOptions) fragPlan {
	transitionSec := opts.TransitionSec
	rampOK := func(i int) bool {
		return opts.SpeedRamp && anchors[i] >= 0 &&
			(opts.AnchorExact == nil || (i < len(opts.AnchorExact) && opts.AnchorExact[i]))
	}
	n := len(durations)
	plan := fragPlan{Clips: make([]clipSync, n)}

	// Sem batida confiável: plano neutro (sem trims de sincronia),
	// âncoras só para o flash/punch. O speed ramp continua valendo
	// (ele se compensa no trim e não muda duração nem âncora).
	if info.BPM <= 0 || len(info.Beats) == 0 {
		cursor := 0.0
		for i := range durations {
			cs := clipSync{TrimEnd: durations[i], Duration: durations[i], AnchorAt: -1}
			if anchors[i] >= 0 {
				cs.AnchorAt = cursor + anchors[i]
				plan.Anchors = append(plan.Anchors, cs.AnchorAt)
			}
			if rampOK(i) {
				applySpeedRamp(&cs, anchors[i], transitionSec)
			}
			plan.Clips[i] = cs
			cursor += durations[i] - transitionSec
		}
		plan.TotalSec = cursor + transitionSec
		if n == 0 {
			plan.TotalSec = 0
		}
		return plan
	}

	// 1) Posiciona o drop na âncora do clip mais forte.
	strongest := -1
	bestW := -1.0
	for i := range durations {
		if anchors[i] >= 0 && weights[i] > bestW {
			strongest, bestW = i, weights[i]
		}
	}
	musicStart := 0.0
	if info.DropAt >= 0 && strongest >= 0 {
		// Tempo nominal da âncora mais forte (sem trims ainda).
		nominal := 0.0
		for i := 0; i < strongest; i++ {
			nominal += durations[i] - transitionSec
		}
		nominal += anchors[strongest]
		// Cada clip perde ~syncWindowSec no trim base da margem
		// pré-kill; sem descontar, o drop cairia ~0,5 s depois da
		// âncora por clip anterior.
		nominal -= syncWindowSec * float64(strongest+1)
		musicStart = math.Mod(info.DropAt-nominal, info.Duration)
		if musicStart < 0 {
			musicStart += info.Duration
		}
		// Se o deslocamento joga o começo da música para um trecho
		// já cheio e o vídeo é curto, tudo bem: é o preço do drop
		// no lugar certo. Mas se o drop está muito perto do início
		// da música e o clip forte é o primeiro, começar do zero
		// com fade é mais natural que pular para o fim da faixa.
		if strongest == 0 && info.DropAt < nominal {
			musicStart = 0
		}
	}
	plan.MusicStart = musicStart

	// Estimativa do total para gerar a grade no vídeo final.
	estTotal := 0.0
	for _, d := range durations {
		estTotal += d
	}
	beats, strong := beatTimesInOutput(info, musicStart, estTotal+2)

	// 2) Clip a clip: alinha a âncora (trim inicial) e quantiza o
	// corte (trim final), avançando o cursor já com os trims.
	cursor := 0.0
	for i := range durations {
		dur := durations[i]
		cs := clipSync{TrimEnd: dur, AnchorAt: -1}
		anchor := anchors[i]

		if anchor >= 0 {
			// Trim base de até 0,5 s da margem pré-kill (que é de
			// ~5 s) dá ajuste nos DOIS sentidos: TrimStart pode
			// ir de 0 até anchor-minPreKillSec, movendo a âncora
			// para mais cedo ou mais tarde na linha do tempo.
			maxTrim := math.Max(0, anchor-minPreKillSec)
			baseTrim := math.Min(syncWindowSec, maxTrim)
			cs.TrimStart = baseTrim
			desired := cursor + anchor - baseTrim
			if beat, ok := nearestBeat(beats, strong, desired, syncWindowSec, true); ok {
				delta := beat - desired
				cut := baseTrim - delta
				if cut < 0 {
					cut = 0
				}
				if cut > maxTrim {
					cut = maxTrim
				}
				cs.TrimStart = cut
				cs.Aligned = math.Abs(cursor+anchor-cut-beat) < 0.03
			}
		}

		// Corte quantizado: fim do trecho numa batida, sem comer o
		// pós-kill mínimo nem encurtar demais o clip.
		endAt := cursor + (dur - cs.TrimStart)
		minEnd := cursor + minClipSec
		if anchor >= 0 {
			minEnd = math.Max(minEnd, cursor+(anchor-cs.TrimStart)+minPostKillSec)
		}
		if beat, ok := nearestBeat(beats, strong, endAt, syncWindowSec, false); ok && beat >= minEnd {
			cs.TrimEnd = cs.TrimStart + (beat - cursor)
			if cs.TrimEnd > dur {
				cs.TrimEnd = dur
			}
		}
		if cs.TrimEnd-cs.TrimStart < minClipSec {
			cs.TrimEnd = math.Min(dur, cs.TrimStart+minClipSec)
		}
		cs.Duration = cs.TrimEnd - cs.TrimStart
		if anchor >= 0 {
			cs.AnchorAt = cursor + (anchor - cs.TrimStart)
			plan.Anchors = append(plan.Anchors, cs.AnchorAt)
		}
		if rampOK(i) {
			// Depois de Duration/AnchorAt: o ramp se compensa no
			// TrimStart e não desloca nem a kill nem o corte.
			applySpeedRamp(&cs, anchor, transitionSec)
		}
		plan.Clips[i] = cs
		cursor += cs.Duration - transitionSec
	}
	plan.TotalSec = cursor + transitionSec
	if n == 0 {
		plan.TotalSec = 0
	}
	return plan
}
