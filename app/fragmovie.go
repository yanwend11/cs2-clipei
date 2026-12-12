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
//
// Tudo aqui é função pura sobre durações/offsets/grade — testável
// sem FFmpeg nem CS2.

import "math"

// clipSync é o plano de um clip na compilação fragmovie.
type clipSync struct {
	TrimStart float64 // cortar do início do clip (s)
	TrimEnd   float64 // fim do trecho usado (s no clip); 0 = até o fim
	Duration  float64 // duração final do trecho
	AnchorAt  float64 // tempo da kill âncora no vídeo final; -1 = sem âncora
	Aligned   bool    // âncora caiu numa batida forte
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
)

// planFragmovie monta o plano de sincronização.
//
//	durations: duração de cada clip (s)
//	anchors:   offset da kill âncora em cada clip (-1 = sem)
//	weights:   peso de cada clip (kills/headshots) p/ o drop
//	info:      grade de batidas da música (BPM 0 = sem sincronia)
//	transitionSec: sobreposição das transições (0 = corte seco)
func planFragmovie(durations, anchors, weights []float64, info BeatInfo, transitionSec float64) fragPlan {
	n := len(durations)
	plan := fragPlan{Clips: make([]clipSync, n)}

	// Sem batida confiável: plano neutro (sem trims), âncoras só
	// para o flash/punch.
	if info.BPM <= 0 || len(info.Beats) == 0 {
		cursor := 0.0
		for i := range durations {
			cs := clipSync{Duration: durations[i], AnchorAt: -1}
			if anchors[i] >= 0 {
				cs.AnchorAt = cursor + anchors[i]
				plan.Anchors = append(plan.Anchors, cs.AnchorAt)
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
		plan.Clips[i] = cs
		cursor += cs.Duration - transitionSec
	}
	plan.TotalSec = cursor + transitionSec
	if n == 0 {
		plan.TotalSec = 0
	}
	return plan
}
