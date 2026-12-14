// Command parse reads a CS2 demo (.dem) and emits the cs2-clipei
// DemoSummary JSON (schemaVersion 1, see ../../MVP.md section 5).
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strconv"

	demoinfocs "github.com/markus-wa/demoinfocs-golang/v6/pkg/demoinfocs"
	"github.com/markus-wa/demoinfocs-golang/v6/pkg/demoinfocs/common"
	"github.com/markus-wa/demoinfocs-golang/v6/pkg/demoinfocs/events"
	"github.com/markus-wa/demoinfocs-golang/v6/pkg/demoinfocs/msg"
)

type Player struct {
	SteamID string `json:"steamId"`
	Name    string `json:"name"`
	Team    string `json:"team"`
	Kills   int    `json:"kills"`
	Deaths  int    `json:"deaths"`
}

type Round struct {
	Number    int    `json:"number"`
	StartTick int    `json:"startTick"`
	EndTick   int    `json:"endTick"`
	Winner    string `json:"winner"`
}

type Kill struct {
	Tick              int    `json:"tick"`
	AttackerSteamID   string `json:"attackerSteamId"`
	VictimSteamID     string `json:"victimSteamId"`
	Weapon            string `json:"weapon"`
	Headshot          bool   `json:"headshot"`
	PenetratedObjects int    `json:"penetratedObjects"`
	NoScope           bool   `json:"noScope"`
	ThroughSmoke      bool   `json:"throughSmoke"`
	AttackerBlind     bool   `json:"attackerBlind"`
	Airborne          bool   `json:"airborne"` // inferido do estado no tick
	Round             int    `json:"round"`
}

type DemoSummary struct {
	SchemaVersion int      `json:"schemaVersion"`
	DemoPath      string   `json:"demoPath"`
	Map           string   `json:"map"`
	TickRate      float64  `json:"tickRate"`
	DurationTicks int      `json:"durationTicks"`
	Players       []Player `json:"players"`
	Rounds        []Round  `json:"rounds"`
	Kills         []Kill   `json:"kills"`
}

func teamName(t common.Team) string {
	switch t {
	case common.TeamCounterTerrorists:
		return "CT"
	case common.TeamTerrorists:
		return "T"
	default:
		return ""
	}
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: parse <demo.dem>")
		os.Exit(2)
	}
	path := os.Args[1]
	f, err := os.Open(path)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer f.Close()

	p := demoinfocs.NewParser(f)
	defer p.Close()

	players := map[string]*Player{}
	ensure := func(pl *common.Player) *Player {
		if pl == nil {
			return nil
		}
		id := strconv.FormatUint(pl.SteamID64, 10)
		if pl.SteamID64 == 0 {
			id = "name:" + pl.Name
		}
		out, ok := players[id]
		if !ok {
			out = &Player{SteamID: id}
			players[id] = out
		}
		if pl.Name != "" {
			out.Name = pl.Name
		}
		if tn := teamName(pl.Team); tn != "" {
			out.Team = tn
		}
		return out
	}

	mapName := ""
	p.RegisterNetMessageHandler(func(m *msg.CSVCMsg_ServerInfo) {
		if m.GetMapName() != "" {
			mapName = m.GetMapName()
		}
	})

	var rounds []Round
	var kills []Kill
	currentRound := 0

	debug := os.Getenv("CS2_DEBUG") != ""
	// Warmup/knife rounds precede MatchStart; drop everything recorded
	// before it so rounds and player stats cover the match only.
	p.RegisterEventHandler(func(events.MatchStart) {
		if debug {
			fmt.Fprintln(os.Stderr, "MatchStart", p.CurrentFrame())
		}
		rounds = nil
		kills = nil
		currentRound = 0
		for _, pl := range players {
			pl.Kills, pl.Deaths = 0, 0
		}
	})
	p.RegisterEventHandler(func(events.AnnouncementMatchStarted) {
		if debug {
			fmt.Fprintln(os.Stderr, "AnnouncementMatchStarted", p.CurrentFrame())
		}
	})
	p.RegisterEventHandler(func(events.RoundStart) {
		currentRound++
		rounds = append(rounds, Round{Number: currentRound, StartTick: p.CurrentFrame()})
	})
	p.RegisterEventHandler(func(e events.RoundEnd) {
		if len(rounds) == 0 {
			return
		}
		r := &rounds[len(rounds)-1]
		r.EndTick = p.CurrentFrame()
		r.Winner = teamName(e.Winner)
	})
	p.RegisterEventHandler(func(e events.Kill) {
		killer := ensure(e.Killer)
		victim := ensure(e.Victim)
		k := Kill{
			Tick:              p.CurrentFrame(),
			Headshot:          e.IsHeadshot,
			PenetratedObjects: e.PenetratedObjects,
			NoScope:           e.NoScope,
			ThroughSmoke:      e.ThroughSmoke,
			AttackerBlind:     e.AttackerBlind,
			Airborne:          e.Killer != nil && e.Killer.IsAirborne(),
			Round:             currentRound,
		}
		if e.Weapon != nil {
			k.Weapon = e.Weapon.String()
		}
		if killer != nil {
			k.AttackerSteamID = killer.SteamID
			if victim == nil || killer.SteamID != victim.SteamID {
				killer.Kills++
			}
		}
		if victim != nil {
			k.VictimSteamID = victim.SteamID
			victim.Deaths++
		}
		kills = append(kills, k)
	})

	if err := p.ParseToEnd(context.Background()); err != nil {
		fmt.Fprintln(os.Stderr, "parse:", err)
		os.Exit(1)
	}

	// Final participant sweep: catches players who never killed/died and
	// refreshes names/teams to their end-of-match values.
	for _, pl := range p.GameState().Participants().All() {
		if pl.SteamID64 == 0 { // e.g. DemoRecorder pseudo-player
			continue
		}
		ensure(pl)
	}

	summary := DemoSummary{
		SchemaVersion: 1,
		DemoPath:      path,
		Map:           mapName,
		TickRate:      p.TickRate(),
		DurationTicks: p.CurrentFrame(),
		Rounds:        rounds,
		Kills:         kills,
	}
	for _, pl := range players {
		summary.Players = append(summary.Players, *pl)
	}
	sort.Slice(summary.Players, func(i, j int) bool {
		if summary.Players[i].Kills != summary.Players[j].Kills {
			return summary.Players[i].Kills > summary.Players[j].Kills
		}
		return summary.Players[i].Name < summary.Players[j].Name
	})
	if summary.Rounds == nil {
		summary.Rounds = []Round{}
	}
	if summary.Kills == nil {
		summary.Kills = []Kill{}
	}
	if summary.Players == nil {
		summary.Players = []Player{}
	}

	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(summary); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
