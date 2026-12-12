package main

// Ordem dos clips pela música (v0.33.0, pedido do Yan): em vez de
// só sincronizar kill/corte na ordem manual, o app pode REORGANIZAR
// a sequência de acordo com a energia da música — melhor jogada no
// drop, clips fortes nas seções de energia alta, respiro nas partes
// calmas, abertura com gancho e fechamento forte. A ordem manual
// nunca é destruída: a prévia mostra a nova ordem com o motivo de
// cada posição e o modo "minha ordem" volta ao que ele montou.
//
// Desenho honesto: a energia vem da forma de onda da música
// (BeatInfo.Peaks, RMS normalizado). Os slots são as posições na
// linha do tempo do vídeo (centro de cada clip na ordem manual,
// durações reais); a energia de cada slot é lida na música em loop
// a partir do início da faixa. O deslocamento fino para o drop
// cair na kill âncora continua sendo do planFragmovie — aqui só
// decidimos QUEM vai para cada posição. Sem música analisável ou
// com menos de 3 clips, devolve a ordem manual intacta.

import (
	"context"
	"fmt"
	"math"
	"sort"
)

// MusicOrderItem é um clip na ordem proposta, com o motivo.
type MusicOrderItem struct {
	Path   string  `json:"path"`
	Reason string  `json:"reason"` // abertura|no drop|energia alta|respiro|fechamento|meio
	Energy float64 `json:"energy"` // 0..1 energia da música naquele slot
	Weight float64 `json:"weight"` // peso do clip (kills/headshots)
}

// MusicOrderPlan é a prévia para a UI.
type MusicOrderPlan struct {
	Items    []MusicOrderItem `json:"items"`
	Analysis MusicAnalysis    `json:"analysis"`
	Detail   string           `json:"detail"`
}

// clipWeight é o peso de um clip para ordenação/drop: metadado
// exato quando existe; sem metadado, peso neutro 1 (não inventa
// qualidade que não conhece).
func clipWeight(path string) float64 {
	if meta, ok := readClipMeta(path); ok {
		if _, w, has := anchorKill(meta); has {
			return w
		}
	}
	return 1
}

// energyAt lê a energia normalizada da música no tempo t (loop).
func energyAt(info BeatInfo, t float64) float64 {
	if len(info.Peaks) == 0 || info.Duration <= 0 {
		return 0.5
	}
	tt := math.Mod(t, info.Duration)
	if tt < 0 {
		tt += info.Duration
	}
	idx := int(tt / info.Duration * float64(len(info.Peaks)))
	if idx >= len(info.Peaks) {
		idx = len(info.Peaks) - 1
	}
	return info.Peaks[idx]
}

