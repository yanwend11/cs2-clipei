package main

// Metadado de kills por clip (v0.26.0): ao finalizar cada clip
// renderizado, o app grava "<clip>.cs2clipei.json" ao lado do MP4
// com mapa, jogador, round, duração e as kills do jogador com o
// offset exato em segundos dentro do clip (tick da demo convertido
// pela tickrate). É isso que permite à compilação fragmovie
// sincronizar a kill âncora com a batida da música — nenhum editor
// genérico tem esse dado, ele precisaria adivinhar pelo áudio.
//
// Clips antigos (sem metadado) continuam entrando na compilação:
// sem sincronização fina de kill, só corte na batida — ou, no
// preset fragmovie, com âncora aproximada pelo pico de áudio do
// clip (tiro mais alto), marcada como aproximada no log.

import (
	"context"
	"encoding/json"
	"math"
	"os"
	"sort"

	"github.com/yanwend11/cs2-clipei/core/sequences"
)

type ClipKillMeta struct {
	Offset   float64 `json:"offset"` // segundos desde o início do clip
	Weapon   string  `json:"weapon"`
	Headshot bool    `json:"headshot"`
	Victim   string  `json:"victim"`
}

type ClipMeta struct {
	Version  int            `json:"version"`
	Map      string         `json:"map"`
	Player   string         `json:"player"`
	Round    int            `json:"round"`
	Duration float64        `json:"duration"` // segundos (janela de ticks)
	Kills    []ClipKillMeta `json:"kills"`
	// Dados da partida (v0.30.0), para miniatura e título/descrição
	// automáticos do YouTube. Campos opcionais: sidecar antigo sem
	// eles continua válido (Has* = false, nada é inventado).
	// TeamScore/OpponentScore são o placar final do time do
	// jogador x adversário; Player* é o K/D/A final dele na demo.
	HasScore       bool `json:"hasScore,omitempty"`
	TeamScore      int  `json:"teamScore,omitempty"`
	OpponentScore  int  `json:"opponentScore,omitempty"`
	HasPlayerStats bool `json:"hasPlayerStats,omitempty"`
	PlayerKills    int  `json:"playerKills,omitempty"`
	PlayerDeaths   int  `json:"playerDeaths,omitempty"`
	PlayerAssists  int  `json:"playerAssists,omitempty"`
}

func clipMetaPath(clipPath string) string {
	return clipPath + ".cs2clipei.json"
}

// buildClipMeta monta o metadado a partir da demo parseada e da
// sequência renderizada. Só kills DO jogador escolhido dentro da
// janela do clip, ordenadas por offset.
func buildClipMeta(entry LibraryEntry, seq sequences.Sequence, playerSteamID, playerName string) ClipMeta {
	meta := ClipMeta{
		Version: 1,
		Map:     entry.Summary.Map,
		Player:  playerName,
		Round:   seq.Round,
	}
	if entry.Summary.TickRate > 0 {
		meta.Duration = float64(seq.EndTick-seq.StartTick) / entry.Summary.TickRate
	}
	nameOf := map[string]string{}
	for _, p := range entry.Summary.Players {
		nameOf[p.SteamID] = p.Name
		if p.SteamID == playerSteamID {
			meta.HasPlayerStats = true
			meta.PlayerKills, meta.PlayerDeaths, meta.PlayerAssists = p.Kills, p.Deaths, p.Assists
			// Placar final: WinnerTeam é team1 (terminou de CT) /
			// team2 (terminou de T), e Player.Team também é o lado
			// final — o placar sai do ponto de vista do jogador.
			// Sem lado conhecido ou sem rounds decididos, sem
			// placar (nunca inventar).
			if p.Team == "CT" || p.Team == "T" {
				mine, theirs := "team1", "team2"
				if p.Team == "T" {
					mine, theirs = "team2", "team1"
				}
				for _, r := range entry.Summary.Rounds {
					switch r.WinnerTeam {
					case mine:
						meta.TeamScore++
					case theirs:
						meta.OpponentScore++
					}
				}
				meta.HasScore = meta.TeamScore+meta.OpponentScore > 0
			}
		}
	}
	if meta.Player == "" {
		meta.Player = nameOf[playerSteamID]
	}
	if entry.Summary.TickRate <= 0 {
		return meta
	}
	for _, k := range entry.Summary.Kills {
		if k.AttackerSteamID != playerSteamID {
			continue
		}
		if k.Tick < seq.StartTick || k.Tick > seq.EndTick {
			continue
		}
		meta.Kills = append(meta.Kills, ClipKillMeta{
			Offset:   float64(k.Tick-seq.StartTick) / entry.Summary.TickRate,
			Weapon:   k.Weapon,
			Headshot: k.Headshot,
			Victim:   nameOf[k.VictimSteamID],
		})
	}
	sort.Slice(meta.Kills, func(i, j int) bool { return meta.Kills[i].Offset < meta.Kills[j].Offset })
	return meta
}

