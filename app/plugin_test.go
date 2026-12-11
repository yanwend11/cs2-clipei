package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yanwend11/cs2-clipei/core/sequences"
)

// Etapa 1 do plugin POV: com a opção desligada a linha de lançamento
// é idêntica à de antes; ligada, entra o 2º -hookDllPath depois do
// AfxHookSource2 e antes do -programPath.
func TestHlaeArgsWithPovPlugin(t *testing.T) {
	s := normalizeSettings(Settings{Width: 1280, Height: 720})
	off := hlaeArgs(`C:\tools\hlae\x64\AfxHookSource2.dll`, "", `C:\Steam\cs2.exe`, `C:\jobs\mmcfg`, s)
	if strings.Count(strings.Join(off, " "), "-hookDllPath") != 1 {
		t.Errorf("sem plugin: esperado 1 -hookDllPath, args=%q", off)
	}
	on := hlaeArgs(`C:\tools\hlae\x64\AfxHookSource2.dll`, `C:\tools\plugin\cs2clipei_pov.dll`, `C:\Steam\cs2.exe`, `C:\jobs\mmcfg`, s)
	want := []string{
		"-customLoader", "-noGui", "-autoStart", "-noConfig",
		"-hookDllPath", `C:\tools\hlae\x64\AfxHookSource2.dll`,
		"-hookDllPath", `C:\tools\plugin\cs2clipei_pov.dll`,
		"-programPath", `C:\Steam\cs2.exe`,
		"-cmdLine", "-steam -insecure +sv_lan 1 -console -condebug -novid -fullscreen -w 1280 -h 720 -afxDisableSteamStorage +exec cs2clipei_render",
		"-addEnv", `USRLOCALCSGO=C:\jobs\mmcfg`,
	}
	if len(on) != len(want) {
		t.Fatalf("com plugin: args=%q want=%q", on, want)
	}
	for i := range want {
		if on[i] != want[i] {
			t.Errorf("com plugin: args[%d]=%q want=%q", i, on[i], want[i])
		}
	}
}

