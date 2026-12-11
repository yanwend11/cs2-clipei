// Package sequences turns a player's kills into clip sequences.
//
// Rules (MVP section 6, all configurable): a kill clip spans PreSeconds
// before to PostSeconds after the kill tick; kills by the same player at
// most MultiKillGapSeconds apart form one multi-kill sequence; windows
// that overlap or sit less than MergeGapSeconds apart are merged. No
// sequence starts before tick 0 or ends past the demo duration, and the
// result is ordered by tick with no duplicates.
package sequences

import (
	"fmt"
	"math"
	"sort"
)

// Kill is the subset of a DemoSummary kill this package needs.
type Kill struct {
	Tick            int    `json:"tick"`
	AttackerSteamID string `json:"attackerSteamId"`
	Round           int    `json:"round"`
}

// Sequence is one clip window, per the MVP data contract.
type Sequence struct {
	ID            string `json:"id"`
	Type          string `json:"type"` // "kill" or "multi-kill"
	PlayerSteamID string `json:"playerSteamId"`
	Round         int    `json:"round"` // round of the first included kill
	StartTick     int    `json:"startTick"`
	EndTick       int    `json:"endTick"`
	Events        []int  `json:"events"` // ticks of the included kills
	Enabled       bool   `json:"enabled"`
}

// Options holds the configurable windows, in seconds.
type Options struct {
	PreSeconds          float64 // window before the (first) kill
	PostSeconds         float64 // window after the (last) kill
	MultiKillGapSeconds float64 // max gap between kills in one multi-kill
	MergeGapSeconds     float64 // merge windows closer than this
}

// DefaultOptions returns the MVP section 6 defaults.
func DefaultOptions() Options {
	return Options{
		PreSeconds:          5,
		PostSeconds:         3,
		MultiKillGapSeconds: 8,
		MergeGapSeconds:     2,
	}
}

// Generate builds the ordered clip sequences for one player from the
// demo's kills. Kills by other players are ignored.
func Generate(kills []Kill, playerSteamID string, tickRate float64, durationTicks int, opts Options) []Sequence {
	pre := secondsToTicks(opts.PreSeconds, tickRate)
	post := secondsToTicks(opts.PostSeconds, tickRate)
	multiGap := secondsToTicks(opts.MultiKillGapSeconds, tickRate)
	mergeGap := secondsToTicks(opts.MergeGapSeconds, tickRate)

	// The player's kill ticks, sorted and deduplicated.
	seen := make(map[int]bool)
	roundByTick := make(map[int]int)
	var ticks []int
	for _, k := range kills {
		if k.AttackerSteamID != playerSteamID || seen[k.Tick] {
			continue
		}
		seen[k.Tick] = true
		roundByTick[k.Tick] = k.Round
		ticks = append(ticks, k.Tick)
	}
	sort.Ints(ticks)
	if len(ticks) == 0 {
		return []Sequence{}
	}

	// Group into multi-kills: consecutive kills at most multiGap apart.
	type window struct {
		start, end int
		events     []int
	}
	var windows []window
	group := []int{ticks[0]}
	flush := func() {
		windows = append(windows, window{
			start:  group[0] - pre,
			end:    group[len(group)-1] + post,
			events: append([]int(nil), group...),
		})
	}
	for _, t := range ticks[1:] {
		if t-group[len(group)-1] <= multiGap {
			group = append(group, t)
		} else {
			flush()
			group = []int{t}
		}
	}
	flush()

	// Merge windows that overlap or sit less than mergeGap apart.
	merged := []window{windows[0]}
	for _, w := range windows[1:] {
		last := &merged[len(merged)-1]
		if w.start-last.end < mergeGap {
			if w.end > last.end {
				last.end = w.end
			}
			last.events = append(last.events, w.events...)
		} else {
			merged = append(merged, w)
		}
	}

	seqs := make([]Sequence, 0, len(merged))
	for i, w := range merged {
		start := max(w.start, 0)
		end := min(w.end, durationTicks)
		typ := "kill"
		if len(w.events) > 1 {
			typ = "multi-kill"
		}
		seqs = append(seqs, Sequence{
			ID:            fmt.Sprintf("seq-%03d", i+1),
			Type:          typ,
			PlayerSteamID: playerSteamID,
			Round:         roundByTick[w.events[0]],
			StartTick:     start,
			EndTick:       end,
			Events:        w.events,
			Enabled:       true,
		})
	}
	return seqs
}

func secondsToTicks(seconds, tickRate float64) int {
	return int(math.Round(seconds * tickRate))
}