// writeClipMeta grava o sidecar ao lado do clip. Falha aqui nunca
// derruba o render — quem chama só avisa no log.
func writeClipMeta(clipPath string, meta ClipMeta) error {
	b, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return err
	}
	tmp := clipMetaPath(clipPath) + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, clipMetaPath(clipPath))
}

// readClipMeta lê o sidecar; ok=false se não existir ou estiver
// inválido (clip antigo/avulso — compilação degrada sem ele).
func readClipMeta(clipPath string) (ClipMeta, bool) {
	b, err := os.ReadFile(clipMetaPath(clipPath))
	if err != nil {
		return ClipMeta{}, false
	}
	var meta ClipMeta
	if err := json.Unmarshal(b, &meta); err != nil || meta.Version != 1 {
		return ClipMeta{}, false
	}
	return meta, true
}

// anchorKill escolhe a kill âncora do clip: a de maior valor
// (headshot pesa, kill mais tarde desempata — em multi-kill a
// última é o clímax). Devolve o offset e um "peso" do clip para
// decidir onde o drop da música cai. ok=false sem kills.
func anchorKill(meta ClipMeta) (offset float64, weight float64, ok bool) {
	if len(meta.Kills) == 0 {
		return 0, 0, false
	}
	best := 0
	bestScore := math.Inf(-1)
	for i, k := range meta.Kills {
		score := float64(i) // mais tarde = maior
		if k.Headshot {
			score += 2
		}
		if score > bestScore {
			best, bestScore = i, score
		}
	}
	weight = float64(len(meta.Kills))
	for _, k := range meta.Kills {
		if k.Headshot {
			weight += 0.5
		}
	}
	return meta.Kills[best].Offset, weight, true
}

// audioPeakOffset é o fallback para clip sem metadado: o instante
// do transiente mais forte do áudio (provável tiro da kill), por
// RMS em janelas de 10 ms com salto sobre a média anterior.
// Aproximado por natureza — usado só como âncora e avisado no log.
func audioPeakOffset(samples []float32, sampleRate int) (float64, bool) {
	win := sampleRate / 100 // 10 ms
	n := len(samples) / win
	if n < 100 {
		return 0, false
	}
	rms := make([]float64, n)
	for i := 0; i < n; i++ {
		sum := 0.0
		for _, s := range samples[i*win : (i+1)*win] {
			sum += float64(s) * float64(s)
		}
		rms[i] = math.Sqrt(sum / float64(win))
	}
	bestAt, bestScore := -1, 0.0
	for i := 50; i < n; i++ { // ignora o primeiro 0,5 s
		before := 0.0
		for j := i - 20; j < i; j++ {
			before += rms[j]
		}
		before /= 20
		// Salto absoluto + relativo: tiro é alto E súbito.
		score := rms[i] * (rms[i] / (before + 0.02))
		if score > bestScore {
			bestAt, bestScore = i, score
		}
	}
	if bestAt < 0 || rms[bestAt] < 0.05 {
		return 0, false
	}
	return float64(bestAt*win) / float64(sampleRate), true
}

func clipAudioPeak(ctx context.Context, clipPath string) (float64, bool) {
	samples, err := decodePCM(ctx, clipPath, 16000)
	if err != nil {
		return 0, false
	}
	return audioPeakOffset(samples, 16000)
}

// clipMetaSummary é o que a listagem de clips mostra (selo de
// sincronização disponível).
func clipMetaSummary(clipPath string) (hasMeta bool, kills int) {
	meta, ok := readClipMeta(clipPath)
	if !ok {
		return false, 0
	}
	return true, len(meta.Kills)
}
