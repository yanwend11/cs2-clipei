//go:build windows

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"golang.org/x/sys/windows/registry"
)

// detectCS2 finds cs2.exe via the Steam registry keys and
// libraryfolders.vdf. Read-only.
func detectCS2() string {
	var steamPaths []string
	for _, key := range []struct {
		root registry.Key
		path string
		name string
	}{
		{registry.CURRENT_USER, `Software\Valve\Steam`, "SteamPath"},
		{registry.LOCAL_MACHINE, `SOFTWARE\WOW6432Node\Valve\Steam`, "InstallPath"},
		{registry.LOCAL_MACHINE, `SOFTWARE\Valve\Steam`, "InstallPath"},
	} {
		k, err := registry.OpenKey(key.root, key.path, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		v, _, err := k.GetStringValue(key.name)
		k.Close()
		if err == nil && v != "" {
			steamPaths = append(steamPaths, filepath.FromSlash(v))
		}
	}
	// Common fallbacks.
	steamPaths = append(steamPaths,
		`C:\Program Files (x86)\Steam`,
		`C:\Program Files\Steam`,
	)
	seen := map[string]bool{}
	for _, sp := range steamPaths {
		if seen[sp] {
			continue
		}
		seen[sp] = true
		if p := cs2InLibrary(sp); p != "" {
			return p
		}
		vdf, err := os.ReadFile(filepath.Join(sp, "steamapps", "libraryfolders.vdf"))
		if err != nil {
			continue
		}
		for _, lib := range parseLibraryFolders(string(vdf)) {
			if p := cs2InLibrary(lib); p != "" {
				return p
			}
		}
	}
	return ""
}

// cs2PIDs returns the PIDs of running cs2.exe processes.
func cs2PIDs() map[int]bool {
	out := map[int]bool{}
	cmd := exec.Command("tasklist", "/FI", "IMAGENAME eq cs2.exe", "/FO", "CSV", "/NH")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	b, err := cmd.Output()
	if err != nil {
		return out
	}
	for _, line := range strings.Split(string(b), "\n") {
		parts := strings.Split(line, ",")
		if len(parts) < 2 {
			continue
		}
		pidStr := strings.Trim(parts[1], `" `)
		if pid, err := strconv.Atoi(pidStr); err == nil {
			out[pid] = true
		}
	}
	return out
}

func killPID(pid int) {
	cmd := exec.Command("taskkill", "/PID", strconv.Itoa(pid), "/F")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	_ = cmd.Run()
}

func hideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
}

// cs2InLibrary devolve o cs2.exe dentro de uma biblioteca Steam,
// ou "" se não estiver lá. Só Windows usa (detectCS2).
func cs2InLibrary(lib string) string {
	p := filepath.Join(lib, "steamapps", "common", "Counter-Strike Global Offensive", "game", "bin", "win64", "cs2.exe")
	if fileExists(p) {
		return p
	}
	return ""
}