// A DLL embutida tem que casar com o hash pinado, e a extração para a
// pasta de ferramentas tem que produzir arquivo idêntico (e reparar
// um arquivo divergente).
func TestEnsurePovPluginExtractsAndVerifies(t *testing.T) {
	if got := sha256Hex(povPluginDLL); got != povPluginSHA256 {
		t.Fatalf("hash da DLL embutida = %s, pinado = %s (regenere com plugin/build.sh e atualize povPluginSHA256)", got, povPluginSHA256)
	}
	tmp := t.TempDir()
	t.Setenv("LOCALAPPDATA", tmp)
	path, hash, err := ensurePovPlugin()
	if err != nil {
		t.Fatalf("ensurePovPlugin: %v", err)
	}
	if hash != povPluginSHA256 {
		t.Errorf("hash retornado = %s", hash)
	}
	if want := filepath.Join(tmp, "cs2-clipei", "tools", "plugin", "cs2clipei_pov.dll"); path != want {
		t.Errorf("path = %s, want %s", path, want)
	}
	b, err := os.ReadFile(path)
	if err != nil || sha256Hex(b) != povPluginSHA256 {
		t.Fatalf("arquivo extraído diverge: err=%v", err)
	}
	// Arquivo corrompido é reparado na próxima chamada.
	if err := os.WriteFile(path, []byte("lixo"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ensurePovPlugin(); err != nil {
		t.Fatalf("ensurePovPlugin reparo: %v", err)
	}
	b, _ = os.ReadFile(path)
	if sha256Hex(b) != povPluginSHA256 {
		t.Errorf("reparo não restaurou a DLL")
	}
}

// A evidência de carregamento é lida só do trecho novo do log.
func TestReadPluginLogSince(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("LOCALAPPDATA", tmp)
	if _, _, err := ensurePovPlugin(); err != nil {
		t.Fatal(err)
	}
	if got := readPluginLogSince(pluginLogOffset()); got != nil {
		t.Errorf("sem log: %q", got)
	}
	old := "2026-12-11 08:00:00 plugin carregado: antigo (pid 1)\r\n"
	if err := os.WriteFile(povPluginLogPath(), []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}
	at := pluginLogOffset()
	f, err := os.OpenFile(povPluginLogPath(), os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("2026-12-11 08:30:00 plugin carregado: " + povPluginVersion + " (pid 42)\r\n"); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	lines := readPluginLogSince(at)
	if len(lines) != 1 || !strings.Contains(lines[0], "pid 42") {
		t.Errorf("linhas novas = %q", lines)
	}
}

// Etapa 2 do plugin POV: com a opção ligada o cfg consulta
// `cs2clipei_pov status` após o load da demo (tick 48, antes do
// seek/record); desligada, o comando nem aparece no cfg.
func TestCfgPovPluginStatus(t *testing.T) {
	seqs := []sequences.Sequence{
		{ID: "seq-001", Round: 1, StartTick: 10000, EndTick: 10500, Events: []int{10200}, Enabled: true},
	}
	off := buildBatchRenderCfg(`C:\demos\match.dem`, "jogador", "76561198000000001", 5,
		`cs2clipei-record/batch-1`, seqs, normalizeSettings(Settings{}))
	if strings.Contains(off, "cs2clipei_pov") {
		t.Errorf("sem plugin o cfg não deveria citar cs2clipei_pov:\n%s", off)
	}
	on := buildBatchRenderCfg(`C:\demos\match.dem`, "jogador", "76561198000000001", 5,
		`cs2clipei-record/batch-1`, seqs, normalizeSettings(Settings{PovPlugin: true}))
	want := `mirv_cmd addAtTick 48 "echo CS2CLIPEI_POV_STATUS; cs2clipei_pov status"`
	if !strings.Contains(on, want) {
		t.Errorf("com plugin o cfg deveria conter %q:\n%s", want, on)
	}
	if strings.Index(on, want) > strings.Index(on, "CS2CLIPEI_CLIP_START 1") {
		t.Errorf("status do plugin tem que vir antes do primeiro record")
	}
	if strings.Contains(on, "cs2clipei_pov 1") {
		t.Errorf("etapa 2 não liga o POV ainda, só consulta status")
	}
}

// A resposta do comando é procurada no console.log fresco da sessão;
// log antigo (sessão anterior) nunca conta como evidência.
func TestFindConsoleLogLinePovResponse(t *testing.T) {
	dir := t.TempDir()
	plan := renderPlan{CfgRoot: dir}
	logPath := filepath.Join(dir, "console.log")
	content := "linha qualquer\ncs2clipei-pov 0.2.1: estado=off, etapa 2 (comando) - HUD ainda nao muda (registrado)\noutra linha\n"
	if err := os.WriteFile(logPath, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	line, found := findConsoleLogLine(plan, time.Now(), povCommandResponseNeedle)
	if !strings.Contains(line, "estado=off") || found != logPath {
		t.Errorf("resposta não detectada: line=%q found=%q", line, found)
	}
	// Sessão "futura": o arquivo é anterior ao lançamento, não conta.
	if line, _ := findConsoleLogLine(plan, time.Now().Add(2*time.Hour), povCommandResponseNeedle); line != "" {
		t.Errorf("log antigo não deveria contar, achou %q", line)
	}
}

// v0.2.1: GPU encoder preflight mapping (fallback to x264 happens in
// runBatch when the test encode fails).
func TestGPUEncoderCodec(t *testing.T) {
	cases := map[string]string{"nvenc": "h264_nvenc", "amf": "h264_amf", "qsv": "h264_qsv", "x264": "", "": ""}
	for in, want := range cases {
		if got := gpuEncoderCodec(in); got != want {
			t.Errorf("gpuEncoderCodec(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestKeysOfSorted(t *testing.T) {
	got := keysOf(map[int]bool{308: true, 15192: true, 3864: true})
	want := []int{308, 3864, 15192}
	if len(got) != len(want) {
		t.Fatalf("keysOf = %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("keysOf = %v, want %v", got, want)
		}
	}
}
