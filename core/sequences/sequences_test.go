package sequences

import (
	"reflect"
	"testing"
)

const (
	player = "76561198000000001"
	other  = "76561198000000002"
	rate   = 64.0 // ticks per second; defaults: pre 320, post 192, multi 512, merge 128
	dur    = 140762
)

func kills(ticks ...int) []Kill {
	ks := make([]Kill, len(ticks))
	for i, t := range ticks {
		ks[i] = Kill{Tick: t, AttackerSteamID: player, Round: 1}
	}
	return ks
}

func TestSingleKill(t *testing.T) {
	seqs := Generate(kills(10000), player, rate, dur, DefaultOptions())
	want := []Sequence{{
		ID: "seq-001", Type: "kill", PlayerSteamID: player, Round: 1,
		StartTick: 10000 - 320, EndTick: 10000 + 192,
		Events: []int{10000}, Enabled: true,
	}}
	if !reflect.DeepEqual(seqs, want) {
		t.Fatalf("got %+v, want %+v", seqs, want)
	}
}

func TestMultiKillWithinThreshold(t *testing.T) {
	// Kills 8s apart exactly (512 ticks) group into one multi-kill.
	seqs := Generate(kills(10000, 10512, 11024), player, rate, dur, DefaultOptions())
	if len(seqs) != 1 || seqs[0].Type != "multi-kill" || len(seqs[0].Events) != 3 {
		t.Fatalf("got %+v", seqs)
	}
	if seqs[0].StartTick != 10000-320 || seqs[0].EndTick != 11024+192 {
		t.Fatalf("window = %d..%d", seqs[0].StartTick, seqs[0].EndTick)
	}
}

func TestKillsBeyondMultiThresholdStaySeparate(t *testing.T) {
	// 20s apart: no grouping, no merge.
	seqs := Generate(kills(10000, 10000+20*64), player, rate, dur, DefaultOptions())
	if len(seqs) != 2 || seqs[0].Type != "kill" || seqs[1].Type != "kill" {
		t.Fatalf("got %+v", seqs)
	}
}

func TestMergeByOverlap(t *testing.T) {
	// 9s apart: beyond the 8s multi-kill gap, but the -5s/+3s windows
	// still overlap, so they merge into one sequence.
	seqs := Generate(kills(10000, 10000+9*64), player, rate, dur, DefaultOptions())
	if len(seqs) != 1 || len(seqs[0].Events) != 2 || seqs[0].Type != "multi-kill" {
		t.Fatalf("got %+v", seqs)
	}
}

func TestMergeByProximity(t *testing.T) {
	// Windows end/start 1s apart (< 2s merge gap): kills 9s+... window
	// span is 8s, so kills 9s apart overlap; use custom windows to
	// isolate proximity: pre 1s, post 1s, multi gap 1s, merge gap 2s.
	// Kills 3.5s apart -> windows 1.5s apart -> merge.
	opts := Options{PreSeconds: 1, PostSeconds: 1, MultiKillGapSeconds: 1, MergeGapSeconds: 2}
	seqs := Generate(kills(10000, 10000+224), player, rate, dur, opts)
	if len(seqs) != 1 || len(seqs[0].Events) != 2 {
		t.Fatalf("proximity merge: got %+v", seqs)
	}
	// Kills 5s apart -> windows 3s apart (>= 2s) -> no merge.
	seqs = Generate(kills(10000, 10000+320), player, rate, dur, opts)
	if len(seqs) != 2 {
		t.Fatalf("no merge expected: got %+v", seqs)
	}
}

func TestClampToDemoBounds(t *testing.T) {
	seqs := Generate(kills(100, dur-50), player, rate, dur, DefaultOptions())
	if len(seqs) != 2 {
		t.Fatalf("got %+v", seqs)
	}
	if seqs[0].StartTick != 0 {
		t.Fatalf("start not clamped: %d", seqs[0].StartTick)
	}
	if seqs[1].EndTick != dur {
		t.Fatalf("end not clamped: %d", seqs[1].EndTick)
	}
}

func TestOrderingDedupAndOtherPlayers(t *testing.T) {
	ks := []Kill{
		{Tick: 30000, AttackerSteamID: player},
		{Tick: 10000, AttackerSteamID: player},
		{Tick: 10000, AttackerSteamID: player}, // duplicate
		{Tick: 10064, AttackerSteamID: other},  // someone else's kill
		{Tick: 20000, AttackerSteamID: player},
	}
	seqs := Generate(ks, player, rate, dur, DefaultOptions())
	if len(seqs) != 3 {
		t.Fatalf("got %+v", seqs)
	}
	for i, want := range []int{10000, 20000, 30000} {
		if len(seqs[i].Events) != 1 || seqs[i].Events[0] != want {
			t.Fatalf("seq %d events = %v, want [%d]", i, seqs[i].Events, want)
		}
	}
}

func TestNoKills(t *testing.T) {
	if seqs := Generate(nil, player, rate, dur, DefaultOptions()); len(seqs) != 0 {
		t.Fatalf("got %+v", seqs)
	}
	if seqs := Generate(kills(10000), other, rate, dur, DefaultOptions()); len(seqs) != 0 {
		t.Fatalf("got %+v", seqs)
	}
}

func TestEveryKillInExactlyOneSequenceNoOverlap(t *testing.T) {
	ks := kills(1000, 1400, 5000, 5600, 6200, 20000, 20500, 90000, 140000)
	seqs := Generate(ks, player, rate, dur, DefaultOptions())
	count := make(map[int]int)
	prevEnd := -1
	for _, s := range seqs {
		if s.StartTick < 0 || s.EndTick > dur || s.StartTick > s.EndTick {
			t.Fatalf("window out of bounds: %+v", s)
		}
		if s.StartTick <= prevEnd {
			t.Fatalf("sequences overlap or unordered at %+v", s)
		}
		prevEnd = s.EndTick
		for _, e := range s.Events {
			count[e]++
		}
	}
	for _, k := range ks {
		if count[k.Tick] != 1 {
			t.Fatalf("kill %d appears %d times", k.Tick, count[k.Tick])
		}
	}
}
