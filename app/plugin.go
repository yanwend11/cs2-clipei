package main

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Plugin POV (experimental, modo seguro): a DLL própria do cs2-clipei é
// injetada no CS2 como 2º -hookDllPath do HLAE customLoader, atrás da
// opção "Plugin POV (experimental)" (desligada por padrão). Etapa 1
// validou o carregamento no PC do Yan; nesta etapa a DLL registra o
// comando de console cs2clipei_pov <0|1|status> (estado guardado
// para a etapa 3), ainda sem mudar a HUD. Fonte em
// plugin/src/cs2clipei_pov.cpp, plano em
// plugin/PLAN.md. Uso restrito a reprodução de demo com -insecure.

//go:embed plugin/cs2clipei_pov.dll
var povPluginDLL []byte

// povPluginSHA256 is the expected hash of the embedded DLL. It is
// checked against the embedded bytes and against the extracted file
// before every launch, so a corrupted/tampered DLL never gets
// injected. Update it whenever plugin/build.sh regenerates the DLL.
const povPluginSHA256 = "d72f5e20c197515140b7dacaf3cdfb7aaa0db91a7de58330dc71708a7ace3d60"

const povPluginVersion = "cs2clipei-pov 0.2.3 (modo seguro: sem registro de comando)"

// povCommandResponseNeedle is the prefix of the plugin command's
// console reply, searched in console.log after the session to
// confirm cs2clipei_pov answered inside CS2.
const povCommandResponseNeedle = "cs2clipei-pov 0.2.3: estado="

func povPluginDir() string {
	return filepath.Join(toolsDir(), "plugin")
}

func povPluginPath() string {
	return filepath.Join(povPluginDir(), "cs2clipei_pov.dll")
}

func povPluginLogPath() string {
	return filepath.Join(povPluginDir(), "cs2clipei_pov.log")
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// ensurePovPlugin extracts the embedded DLL to the tools folder
// (first use, or when the file on disk diverges) and verifies its
// SHA-256. Returns the DLL path and its hash.
func ensurePovPlugin() (string, string, error) {
	if got := sha256Hex(povPluginDLL); got != povPluginSHA256 {
		return "", "", fmt.Errorf("DLL do plugin embutida com hash inesperado (%s); reinstale o cs2-clipei", got)
	}
	path := povPluginPath()
	if b, err := os.ReadFile(path); err == nil && sha256Hex(b) == povPluginSHA256 {
		return path, povPluginSHA256, nil
	}
	if err := os.MkdirAll(povPluginDir(), 0o755); err != nil {
		return "", "", err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, povPluginDLL, 0o644); err != nil {
		return "", "", err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return "", "", err
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return "", "", err
	}
	if got := sha256Hex(b); got != povPluginSHA256 {
		return "", "", fmt.Errorf("DLL do plugin extraída com hash inesperado (%s) em %s", got, path)
	}
	return path, povPluginSHA256, nil
}

// pluginLogOffset returns the current size of the plugin log (0 when
// it does not exist yet), to be captured before launching CS2.
func pluginLogOffset() int64 {
	if info, err := os.Stat(povPluginLogPath()); err == nil {
		return info.Size()
	}
	return 0
}

// readPluginLogSince returns the plugin log lines written after the
// given offset — i.e. the load evidence from the session just run.
func readPluginLogSince(offset int64) []string {
	b, err := os.ReadFile(povPluginLogPath())
	if err != nil || int64(len(b)) <= offset {
		return nil
	}
	var lines []string
	for _, line := range strings.Split(string(b[offset:]), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}
