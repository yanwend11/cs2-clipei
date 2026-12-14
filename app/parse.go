package main

import (
	"context"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"

	demoinfocs "github.com/markus-wa/demoinfocs-golang/v6/pkg/demoinfocs"
	"github.com/markus-wa/demoinfocs-golang/v6/pkg/demoinfocs/common"
	"github.com/markus-wa/demoinfocs-golang/v6/pkg/demoinfocs/events"
	"github.com/markus-wa/demoinfocs-golang/v6/pkg/demoinfocs/msg"
)

// isPseudoPlayer reconhece slots que não são jogadores da partida:
// o gravador da demo e o operador/caster do GOTV (comum em demos da
// FACEIT, onde aparece como um "jogador" extra com 0/1/0). Eles não
// entram na lista de jogadores da Biblioteca.
func isPseudoPlayer(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "demorecorder", "operator", "gotv", "spectator":
		return true
	}
	return false
}

// winnerTeamIdentity devolve a identidade do time vencedor do round:
// "A" é o time que começou de CT, "B" o que começou de T. swapped
// indica se os lados já foram trocados (halftime/overtime).
func winnerTeamIdentity(winnerSide string, swapped bool) string {
	if winnerSide == "" {
		return ""
	}
	// Lado CT sem troca = A; lado CT depois da troca = B.
	if (winnerSide == "CT") != swapped {
		return "A"
	}
	return "B"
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

// parseDemo reads a CS2 .dem and returns the DemoSummary contract.
// Same logic validated in the core spike (core/cmd/parse).
func parseDemo(path string) (DemoSummary, error) {
	f, err := os.Open(path)
	if err != nil {
		return DemoSummary{}, err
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
		if pl.EntityID > 0 {
			out.EntityID = pl.EntityID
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
	swapped := false // lados trocados em relação ao início (halftime/OT)

	// Warmup/knife rounds precede MatchStart; drop everything before it.
	p.RegisterEventHandler(func(events.MatchStart) {
		rounds = nil
		kills = nil
		currentRound = 0
		swapped = false
		for _, pl := range players {
			pl.Kills, pl.Deaths, pl.Assists = 0, 0, 0
		}
	})
	p.RegisterEventHandler(func(events.RoundStart) {
		currentRound++
		rounds = append(rounds, Round{Number: currentRound, StartTick: p.CurrentFrame()})
	})
	p.RegisterEventHandler(func(events.TeamSideSwitch) {
		swapped = !swapped
	})
	p.RegisterEventHandler(func(e events.RoundEnd) {
		if len(rounds) == 0 {
			return
		}
		r := &rounds[len(rounds)-1]
		r.EndTick = p.CurrentFrame()
		r.Winner = teamName(e.Winner)
		r.WinnerTeam = winnerTeamIdentity(r.Winner, swapped)
	})
	p.RegisterEventHandler(func(e events.Kill) {
		killer := ensure(e.Killer)
		victim := ensure(e.Victim)
		k := Kill{Tick: p.CurrentFrame(), Headshot: e.IsHeadshot, Round: currentRound,
			PenetratedObjects: e.PenetratedObjects, NoScope: e.NoScope,
			ThroughSmoke: e.ThroughSmoke, AttackerBlind: e.AttackerBlind,
			Airborne: e.Killer != nil && e.Killer.IsAirborne()}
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
		if assister := ensure(e.Assister); assister != nil &&
			(killer == nil || assister.SteamID != killer.SteamID) {
			k.AssisterSteamID = assister.SteamID
			k.AssistedFlash = e.AssistedFlash
			assister.Assists++
		}
		// Posições para o mapa de kills: pawn do atacante e da vítima
		// neste tick. Vítima pode já estar morta no evento — o pawn
		// continua existindo com a posição da morte. Zero (sem pawn)
		// vira HasPos=false e a UI ignora o ponto.
		if e.Killer != nil {
			k.AttackerTeam = teamName(e.Killer.Team)
			pos := e.Killer.Position()
			k.AttackerX, k.AttackerY, k.AttackerZ = pos.X, pos.Y, pos.Z
		}
		if e.Victim != nil {
			k.VictimTeam = teamName(e.Victim.Team)
			pos := e.Victim.Position()
			k.VictimX, k.VictimY, k.VictimZ = pos.X, pos.Y, pos.Z
		}
		k.HasPos = (k.AttackerX != 0 || k.AttackerY != 0) && (k.VictimX != 0 || k.VictimY != 0)
		kills = append(kills, k)
	})

	if err := p.ParseToEnd(context.Background()); err != nil {
		return DemoSummary{}, fmt.Errorf("parse: %w", err)
	}
	for _, pl := range p.GameState().Participants().All() {
		if pl.SteamID64 == 0 {
			continue
		}
		ensure(pl)
	}

	// WinnerTeam sai como team1/team2 relativos aos lados FINAIS
	// (team1 terminou de CT), para o placar casar com os grupos
	// CT/T de jogadores, que também são os lados finais. Sem troca
	// (ou número par de trocas), A terminou de CT; com troca, B.
	for i := range rounds {
		switch rounds[i].WinnerTeam {
		case "A":
			rounds[i].WinnerTeam = map[bool]string{false: "team1", true: "team2"}[swapped]
		case "B":
			rounds[i].WinnerTeam = map[bool]string{false: "team2", true: "team1"}[swapped]
		}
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
		// Fora pseudo-jogadores (DemoRecorder/Operator) e registros
		// sem SteamID (só nome, criados por kills do mundo etc.).
		if isPseudoPlayer(pl.Name) || strings.HasPrefix(pl.SteamID, "name:") {
			continue
		}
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
	return summary, nil
}