// orderByMusic devolve a permutação (índices na ordem manual) e o
// motivo/energia de cada posição. Função pura e determinística:
// a prévia da UI e a compilação usam a mesma, então o que ele vê
// é o que sai.
func orderByMusic(durations, weights []float64, info BeatInfo) (perm []int, reasons []string, energies []float64) {
	n := len(durations)
	perm = make([]int, n)
	reasons = make([]string, n)
	energies = make([]float64, n)
	for i := range perm {
		perm[i] = i
		reasons[i] = "meio"
	}
	if n < 3 || len(info.Peaks) == 0 {
		return perm, reasons, energies
	}

	// Energia de cada slot (centro do clip na linha do tempo).
	cursor := 0.0
	centers := make([]float64, n)
	for i, d := range durations {
		centers[i] = cursor + d/2
		cursor += d
		energies[i] = energyAt(info, centers[i])
	}
	total := cursor

	// Slots ordenados por energia (maior primeiro) e clips por
	// peso (maior primeiro): casamento direto forte↔alto.
	slotsByEnergy := make([]int, n)
	clipsByWeight := make([]int, n)
	for i := range perm {
		slotsByEnergy[i] = i
		clipsByWeight[i] = i
	}
	sort.SliceStable(slotsByEnergy, func(a, b int) bool {
		return energies[slotsByEnergy[a]] > energies[slotsByEnergy[b]]
	})
	sort.SliceStable(clipsByWeight, func(a, b int) bool {
		return weights[clipsByWeight[a]] > weights[clipsByWeight[b]]
	})

	// Slot do drop: o que contém o drop na primeira volta da
	// música; se o drop cai além do vídeo (ou não há drop), o
	// slot de maior energia depois do primeiro terço vira o
	// clímax — fragmovie cresce, não abre no pico e murcha.
	dropSlot := -1
	if info.DropAt >= 0 && info.DropAt < total {
		acc := 0.0
		for i, d := range durations {
			if info.DropAt < acc+d {
				dropSlot = i
				break
			}
			acc += d
		}
	}
	if dropSlot < 0 {
		bestE := -1.0
		for i := range durations {
			if centers[i] < total/3 {
				continue
			}
			if energies[i] > bestE {
				bestE, dropSlot = energies[i], i
			}
		}
		if dropSlot < 0 {
			dropSlot = slotsByEnergy[0]
		}
	}

	// Melhor jogada no drop; o restante casa peso↔energia.
	assigned := make([]bool, n)
	perm[dropSlot] = clipsByWeight[0]
	assigned[clipsByWeight[0]] = true
	reasons[dropSlot] = "no drop"
	restClips := clipsByWeight[1:]
	restSlots := make([]int, 0, n-1)
	for _, s := range slotsByEnergy {
		if s != dropSlot {
			restSlots = append(restSlots, s)
		}
	}
	for i, slot := range restSlots {
		perm[slot] = restClips[i]
		assigned[restClips[i]] = true
	}

	// Abertura com gancho: se o primeiro slot ficou com um dos
	// clips mais fracos, troca com o clip mediano mais próximo do
	// início (nunca com o do drop nem com o fechamento).
	if dropSlot != 0 && n > 3 {
		weak := weights[perm[0]] <= weights[clipsByWeight[n-2]]
		if weak {
			for slot := 1; slot < n-1; slot++ {
				if slot == dropSlot {
					continue
				}
				if weights[perm[slot]] > weights[perm[0]] {
					perm[0], perm[slot] = perm[slot], perm[0]
					break
				}
			}
		}
	}

	// Motivos legíveis por posição.
	for slot := range perm {
		switch {
		case slot == dropSlot:
			reasons[slot] = "no drop"
		case slot == 0:
			reasons[slot] = "abertura"
		case slot == n-1:
			reasons[slot] = "fechamento"
		case energies[slot] >= 0.66:
			reasons[slot] = "energia alta"
		case energies[slot] <= 0.38:
			reasons[slot] = "respiro"
		default:
			reasons[slot] = "meio"
		}
	}
	return perm, reasons, energies
}

// PlanMusicOrder monta a prévia da ordem pela música para a UI:
// analisa a música, mede os clips e devolve a ordem proposta com
// motivos, sem alterar a seleção manual.
func (a *App) PlanMusicOrder(clips []string, musicPath string, beatBPM float64, beatOffsetMs int) (MusicOrderPlan, error) {
	if len(clips) == 0 {
		return MusicOrderPlan{}, fmt.Errorf("selecione os clips primeiro")
	}
	if musicPath == "" || !fileExists(musicPath) {
		return MusicOrderPlan{}, fmt.Errorf("escolha a música primeiro")
	}
	ctx := context.Background()
	info, err := analyzeMusicFile(ctx, musicPath)
	if err != nil {
		return MusicOrderPlan{}, err
	}
	if beatBPM > 0 {
		drop, peaks, dur := info.DropAt, info.Peaks, info.Duration
		info = manualBeats(beatBPM, float64(beatOffsetMs)/1000, dur)
		info.DropAt, info.Peaks = drop, peaks
	}
	durations := make([]float64, len(clips))
	weights := make([]float64, len(clips))
	for i, c := range clips {
		if meta, ok := readClipMeta(c); ok && meta.Duration > 0 {
			durations[i] = meta.Duration
		} else if probe, err := probeMedia(ctx, c); err == nil {
			durations[i] = probe.duration
		}
		if durations[i] <= 0 {
			durations[i] = 8 // estimativa neutra p/ slot
		}
		weights[i] = clipWeight(c)
	}
	perm, reasons, energies := orderByMusic(durations, weights, info)
	plan := MusicOrderPlan{
		Analysis: MusicAnalysis{
			BPM: info.BPM, Beats: len(info.Beats), DropAt: info.DropAt,
			Duration: info.Duration, Confidence: info.Confidence,
			Peaks: info.Peaks,
		},
	}
	for slot, idx := range perm {
		plan.Items = append(plan.Items, MusicOrderItem{
			Path: clips[idx], Reason: reasons[slot],
			Energy: energies[slot], Weight: weights[idx],
		})
	}
	if len(info.Peaks) == 0 || len(clips) < 3 {
		plan.Detail = "Sem energia da música para reorganizar — fica a sua ordem."
	} else {
		plan.Detail = "Melhor jogada no drop, clips fortes na energia alta e respiro nas partes calmas. Sua ordem manual fica guardada."
	}
	return plan, nil
}
