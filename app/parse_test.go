package main

import (
	"os"
	"testing"
)

// Integration check against a real demo, opt-in via env var so CI and
// other machines without the file still pass:
//
//	CS2CLIPEI_TEST_DEMO=/path/to/demo.dem go test -run TestParseRealDemo
func TestParseRealDemo(t *testing.T) {
	path := os.Getenv("CS2CLIPEI_TEST_DEMO")
	if path == "" {
		t.Skip("CS2CLIPEI_TEST_DEMO not set")
	}
	s, err := parseDemo(path)
	if err != nil {
		t.Fatal(err)
	}
	if s.Map == "" || len(s.Players) == 0 || len(s.Kills) == 0 || len(s.Rounds) == 0 {
		t.Fatalf("incomplete summary: map=%q players=%d kills=%d rounds=%d",
			s.Map, len(s.Players), len(s.Kills), len(s.Rounds))
	}
	t.Logf("map=%s rounds=%d kills=%d top=%s %d/%d entityId=%d", s.Map, len(s.Rounds), len(s.Kills),
		s.Players[0].Name, s.Players[0].Kills, s.Players[0].Deaths, s.Players[0].EntityID)
	if s.Players[0].EntityID <= 0 {
		t.Fatal("top player EntityID not captured (needed for mirv_script_spec_lock)")
	}
}
