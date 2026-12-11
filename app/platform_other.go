//go:build !windows

package main

import "os/exec"

// Non-Windows stubs so the backend compiles and tests on Linux.
// The shipped app targets Windows, where CS2/HLAE live.
func detectCS2() string         { return "" }
func cs2PIDs() map[int]bool     { return map[int]bool{} }
func killPID(pid int)           {}
func hideWindow(cmd *exec.Cmd)  {}
func shortPath(p string) string { return p }
