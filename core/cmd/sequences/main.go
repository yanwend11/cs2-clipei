// Command sequences reads a DemoSummary JSON (from cmd/parse) and emits
// the clip sequences for one player, per the MVP data contract.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/yanwend11/cs2-clipei/core/sequences"
)

type player struct {
	SteamID string `json:"steamId"`
	Name    string `json:"name"`
}

type summary struct {
	SchemaVersion int              `json:"schemaVersion"`
	Map           string           `json:"map"`
	TickRate      float64          `json:"tickRate"`
	DurationTicks int              `json:"durationTicks"`
	Players       []player         `json:"players"`
	Kills         []sequences.Kill `json:"kills"`
}

type output struct {
	SchemaVersion int                  `json:"schemaVersion"`
	Map           string               `json:"map"`
	Player        string               `json:"player"`
	PlayerSteamID string               `json:"playerSteamId"`
	TickRate      float64              `json:"tickRate"`
	Sequences     []sequences.Sequence `json:"sequences"`
}

func main() {
	summaryPath := flag.String("summary", "", "path to DemoSummary JSON")
	playerFlag := flag.String("player", "", "player name or SteamID")
	outPath := flag.String("out", "", "output path (default: stdout)")
	def := sequences.DefaultOptions()
	pre := flag.Float64("pre", def.PreSeconds, "seconds before the (first) kill")
	post := flag.Float64("post", def.PostSeconds, "seconds after the (last) kill")
	multiGap := flag.Float64("multi-gap", def.MultiKillGapSeconds, "max seconds between kills in a multi-kill")
	mergeGap := flag.Float64("merge-gap", def.MergeGapSeconds, "merge windows closer than this many seconds")
	flag.Parse()

	if *summaryPath == "" || *playerFlag == "" {
		fmt.Fprintln(os.Stderr, "usage: sequences -summary demo-summary.json -player <name|steamId> [-out file]")
		os.Exit(2)
	}

	data, err := os.ReadFile(*summaryPath)
	if err != nil {
		fatal(err)
	}
	var sum summary
	if err := json.Unmarshal(data, &sum); err != nil {
		fatal(fmt.Errorf("parsing summary: %w", err))
	}

	var found *player
	for i := range sum.Players {
		p := &sum.Players[i]
		if p.SteamID == *playerFlag || strings.EqualFold(p.Name, *playerFlag) {
			found = p
			break
		}
	}
	if found == nil {
		names := make([]string, len(sum.Players))
		for i, p := range sum.Players {
			names[i] = p.Name
		}
		fatal(fmt.Errorf("player %q not found; players: %s", *playerFlag, strings.Join(names, ", ")))
	}

	opts := sequences.Options{
		PreSeconds:          *pre,
		PostSeconds:         *post,
		MultiKillGapSeconds: *multiGap,
		MergeGapSeconds:     *mergeGap,
	}
	seqs := sequences.Generate(sum.Kills, found.SteamID, sum.TickRate, sum.DurationTicks, opts)

	out := output{
		SchemaVersion: 1,
		Map:           sum.Map,
		Player:        found.Name,
		PlayerSteamID: found.SteamID,
		TickRate:      sum.TickRate,
		Sequences:     seqs,
	}
	encoded, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		fatal(err)
	}
	encoded = append(encoded, '\n')
	if *outPath == "" {
		os.Stdout.Write(encoded)
		return
	}
	if err := os.WriteFile(*outPath, encoded, 0o644); err != nil {
		fatal(err)
	}
	fmt.Fprintf(os.Stderr, "%d sequences for %s written to %s\n", len(seqs), found.Name, *outPath)
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "sequences:", err)
	os.Exit(1)
}
