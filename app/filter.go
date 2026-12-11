package main

import "github.com/yanwend11/cs2-clipei/core/sequences"

// roundKills counts the player's kills in each round.
func roundKills(kills []Kill, playerSteamID string) map[int]int {
	out := map[int]int{}
	for _, k := range kills {
		if k.AttackerSteamID == playerSteamID && k.AttackerSteamID != k.VictimSteamID {
			out[k.Round]++
		}
	}
	return out
}

// filterSequences applies the Biblioteca filters: selected rounds
// (empty = all), minimum kills the player got in the clip's round, and
// minimum kills inside the clip itself.
func filterSequences(seqs []sequences.Sequence, kills []Kill, playerSteamID string, f SequenceFilter) []sequences.Sequence {
	perRound := roundKills(kills, playerSteamID)
	selected := map[int]bool{}
	for _, r := range f.Rounds {
		selected[r] = true
	}
	out := []sequences.Sequence{}
	for _, s := range seqs {
		if len(selected) > 0 && !selected[s.Round] {
			continue
		}
		if f.MinKillsPerRound > 0 && perRound[s.Round] < f.MinKillsPerRound {
			continue
		}
		if f.MinKillsPerClip > 0 && len(s.Events) < f.MinKillsPerClip {
			continue
		}
		out = append(out, s)
	}
	return out
}
