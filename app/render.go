package main

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/yanwend11/cs2-clipei/core/sequences"
)

// accountID converts a SteamID64 to the 32-bit account id used by
// spec_lock_to_accountid.
func accountID(steamID string) string {
	n, err := strconv.ParseUint(steamID, 10, 64)
	if err != nil || n < 76561197960265728 {
		return ""
	}
	return strconv.FormatUint(n-76561197960265728, 10)
}

func cfgQuote(s string) string {
	return strings.ReplaceAll(s, `"`, "")
}

// hudCommands returns the console commands for the HUD preset.
//
// Why POV used to still show the spectator HUD: the old preset only
// turned the HUD on (cl_drawhud 1). Spectator-only elements (binds and
// stats under the player cards, vote panel, all-players square radar,
// TrueView status) stayed, and the commands ran once before the demo
// loaded. Now the spectator elements are explicitly disabled and the
// whole set is re-applied after load and before every record start
// (see buildBatchRenderCfg). Commands are documented CS2 convars:
// cl_draw_only_deathnotices (crosshair+killfeed only),
// cl_drawhud_force_* (force radar/deathnotices/teamid on/off),
// cl_spec_show_bindings, cl_spec_stats, cl_drawhud_specvote,
// cl_radar_show_all_players_when_spectating,
// cl_radar_square_when_spectating, cl_observercrosshair,
// spec_show_xray, cl_trueview_show_status, plus HLAE's
// mirv_panorama to hide the TrueView row and mirv_endofmatch.
// Limitation: the spectator player cards themselves have no reliable
// convar; if they still appear, that is documented in the LEIA-ME.
func hudCommands(s Settings) []string {
	if s.MirvPov {
		// mirv_pov (fork WangChuDi/advancedfx) gerencia a HUD/radar/
		// CVars de POV e salva/restaura o estado ao desligar. Não
		// reaplicar o preset de espectador por cima a cada record:
		// os panelstyle de opacidade e os convars de radar/loadout
		// brigariam com o estado que o fork restaura.
		//
		// v0.3.1 (teste real do Yan, 2026-12-11): o fork NÃO cobre a
		// barra de controle da demo nem os convars de espectador —
		// quem usa manualmente esconde a barra com demoui. Sem
		// demo_ui_mode 0 (padrão do jogo é 2 = barra completa), a
		// timeline/controles da demo foram gravados no vídeo, mesmo
		// com vida/munição/radar de POV funcionando. Os convars
		// abaixo são os que o fork não gerencia (ele só ajusta
		// radar/trueview/build info) e não brigam com o estado que
		// ele salva/restaura: barra da demo fora, binds/stats/vote
		// de espectador fora, HUD ligada.
		cmds := []string{"mirv_cvar_unlock_sv_cheats", "sv_cheats 1",
			"demo_ui_mode 0",
			"cl_spec_show_bindings 0",
			"cl_spec_stats 0",
			"cl_drawhud_specvote 0",
			"cl_trueview_show_status 0",
			"cl_drawhud 1",
			"cl_draw_only_deathnotices 0",
			"cl_observercrosshair 1",
			"cl_hud_telemetry_frametime_show 0",
			"cl_hud_telemetry_ping_show 0",
			"cl_hud_telemetry_net_misdelivery_show 0",
			"cl_hud_telemetry_serverrecvmargin_graph_show 0",
			"r_show_build_info 0",
			"mirv_endofmatch 1",
		}
		if s.Xray {
			cmds = append(cmds, "spec_show_xray 1")
		} else {
			cmds = append(cmds, "spec_show_xray 0")
		}
		// Efeitos visuais valem nos dois modos; nenhum mexe no
		// estado de HUD/CVars que o fork salva/restaura.
		return append(cmds, visualCommands(s)...)
	}
	cmds := []string{"mirv_cvar_unlock_sv_cheats", "sv_cheats 1"}
	// Spectator-only elements off in every preset: none of this is
	// part of what the player saw.
	cmds = append(cmds,
		// v0.3.1: sem isto a barra de controle da demo (timeline,
		// Round, Quit) é gravada no vídeo — padrão do jogo é
		// demo_ui_mode 2 (barra completa). Vale para todos os modos.
		"demo_ui_mode 0",
		"cl_spec_show_bindings 0",
		"cl_spec_stats 0",
		"cl_drawhud_specvote 0",
		"cl_radar_show_all_players_when_spectating 0",
		"cl_radar_square_when_spectating 0",
		"cl_trueview_show_status 0",
		// v0.1.7: replicable part of the CS Chrono "Demo like POV"
		// setup, from static string evidence in its core/plugin:
		// telemetry/build overlays off. The POV HUD itself there is
		// their own in-game plugin (mirv_pov_plugin, registered by
		// server.dll) — not a console command and not replicable
		// without a plugin; see LEIA-ME limitation.
		"cl_hud_telemetry_frametime_show 0",
		"cl_hud_telemetry_ping_show 0",
		"cl_hud_telemetry_net_misdelivery_show 0",
		"cl_hud_telemetry_serverrecvmargin_graph_show 0",
		"r_show_build_info 0",
		"mirv_panorama panelstyle panelId=trueview_row opacity=0",
		// Spectator overlay panels (player cards / bars). Panel ids
		// from CS2 Panorama HUD layout (HudSpectator in hud.xml);
		// mirv_panorama only sets opacity and is a no-op for a panel
		// that does not exist in the current build, so listing the
		// known ids is safe. This is best-effort: Valve can rename
		// panels in an update (documented in LEIA-ME).
		"mirv_panorama panelstyle panelId=HudSpectator opacity=0",
		"mirv_panorama panelstyle panelId=HudSpecPlayer opacity=0",
		"mirv_panorama panelstyle panelId=spectator opacity=0",
	)
	switch s.HudPreset {
	case "clean":
		cmds = append(cmds, "cl_drawhud 1", "cl_draw_only_deathnotices 1",
			"cl_drawhud_force_radar -1", "cl_drawhud_force_teamid_overhead -1",
			"cl_observercrosshair 1")
	case "none":
		cmds = append(cmds, "cl_draw_only_deathnotices 0", "cl_drawhud 0",
			"cl_drawhud_force_radar -1", "cl_drawhud_force_teamid_overhead -1")
	default: // pov — igual ao que o jogador via
		cmds = append(cmds, "cl_drawhud 1", "cl_draw_only_deathnotices 0",
			"cl_drawhud_force_radar 0", "cl_drawhud_force_teamid_overhead 0",
			"cl_observercrosshair 1",
			// Player-like radar/loadout (also in CS Chrono strings):
			// centered round radar instead of the spectator square,
			// weapon loadout visible like in game, kill assists on.
			"cl_radar_always_centered 1", "cl_radar_square_always 0",
			"cl_showloadout 1", "mp_display_kill_assists 1")
	}
	if s.Killfeed && s.HudPreset != "none" {
		cmds = append(cmds, "cl_drawhud_force_deathnotices 0")
	} else {
		cmds = append(cmds, "cl_drawhud_force_deathnotices -1")
	}
	if s.Xray {
		cmds = append(cmds, "spec_show_xray 1")
	} else {
		cmds = append(cmds, "spec_show_xray 0")
	}
	cmds = append(cmds, "mirv_endofmatch 1")
	return append(cmds, visualCommands(s)...)
}

// colorParamsFilter marca o frame como BT.709 (TV range): sem
// isso o MP4 sai sem tags de cor e o YouTube/player pode
// interpretar como BT.601, lavando a imagem. As flags de saída
// -colorspace/-color_* sozinhas não gravam primaries/trc no
// x264; o setparams no filtro grava (verificado com ffprobe).
const colorParamsFilter = "setparams=range=tv:color_primaries=bt709:color_trc=bt709:colorspace=bt709"

// encoderPreset is the FFmpeg video-encoder fragment for the settings.
func encoderPreset(s Settings) string {
	crf := map[string]int{"leve": 23, "equilibrada": 18, "alta": 16, "maxima": 14}[s.Quality]
	if crf == 0 {
		crf = 18
	}
	// v0.1.7 speed: the game already renders at s.Width x s.Height,
	// so an identity lanczos scale only burned encode time on every
	// frame (recording is frame-by-frame; encode speed IS demo
	// speed). Keep just the pixel-format conversion.
	vf := "format=yuv420p," + colorParamsFilter
	if g := colorGradeFilter(s); g != "" {
		vf = g + "," + vf
	}
	return "-vf " + vf + " " + encoderCodecArgs(s)
}

// encoderCodecArgs is só o codec/qualidade, sem -vf: o mux com
// input overlay compõe via -filter_complex e não pode receber -vf
// junto (e a correção de cor já foi aplicada na gravação).
func encoderCodecArgs(s Settings) string {
	crf := map[string]int{"leve": 23, "equilibrada": 18, "alta": 16, "maxima": 14}[s.Quality]
	if crf == 0 {
		crf = 18
	}
	// Tags BT.709 + keyframe a cada 2 s (recomendação de upload
	// do YouTube): sem tag, player/YouTube pode interpretar a cor
	// como BT.601 e lavar a imagem; GOP de 2 s facilita o
	// re-encode e o seek. Custo de tamanho pequeno.
	fps := s.FPS
	if fps <= 0 {
		fps = 60
	}
	tags := fmt.Sprintf(" -g %d -colorspace bt709 -color_primaries bt709 -color_trc bt709", fps*2)
	switch s.Encoder {
	case "nvenc":
		return fmt.Sprintf("-c:v h264_nvenc -preset p5 -profile:v high -rc vbr -cq %d -b:v 0", crf) + tags
	case "amf":
		q := "balanced"
		if s.Quality == "leve" || s.Quality == "equilibrada" {
			q = "speed"
		}
		return fmt.Sprintf("-c:v h264_amf -quality %s -rc cqp -qp_i %d -qp_p %d", q, crf, crf) + tags
	case "qsv":
		return fmt.Sprintf("-c:v h264_qsv -preset faster -global_quality %d", crf) + tags
	default:
		// Faster x264 presets at the same CRF: slightly larger files,
		// much faster frame-by-frame recording (v0.1.7).
		preset := map[string]string{"leve": "veryfast", "equilibrada": "fast", "alta": "fast", "maxima": "medium"}[s.Quality]
		if preset == "" {
			preset = "fast"
		}
		return fmt.Sprintf("-c:v libx264 -preset %s -profile:v high -crf %d", preset, crf) + tags
	}
}

// gpuEncoderCodec maps a settings encoder to its FFmpeg codec name.
func gpuEncoderCodec(encoder string) string {
	switch encoder {
	case "nvenc":
		return "h264_nvenc"
	case "amf":
		return "h264_amf"
	case "qsv":
		return "h264_qsv"
	}
	return ""
}

// testGPUEncoder encodes one synthetic frame with the chosen GPU
// encoder using the HLAE FFmpeg. A broken/absent GPU encoder (no
// NVIDIA card, old driver, session limit) otherwise only surfaces
// as an empty record folder after a full CS2 session. Returns the
// FFmpeg output tail on failure for the job log.
func testGPUEncoder(ctx context.Context, encoder, ffmpegPath string) (bool, string) {
	codec := gpuEncoderCodec(encoder)
	if codec == "" {
		return true, ""
	}
	tctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(tctx, ffmpegPath,
		"-hide_banner", "-loglevel", "error",
		"-f", "lavfi", "-i", "testsrc=size=320x240:rate=1",
		"-frames:v", "1", "-c:v", codec, "-f", "null", "-")
	hideWindow(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return false, strings.TrimSpace(string(out)) + " (" + err.Error() + ")"
	}
	return true, ""
}

// estimateMB estimates the final MP4 size for the UI/log. Rough
// bits-per-pixel model; only an estimate.
func estimateMB(s Settings, seconds float64) float64 {
	bpp := map[string]float64{"leve": 0.06, "equilibrada": 0.10, "alta": 0.14, "maxima": 0.20}[s.Quality]
	if bpp == 0 {
		bpp = 0.10
	}
	ow, oh := outputSize(s)
	bits := float64(ow*oh*s.FPS) * bpp * seconds
	return bits / 8 / 1048576
}

// specCommand builds the camera-lock command chain.
//
// v0.1.5: mirv_script_spec_lock was REMOVED. On the real-PC v0.1.4
// console.log it issued "spec_player 7" every frame — 24,406 times
// in one session, with 24,406 "WARNING: Command buffer full...
// ignoring!" lines. A flooded command buffer can swallow the HUD
// and record commands scheduled at the same ticks, which matches
// the spectator HUD staying on screen. spec_lock_to_accountid +
// one spec_player per prepare point (after seek, before record)
// keeps the lock without the spam; the v0.1.4 log proves spec_player
// itself works on the current build (TrueView locked on the player).
func specCommand(playerName, playerSteamID string, playerEntityID int) string {
	spec := []string{}
	if acc := accountID(playerSteamID); acc != "" {
		spec = append(spec, "spec_lock_to_accountid "+acc)
	}
	// spec_player by entity slot (entityId+1 is the userId the HLAE
	// snippet used; log shows "spec_player 7" locking correctly),
	// falling back to a bare player name token. No quotes: this chain
	// is embedded in quoted mirv_cmd strings.
	if playerEntityID > 0 {
		spec = append(spec, fmt.Sprintf("spec_player %d", playerEntityID+1))
	} else if playerName != "" && !strings.ContainsAny(playerName, " \t\";") {
		spec = append(spec, "spec_player "+playerName)
	}
	spec = append(spec, "spec_mode 1")
	return strings.Join(spec, "; ")
}

// clipRecordDir is the per-clip recording folder inside the batch
// record dir: clip01, clip02, ... (no name collisions between clips).
func clipRecordDir(recordDir string, i int) string {
	return filepath.Join(recordDir, fmt.Sprintf("clip%02d", i+1))
}

// cleanRecordName enforces the record-name invariant learned from
// the v0.1.4 console.log: relative, forward slashes, no drive colon,
// no spaces, no quotes — anything else breaks inside mirv_cmd.
func cleanRecordName(name string) string {
	name = strings.ReplaceAll(name, `\`, "/")
	name = strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_', r == '/':
			return r
		default:
			return -1
		}
	}, name)
	return strings.Trim(name, "/")
}

// buildBatchRenderCfg returns ONE CS2 console config that records every
// selected clip in a single CS2/HLAE session (user requirement: no
// closing/reopening the game per clip).
//
// Scheduling design (mirv_cmd addAtTick, absolute demo ticks):
//   - Clips are sorted by start tick, so every seek moves FORWARD;
//     already-passed scheduled commands never re-trigger.
//   - Tick 64 (after demo load): HUD + seek to just before clip 1.
//     Scheduling pre-load was the old seek bug (gototick ignored /
//     mirv_cmd cleared on load), so playdemo stays last.
//   - Per clip: spec lock + HUD re-applied before the clip and at
//     record start; record name points at the clip's own folder;
//     record end at the clip's end tick.
//   - Between clips: if the next clip starts more than 512 ticks
//     after the previous ends, seek forward to start-256 at the
//     previous end tick; if clips are close, just keep playing
//     (seeking back would re-trigger the previous clip's commands).
//   - After the last clip: record end, unlock spec, quit. A safety
//     quit is scheduled 30s of demo time later; the Go watchdog also
//     applies. Echo markers land in console.log for diagnosis.
//
// recordSegment é uma janela gravável com a própria câmera
// (comando spec): clip principal usa o jogador; segmento de POV
// do inimigo (victim.go) usa a vítima da kill, logo depois do
// clip principal na mesma sessão.
type recordSegment struct {
	Seq  sequences.Sequence
	Spec string
	// Victim marca o replay do POV do inimigo; ParentID é o ID
	// do clip principal dono do segmento (no principal, o
	// próprio ID).
	Victim     bool
	ParentID   string
	VictimName string
	KillTick   int
	// Dono do clip principal (v0.45.0, seleção multi-jogador):
	// nome p/ arquivo/log/metadado e steam p/ overlay/skins.
	PlayerName    string
	PlayerSteamID string
}

func buildBatchRenderCfg(demoPath, playerName, playerSteamID string, playerEntityID int, recordName string, seqs []sequences.Sequence, s Settings) string {
	spec := specCommand(playerName, playerSteamID, playerEntityID)
	segs := make([]recordSegment, len(seqs))
	for i, seq := range seqs {
		segs[i] = recordSegment{Seq: seq, Spec: spec}
	}
	return buildSegmentsRenderCfg(demoPath, recordName, segs, s)
}

// scheduleCmds agenda comandos num tick via mirv_cmd, em linhas
// curtas (< ~512 chars, sem aspas aninhadas — ver o comentário
// de regressão em buildSegmentsRenderCfg).
func scheduleCmds(b *strings.Builder, tick int, cmds []string) {
	chunk := []string{}
	chunkLen := 0
	flush := func() {
		if len(chunk) == 0 {
			return
		}
		fmt.Fprintf(b, "mirv_cmd addAtTick %d \"%s\"\n", tick, strings.Join(chunk, "; "))
		chunk, chunkLen = nil, 0
	}
	for _, c := range cmds {
		if chunkLen+len(c)+2 > 340 {
			flush()
		}
		chunk = append(chunk, c)
		chunkLen += len(c) + 2
	}
	flush()
}

// prepareAt reaplica HUD + trava de câmera (spec) num tick e,
// quando dado, o nome de gravação do segmento.
func prepareAt(b *strings.Builder, tick int, nameCmd, spec string, s Settings) {
	scheduleCmds(b, tick, append(append([]string{}, hudCommands(s)...), spec))
	if nameCmd != "" {
		fmt.Fprintf(b, "mirv_cmd addAtTick %d \"%s\"\n", tick, nameCmd)
	}
}

// writeCfgSetup escreve o cabeçalho comum da sessão: HUD
// imediata, mirv_streams (screen recording direto para MP4),
// mirv_cmd clear e o setup reagendado pós-load no tick 32.
func writeCfgSetup(b *strings.Builder, segmentCount int, s Settings) {
	hud := hudCommands(s)
	b.WriteString("// Gerado pelo cs2-clipei - gravacao de demo, nao usar em partida.\n")
	ow, oh := outputSize(s)
	fmt.Fprintf(b, "// Sessao unica: %d clip(s), HUD %s, gravacao %dx%d@%d, saida %dx%d, %s.\n", segmentCount, s.HudPreset, s.Width, s.Height, s.FPS, ow, oh, s.DisplayMode)
	if s.MirvPov {
		b.WriteString("// HUD POV via mirv_pov (fork WangChuDi/advancedfx, AGPL-3.0-only).\n")
	}
	b.WriteString("echo CS2CLIPEI_CFG_START\n")
	b.WriteString("mirv_cvar_unhide_all\n")
	for _, c := range hud {
		b.WriteString(c + "\n")
	}
	b.WriteString("engine_no_focus_sleep 0\n")
	// v0.1.4: use the documented screen-recording path, NOT the
	// primitive multiple-streams system. Until v0.1.3 the cfg did
	// "record screen enabled 0" + "mirv_streams add normal clip";
	// on the real-PC test the demo seeked through every clip and
	// quit cleanly, but no MP4/TGA/WAV was written anywhere in the
	// record folder. Screen recording is the wiki's main flow
	// (Source2:mirv_streams): enabled 1 + record fps/name +
	// afxDefault preset + record start/end, and it captures the
	// HUD exactly as displayed, which is what the POV preset sets.
	// Motion blur (v0.11.0): sampler do mirv_streams (wiki
	// Source2:mirv_streams, seção screen recording). record fps
	// vira o fps de ENTRADA (amostragem 300/600/900) e o preset
	// sampler mistura os frames gerando o clip no fps de saída
	// (settings edit ... fps). O encode FFmpeg continua só no fps
	// final; o custo é render frame-a-frame proporcional à
	// amostragem. Áudio: startMovieWav é a cadeia separada, com a
	// duração do tempo de demo — mux inalterado. Desligado, o cfg
	// é byte a byte o de antes.
	recordFPS := s.FPS
	afxPreset := "cs2clipei"
	if motionBlurActive(s) {
		recordFPS = s.MotionBlur
		afxPreset = "cs2clipeiBlur"
	}
	b.WriteString("mirv_streams record screen enabled 1\n")
	fmt.Fprintf(b, "mirv_streams record fps %d\n", recordFPS)
	b.WriteString("mirv_streams record startMovieWav 1\n")
	// Direct-to-MP4 via FFmpeg preset: no giant TGA sequence on disk.
	// Syntax per advancedfx wiki Source2:mirv_streams (single
	// backslash before the file name, as in the official examples).
	// The preset only works if ffmpeg.exe exists in
	// <hlae>/ffmpeg/bin — ensured before launch (ensureHlaeFFmpeg).
	fmt.Fprintf(b, "mirv_streams settings add ffmpeg cs2clipei \"%s {QUOTE}{AFX_STREAM_PATH}\\video.mp4{QUOTE}\"\n", recordingEncoderPreset(s))
	if motionBlurActive(s) {
		b.WriteString("mirv_streams settings add sampler cs2clipeiBlur\n")
		b.WriteString("mirv_streams settings edit cs2clipeiBlur settings cs2clipei\n")
		fmt.Fprintf(b, "mirv_streams settings edit cs2clipeiBlur fps %d\n", s.FPS)
		b.WriteString("mirv_streams settings edit cs2clipeiBlur method rectangle\n")
		b.WriteString("mirv_streams settings edit cs2clipeiBlur exposure 0.65\n")
		b.WriteString("mirv_streams settings edit cs2clipeiBlur strength 1\n")
	}
	fmt.Fprintf(b, "mirv_streams settings edit afxDefault settings %s\n", afxPreset)
	b.WriteString("mirv_cmd clear\n")
	// Re-apply the recording setup after the demo loads (tick 32,
	// before the tick-64 seek): whether mirv_streams state set in
	// the menu survives playdemo is not documented, and the v0.1.3
	// symptom (seeks/quit ran, nothing recorded) is exactly what a
	// reset on load would produce. settings add is not repeated
	// (duplicate-name error); edit re-points afxDefault at the
	// preset created above.
	fmt.Fprintf(b, "mirv_cmd addAtTick 32 \"echo CS2CLIPEI_RECORD_SETUP; mirv_streams record screen enabled 1; mirv_streams record fps %d; mirv_streams record startMovieWav 1; mirv_streams settings edit afxDefault settings %s\"\n", recordFPS, afxPreset)
}

func buildSegmentsRenderCfg(demoPath, recordName string, segments []recordSegment, s Settings) string {
	demo := strings.ReplaceAll(cfgQuote(demoPath), `\`, "/")
	sortedSegs := append([]recordSegment{}, segments...)
	sort.Slice(sortedSegs, func(i, j int) bool { return sortedSegs[i].Seq.StartTick < sortedSegs[j].Seq.StartTick })
	sorted := make([]sequences.Sequence, len(sortedSegs))
	for i, sg := range sortedSegs {
		sorted[i] = sg.Seq
	}

	// Regression (v0.1.0-v0.1.1, batch never loaded the demo): the
	// expanded HUD chain was repeated inline in every mirv_cmd line,
	// making each line ~764 chars with nested unescaped quotes
	// (spec_player "name", record name "C:/Users/<name with
	// space>/..."). Source console commands are limited to ~512
	// chars and a quote unequivocally ends a token, so those lines
	// were discarded/mangled; and with 6 clips the cfg reached
	// ~19.7 KB with playdemo as the very last line, so any cfg
	// truncation lost exactly the playdemo and CS2 sat in the menu.
	// Fix: define short aliases once, keep every cfg line well
	// under 512 chars, no nested quotes (record paths use the
	// space-free short path), and split the cfg into chained parts
	// (see splitCfg) so playdemo is never beyond a size limit.
	// v0.1.3: HUD/spec are scheduled INLINE, chunked across several
	// addAtTick lines at the same tick, instead of via aliases.
	// Whether a CS2 alias expands when HLAE executes a mirv_cmd
	// string is not documented; on the real-PC v0.1.2 test the demo
	// seeked through the clips but the spectator HUD stayed and no
	// clip file was produced, so nothing in the record path may
	// depend on alias expansion anymore. Each scheduled line stays
	// well under the ~512-char console limit and carries no nested
	// quotes; record start gets its own line so a failure in a
	// HUD/spec command can never swallow it.
	var b strings.Builder
	writeCfgSetup(&b, len(sorted), s)

	mirvPovEnabled := false
	for i, seq := range sorted {
		seekTick := seq.StartTick - 256 // ~4s de margem p/ carregar e travar
		if seekTick < 0 {
			seekTick = 0
		}
		// v0.1.5 (real-PC v0.1.4 console.log): an ABSOLUTE record
		// name inside a mirv_cmd addAtTick string breaks at the
		// drive colon — "C:\...\clip01" was recorded as relative
		// "C" under game\\bin\\win64 (takes take0013..take0016 in
		// bin\\win64\\C\\), so the app found its clip folders empty.
		// The record name is therefore RELATIVE and colon/space
		// free ("cs2clipei-record/<batch>/clip01"); HLAE writes it
		// under game\\bin\\win64 and prepareBatchRender points the
		// physical clip folders at exactly that place for
		// collection. cleanRecordName guarantees the invariant.
		nameCmd := "mirv_streams record name " + cleanRecordName(recordName) + fmt.Sprintf("/clip%02d", i+1)
		if i == 0 {
			prepareAt(&b, 64, "", sortedSegs[0].Spec, s)
			fmt.Fprintf(&b, "mirv_cmd addAtTick 64 \"demo_gototick %d; demo_resume\"\n", seekTick)
		}
		// Spec+HUD repeats between seek/previous end and record start.
		low := seekTick
		if i > 0 && sorted[i-1].EndTick > low {
			low = sorted[i-1].EndTick
		}
		for _, t := range []int{low + 32, seq.StartTick - 2} {
			if t > low && t < seq.StartTick {
				prepareAt(&b, t, nameCmd, sortedSegs[i].Spec, s)
				// mirv_pov: liga uma única vez, depois do primeiro
				// spec lock pós-seek e antes do primeiro record
				// start (o fork exige primeira pessoa no jogador
				// desejado; seek/troca de alvo têm limpeza própria
				// nele). Não repetir por clip: alguns efeitos só
				// aplicam no ciclo mirv_pov 0 -> 1.
				if s.MirvPov && i == 0 && t == low+32 && t >= 64 {
					fmt.Fprintf(&b, "mirv_cmd addAtTick %d \"%s\"\n", t, mirvPovEnableCommand(s))
					mirvPovEnabled = true
				}
			}
		}
		if s.MirvPov && i == 0 && !mirvPovEnabled {
			// Clip colado no início da demo: sem ponto pós-seek válido
			// antes do record; liga no tick 64, após o spec lock
			// inicial (a linha é agendada depois das do lock).
			fmt.Fprintf(&b, "mirv_cmd addAtTick 64 \"%s\"\n", mirvPovEnableCommand(s))
		}
		// v0.5.1 (relato do Yan): o fog/skybox parecia mudar de
		// clip para clip no batch. O jogo pode resetar o fog do
		// mapa no seek (demo_gototick recarrega o estado do
		// env_fog_controller) e na virada de round, depois dos
		// prepares pós-seek. Reaplicar os efeitos visuais no
		// próprio tick do record start, antes do record, garante
		// o mesmo preset em todos os clips.
		if vc := visualCommands(s); len(vc) > 0 {
			scheduleCmds(&b, seq.StartTick, vc)
		}
		fmt.Fprintf(&b, "mirv_cmd addAtTick %d \"%s\"\n", seq.StartTick, nameCmd)
		fmt.Fprintf(&b, "mirv_cmd addAtTick %d \"echo CS2CLIPEI_CLIP_START %d; mirv_streams record start\"\n", seq.StartTick, i+1)
		endCmd := fmt.Sprintf("echo CS2CLIPEI_CLIP_END %d; mirv_streams record end", i+1)
		if i+1 < len(sorted) {
			next := sorted[i+1]
			if next.StartTick-seq.EndTick > 512 {
				nextSeek := next.StartTick - 256
				endCmd += fmt.Sprintf("; demo_gototick %d; demo_resume", nextSeek)
			}
			// Close clips: no seek, playback continues into the next.
		} else {
			if s.MirvPov {
				// Desliga o POV (restaura estado/CVars) antes de sair.
				endCmd += "; echo CS2CLIPEI_MIRV_POV_OFF; mirv_pov 0"
			}
			endCmd += "; demo_pause; quit"
		}
		fmt.Fprintf(&b, "mirv_cmd addAtTick %d \"%s\"\n", seq.EndTick, endCmd)
	}
	if len(sorted) > 0 {
		fmt.Fprintf(&b, "mirv_cmd addAtTick %d \"quit\"\n", sorted[len(sorted)-1].EndTick+64*30)
	}
	b.WriteString("echo CS2CLIPEI_CFG_END\n")
	fmt.Fprintf(&b, "playdemo \"%s\"\n", demo)
	return b.String()
}

// cfgPart é um arquivo .cfg da sessão (nome sem caminho).
type cfgPart struct {
	name    string
	content string
}

// chainedSeekMargin é a margem de seek dos segmentos seguintes
// ao primeiro na sessão encadeada: ~2 s de demo para carregar o
// estado e travar a câmera no alvo antes do record start. O
// primeiro segmento usa 256 ticks (~4 s), como sempre.
const chainedSeekMargin = 128

func segmentSeekTick(seq sequences.Sequence, margin int) int {
	t := seq.StartTick - margin
	if t < 0 {
		t = 0
	}
	return t
}

// buildChainedSegmentCfgs gera UMA sessão com os segmentos na
// ordem dada (clip, POV de cada vítima, próximo clip…), mesmo
// quando um segmento volta no tempo da demo — o caso do POV do
// inimigo, cujo replay acontece em ticks que o clip principal
// já passou.
//
// Por que encadear cfgs em vez de agendar tudo de uma vez com
// mirv_cmd addAtTick: comandos agendados em ticks revisitados
// redisparariam ao voltar no tempo (record start/end do clip
// anterior no meio do replay da vítima). Então cada segmento
// tem a própria cfg: no fim de um segmento, o comando agendado
// faz record end, demo_pause, demo_gototick para o momento do
// próximo segmento e exec da cfg dele; essa cfg começa com
// mirv_cmd clear — apagando qualquer agendamento anterior — e
// só então agenda os comandos daquele segmento (spec da vítima
// ou do jogador, record start/end nos ticks certos) e dá
// demo_resume. Uma abertura só do CS2, sem job separado.
func buildChainedSegmentCfgs(demoPath, recordName string, segments []recordSegment, s Settings) []cfgPart {
	demo := strings.ReplaceAll(cfgQuote(demoPath), `\`, "/")
	mirvPovEnabled := false
	scheduleSegment := func(b *strings.Builder, i int) {
		seg := segments[i]
		seq := seg.Seq
		margin := chainedSeekMargin
		if i == 0 {
			margin = 256
		}
		seekTick := segmentSeekTick(seq, margin)
		// Record name relativo e sem dois-pontos/espaço, como no
		// caminho normal (v0.1.5: nome absoluto quebra no
		// mirv_cmd).
		nameCmd := "mirv_streams record name " + cleanRecordName(recordName) + fmt.Sprintf("/clip%02d", i+1)
		if i == 0 {
			prepareAt(b, 64, "", seg.Spec, s)
			fmt.Fprintf(b, "mirv_cmd addAtTick 64 \"demo_gototick %d; demo_resume\"\n", seekTick)
		}
		// Trava a câmera no alvo do segmento (jogador ou vítima)
		// depois do seek e de novo colado no record start.
		for _, t := range []int{seekTick + 16, seq.StartTick - 2} {
			if t > seekTick && t < seq.StartTick {
				prepareAt(b, t, nameCmd, seg.Spec, s)
				// mirv_pov: liga uma única vez, depois do primeiro
				// spec lock pós-seek (ver buildSegmentsRenderCfg);
				// a troca de alvo entre segmentos tem limpeza
				// própria no fork.
				if s.MirvPov && i == 0 && !mirvPovEnabled && t >= 64 {
					fmt.Fprintf(b, "mirv_cmd addAtTick %d \"%s\"\n", t, mirvPovEnableCommand(s))
					mirvPovEnabled = true
				}
			}
		}
		if s.MirvPov && i == 0 && !mirvPovEnabled {
			fmt.Fprintf(b, "mirv_cmd addAtTick 64 \"%s\"\n", mirvPovEnableCommand(s))
			mirvPovEnabled = true
		}
		// Efeitos visuais reaplicados no tick do record start
		// (o seek pode resetar fog/skybox — v0.5.1).
		if vc := visualCommands(s); len(vc) > 0 {
			scheduleCmds(b, seq.StartTick, vc)
		}
		fmt.Fprintf(b, "mirv_cmd addAtTick %d \"%s\"\n", seq.StartTick, nameCmd)
		label := fmt.Sprintf("CLIP %d", i+1)
		if seg.Victim {
			label = fmt.Sprintf("POV_INIMIGO %d", i+1)
		}
		fmt.Fprintf(b, "mirv_cmd addAtTick %d \"echo CS2CLIPEI_CLIP_START %d %s; mirv_streams record start\"\n", seq.StartTick, i+1, label)
		endCmd := fmt.Sprintf("echo CS2CLIPEI_CLIP_END %d; mirv_streams record end", i+1)
		if i+1 < len(segments) {
			nextSeek := segmentSeekTick(segments[i+1].Seq, chainedSeekMargin)
			// Pausa, volta (ou avança) para o momento do próximo
			// segmento e executa a cfg dele, que limpa os
			// agendamentos e agenda só os comandos dele.
			endCmd += fmt.Sprintf("; demo_pause; demo_gototick %d; exec cs2clipei_seg%02d", nextSeek, i+2)
		} else {
			if s.MirvPov {
				endCmd += "; echo CS2CLIPEI_MIRV_POV_OFF; mirv_pov 0"
			}
			endCmd += "; demo_pause; quit"
		}
		fmt.Fprintf(b, "mirv_cmd addAtTick %d \"%s\"\n", seq.EndTick, endCmd)
		if i+1 == len(segments) {
			// Quit de segurança se o endCmd não disparar.
			fmt.Fprintf(b, "mirv_cmd addAtTick %d \"quit\"\n", seq.EndTick+64*30)
		}
	}

	parts := make([]cfgPart, len(segments))
	var first strings.Builder
	writeCfgSetup(&first, len(segments), s)
	first.WriteString("// Sessao encadeada: clip + POV de cada vitima, mesma abertura do CS2.\n")
	if len(segments) > 0 {
		scheduleSegment(&first, 0)
	}
	first.WriteString("echo CS2CLIPEI_CFG_END\n")
	fmt.Fprintf(&first, "playdemo \"%s\"\n", demo)
	parts[0] = cfgPart{name: "cs2clipei_render.cfg", content: first.String()}
	for i := 1; i < len(segments); i++ {
		var b strings.Builder
		fmt.Fprintf(&b, "// Segmento %d/%d da sessao encadeada (gerado pelo cs2-clipei).\n", i+1, len(segments))
		fmt.Fprintf(&b, "echo CS2CLIPEI_SEG %d\n", i+1)
		// Apaga qualquer agendamento anterior antes de agendar
		// os comandos deste segmento: é o que impede record
		// start/end antigos de redispararem nos ticks
		// revisitados ao voltar no tempo.
		b.WriteString("mirv_cmd clear\n")
		scheduleSegment(&b, i)
		b.WriteString("demo_resume\n")
		parts[i] = cfgPart{name: fmt.Sprintf("cs2clipei_seg%02d.cfg", i+1), content: b.String()}
	}
	return parts
}

// splitCfg splits a generated cfg into chained parts of at most
// maxBytes each, breaking only at line boundaries. Part 1 is
// cs2clipei_render.cfg; each part ends with exec of the next, and
// playdemo (the last line) lands in the final part. This keeps
// every file far below any engine cfg-read limit no matter how
// many clips are selected (26 clips inline was ~20 KB before the
// alias fix; the split is belt-and-braces).
func splitCfg(cfg string, maxBytes int) []string {
	var parts []string
	var cur strings.Builder
	for _, line := range strings.SplitAfter(cfg, "\n") {
		if cur.Len() > 0 && cur.Len()+len(line) > maxBytes {
			parts = append(parts, cur.String())
			cur.Reset()
		}
		cur.WriteString(line)
	}
	if cur.Len() > 0 {
		parts = append(parts, cur.String())
	}
	return parts
}

// buildRenderCfg is the single-clip case of the batch cfg.
func buildRenderCfg(demoPath, playerName, playerSteamID string, playerEntityID int, recordName string, seq sequences.Sequence, s Settings) string {
	return buildBatchRenderCfg(demoPath, playerName, playerSteamID, playerEntityID, recordName, []sequences.Sequence{seq}, s)
}

// vconsolePort is the fixed TCP port CS2 (Source 2) listens on for
// VConsole. When it is taken — which happens in practice because this
// app's own WebView2 process may hold 29000 as the local port of an
// outbound HTTPS connection — CS2 shows a modal "VConComm failed to
// listen on port 29000" dialog and the render hangs.
//
// NOTE (regression v0.1.0 -> v0.1.1): do NOT try to move this port
// with a "-vconport <port>" launch option. That was added in the
// previous build and broke rendering entirely on a real PC: CS2
// opened without -insecure taking effect, HLAE did not appear and
// the demo never loaded. The official HLAE customLoader command line
// has no such option and there is no documented safe position for it
// in CS2, so the launch line stays exactly the one that worked and
// the port conflict is handled outside it: preflight check + wait
// below, plus the watchdog that detects the VConComm error in
// console.log and fails fast instead of hanging on the dialog.
const vconsolePort = 29000

// tcpPortFree reports whether port can currently be bound on all
// interfaces, the way CS2 listens for VConsole.
func tcpPortFree(port int) bool {
	ln, err := net.Listen("tcp", fmt.Sprintf("0.0.0.0:%d", port))
	if err != nil {
		return false
	}
	_ = ln.Close()
	return true
}

// waitVConsolePortFree polls until the VConsole port is free or the
// timeout elapses. The collision is intermittent (an ephemeral local
// port of some outbound connection), so waiting a few seconds often
// lets it clear. Returns true when the port is free.
func waitVConsolePortFree(ctx context.Context, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for {
		if tcpPortFree(vconsolePort) {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(time.Second):
		}
	}
}

// consoleLogContains reports whether the CS2 console.log (written by
// -condebug into the isolated cfg folder) already contains substr.
// Used by the watchdog to fail fast on modal startup errors such as
// "VConComm failed to listen on port ..." instead of waiting for the
// no-progress timeout while the dialog blocks the game.
// consoleLogCandidates lists every place CS2's -condebug output can
// land. v0.1.3 only looked inside the isolated cfg root (mmcfg) and
// never found it on the real PC: CS2 writes console.log into
// game/csgo (next to the game data), regardless of USRLOCALCSGO.
// The exe lives in game/bin/win64, so game/csgo is ../../csgo.
func consoleLogCandidates(plan renderPlan) []string {
	cands := []string{
		filepath.Join(plan.CfgRoot, "console.log"),
		filepath.Join(plan.CfgRoot, "cfg", "console.log"),
	}
	if plan.CS2Exe != "" {
		exeDir := filepath.Dir(plan.CS2Exe) // game/bin/win64
		cands = append(cands,
			filepath.Join(exeDir, "..", "..", "csgo", "console.log"),
			filepath.Join(exeDir, "console.log"),
			filepath.Join(exeDir, "..", "..", "console.log"),
		)
	}
	return cands
}

func consoleLogContains(plan renderPlan, substr string) bool {
	for _, c := range consoleLogCandidates(plan) {
		if b, err := os.ReadFile(c); err == nil && strings.Contains(string(b), substr) {
			return true
		}
	}
	return false
}

// consoleLogFresh reports whether any console.log candidate was
// modified since the session launched — i.e. CS2 got far enough to
// write its own log this session.
func consoleLogFresh(plan renderPlan, since time.Time) bool {
	for _, c := range consoleLogCandidates(plan) {
		if st, err := os.Stat(c); err == nil && st.Size() > 0 && !st.ModTime().Before(since.Add(-10*time.Second)) {
			return true
		}
	}
	return false
}

// consoleLogProgress returns the size of the freshest console.log
// modified this session (0 if none yet). Startup stall detection
// (v0.2.2): on 2026-12-11 09:14 CS2 hung "nao respondendo" with
// console.log stopping at "[Workshop] Requesting subscribed
// files..." — before our cfg even ran (the working 08:40 session
// passed that line to Source2Init OK in ~5 s). A live CS2 whose
// console.log stops growing before recording starts is hung in
// Steam/Workshop startup, not rendering; report that clearly
// instead of waiting out the 4-minute record deadline.
func consoleLogProgress(plan renderPlan, since time.Time) int64 {
	var best int64
	var bestMod time.Time
	for _, c := range consoleLogCandidates(plan) {
		if st, err := os.Stat(c); err == nil && st.Size() > 0 && !st.ModTime().Before(since.Add(-10*time.Second)) {
			if st.ModTime().After(bestMod) {
				best, bestMod = st.Size(), st.ModTime()
			}
		}
	}
	return best
}

// startupStalled reports whether CS2 startup has hung: process
// alive, recording not started, console.log already written this
// session but not growing for the stall window.
func startupStalled(now, lastProgress time.Time, sawRecording, alive bool, consoleBytes int64) bool {
	return alive && !sawRecording && consoleBytes > 0 && now.Sub(lastProgress) > 75*time.Second
}

// consoleLogLinesContaining returns up to max lines containing
// needle (case-insensitive) from the freshest console.log of this
// session. Used to surface mirv_pov's own console output (enable
// banner, unsupported-build warnings) in the job log.
func consoleLogLinesContaining(plan renderPlan, since time.Time, needle string, max int) []string {
	type cand struct {
		path string
		mod  time.Time
	}
	var cands []cand
	for _, c := range consoleLogCandidates(plan) {
		if st, err := os.Stat(c); err == nil && st.Size() > 0 && !st.ModTime().Before(since.Add(-10*time.Second)) {
			cands = append(cands, cand{c, st.ModTime()})
		}
	}
	sort.Slice(cands, func(i, j int) bool { return cands[i].mod.After(cands[j].mod) })
	for _, c := range cands {
		b, err := os.ReadFile(c.path)
		if err != nil {
			continue
		}
		var out []string
		for _, l := range strings.Split(string(b), "\n") {
			if strings.Contains(strings.ToLower(l), strings.ToLower(needle)) {
				out = append(out, strings.TrimSpace(l))
				if len(out) > max {
					out = out[len(out)-max:]
				}
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	return nil
}

// hlaeArgs builds the HLAE customLoader command line that launches CS2
// with the AfxHookSource2 DLL injected, demo-only flags and an isolated
// config folder (USRLOCALCSGO). -condebug writes console.log into the
// isolated cfg folder for diagnosis. The cmdLine token order is
// locked by TestHlaeArgsExactLaunchLine: adding an undocumented
// option here (-vconport) broke -insecure/HLAE/demo loading on a
// real PC, so do not insert new launch options without proof they
// are accepted by CS2 via the HLAE customLoader.
// Per the official HLAE Interfaces wiki: parameters are case
// sensitive; -noConfig avoids touching HLAE's own saved settings.
func hlaeArgs(hookDLL, cs2Exe, cfgRoot string, s Settings) []string {
	display := "-fullscreen"
	switch s.DisplayMode {
	case "windowed":
		display = "-sw"
	case "borderless":
		display = "-sw -noborder"
	}
	cmdLine := fmt.Sprintf("-steam -insecure +sv_lan 1 -console -condebug -novid %s -w %d -h %d -afxDisableSteamStorage +exec cs2clipei_render", display, s.Width, s.Height)
	args := []string{
		"-customLoader", "-noGui", "-autoStart", "-noConfig",
	}
	args = append(args, "-hookDllPath", hookDLL)
	return append(args,
		"-programPath", cs2Exe,
		"-cmdLine", cmdLine,
		"-addEnv", "USRLOCALCSGO="+cfgRoot,
	)
}

type renderPlan struct {
	JobDir    string
	RecordDir string
	CfgRoot   string
	CfgPath   string
	CS2Exe    string
	// RecordCfgPath is the exact space-free path written into the
	// cfg's record name commands (short path or volume-root
	// fallback), logged so a failed test shows where HLAE was
	// told to write.
	RecordCfgPath string
	// Per segment, in recording order (clips by start tick;
	// with POV do inimigo, each clip followed by its victim
	// segments — see buildSessionSegments):
	Sequences   []sequences.Sequence
	Segments    []recordSegment
	ClipDirs    []string
	OutputPaths []string
}

// prepareBatchRender writes the single-session cfg for the whole batch
// and returns per-clip record/output paths (sorted by start tick; the
// caller maps jobs to clips by sequence ID).
func prepareBatchRender(batchID, demoPath, playerName, playerSteamID string, playerEntityID int, seqs []sequences.Sequence, outputDir, mapName, cs2Exe string, s Settings) (renderPlan, error) {
	spec := specCommand(playerName, playerSteamID, playerEntityID)
	segs := make([]recordSegment, len(seqs))
	for i, seq := range seqs {
		segs[i] = recordSegment{Seq: seq, Spec: spec, ParentID: seq.ID,
			PlayerName: playerName, PlayerSteamID: playerSteamID}
	}
	return prepareSegmentsRender(batchID, demoPath, segs, nil, false, outputDir, mapName, playerName, cs2Exe, s)
}

// prepareSegmentsRender é o preparo geral: segmentos com câmera
// própria e, quando outputPaths vem preenchido num segmento
// (replay do POV do inimigo), destino exato em vez do nome
// padrão na pasta de saída. outputPaths casa com segments na
// ordem dada. Sem chained, os segmentos são ordenados por tick
// inicial (sessão só para frente); com chained (POV do
// inimigo), a ordem dada é a ordem de gravação — clip, vítimas,
// próximo clip — e cada segmento tem a própria cfg encadeada
// (buildChainedSegmentCfgs), porque voltar no tempo
// redispararia comandos agendados de uma cfg única.
func prepareSegmentsRender(batchID, demoPath string, segments []recordSegment, outputPaths []string, chained bool, outputDir, mapName, playerName, cs2Exe string, s Settings) (renderPlan, error) {
	order := make([]int, len(segments))
	for i := range order {
		order[i] = i
	}
	if !chained {
		sort.Slice(order, func(a, b int) bool { return segments[order[a]].Seq.StartTick < segments[order[b]].Seq.StartTick })
	}
	sortedSegs := make([]recordSegment, len(segments))
	sorted := make([]sequences.Sequence, len(segments))
	sortedOutputs := make([]string, len(segments))
	for pos, idx := range order {
		sortedSegs[pos] = segments[idx]
		sorted[pos] = segments[idx].Seq
		if idx < len(outputPaths) {
			sortedOutputs[pos] = outputPaths[idx]
		}
	}
	jobDir := filepath.Join(dataDir(), "jobs", batchID)
	cfgRoot := filepath.Join(jobDir, "mmcfg")
	cfgDir := filepath.Join(cfgRoot, "cfg")
	for _, d := range []string{cfgDir, outputDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return renderPlan{}, err
		}
	}
	// v0.1.5: the cfg record name is relative
	// ("cs2clipei-record/<batch>/clipNN") because an absolute path
	// breaks at the drive colon inside mirv_cmd (v0.1.4 log: HLAE
	// recorded into game\\bin\\win64\\C\\take0013..). HLAE resolves
	// the relative name under game\\bin\\win64 (the CS2 exe folder),
	// so the physical clip folders live there and collection reads
	// exactly where HLAE writes, takeNNNN subfolders included
	// (findRecorded walks recursively). The batch folder is removed
	// after successful collection; kept on failure for diagnosis.
	recordName := cleanRecordName("cs2clipei-record/" + batchID)
	recordDir := filepath.Join(jobDir, "record")
	if cs2Exe != "" {
		recordDir = filepath.Join(filepath.Dir(cs2Exe), filepath.FromSlash(recordName))
	}
	for i := range sorted {
		if err := os.MkdirAll(clipRecordDir(recordDir, i), 0o755); err != nil {
			return renderPlan{}, err
		}
	}
	// Qualidade gráfica alta só nesta sessão isolada (v0.27.0):
	// cs2_video.txt semeado no mmcfg do job, nunca na pasta
	// pessoal do jogador. Falha aqui não derruba o render.
	if graphicsHighActive(s) {
		_, _ = writeHighGraphicsCfg(cfgRoot, s)
	}
	cfgPath := filepath.Join(cfgDir, "cs2clipei_render.cfg")
	if chained {
		for _, part := range buildChainedSegmentCfgs(demoPath, recordName, sortedSegs, s) {
			if err := os.WriteFile(filepath.Join(cfgDir, part.name), []byte(part.content), 0o644); err != nil {
				return renderPlan{}, err
			}
		}
	} else {
		cfg := buildSegmentsRenderCfg(demoPath, recordName, sortedSegs, s)
		parts := splitCfg(cfg, 9000)
		for i, part := range parts {
			name := "cs2clipei_render.cfg"
			if i > 0 {
				name = fmt.Sprintf("cs2clipei_render%d.cfg", i+1)
			}
			content := part
			if i+1 < len(parts) {
				content += fmt.Sprintf("exec cs2clipei_render%d\n", i+2)
			}
			if err := os.WriteFile(filepath.Join(cfgDir, name), []byte(content), 0o644); err != nil {
				return renderPlan{}, err
			}
		}
	}
	safePlayer := sanitizeFilename(playerName)
	if safePlayer == "" {
		safePlayer = "jogador"
	}
	plan := renderPlan{JobDir: jobDir, RecordDir: recordDir, CfgRoot: cfgRoot, CfgPath: cfgPath, CS2Exe: cs2Exe, RecordCfgPath: recordName, Sequences: sorted, Segments: sortedSegs}
	for i, seq := range sorted {
		plan.ClipDirs = append(plan.ClipDirs, clipRecordDir(recordDir, i))
		if sortedOutputs[i] != "" {
			plan.OutputPaths = append(plan.OutputPaths, sortedOutputs[i])
			continue
		}
		owner := sanitizeFilename(sortedSegs[i].PlayerName)
		if owner == "" {
			owner = safePlayer
		}
		outName := fmt.Sprintf("%s_%s_round%02d_%s.mp4", sanitizeFilename(mapName), owner, seq.Round, seq.ID)
		plan.OutputPaths = append(plan.OutputPaths, filepath.Join(outputDir, outName))
	}
	return plan, nil
}

func sanitizeFilename(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		case r == ' ':
			b.WriteRune('_')
		}
	}
	return b.String()
}

// findRecorded locates the recorded MP4 (direct FFmpeg preset), any TGA
// frames (fallback) and the WAV under recordDir.
func findRecorded(recordDir string) (mp4 string, frames []string, wav string) {
	var mp4Size, wavSize int64
	_ = filepath.Walk(recordDir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		switch strings.ToLower(filepath.Ext(path)) {
		case ".mp4":
			if info.Size() > mp4Size {
				mp4, mp4Size = path, info.Size()
			}
		case ".tga":
			frames = append(frames, path)
		case ".wav":
			if info.Size() > wavSize {
				wav, wavSize = path, info.Size()
			}
		}
		return nil
	})
	sort.Strings(frames)
	return mp4, frames, wav
}

func recordedBytes(recordDir string) int64 {
	var total int64
	_ = filepath.Walk(recordDir, func(path string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() {
			total += info.Size()
		}
		return nil
	})
	return total
}

// audioArgs is the uniform audio encoding for every delivered clip:
// AAC stereo 48 kHz, padded with silence (apad) and cut at the video
// length (-shortest). The HLAE WAV (startmovie) can be a little
// shorter or longer than the video; apad+-shortest keeps the clip at
// exactly the video duration without truncating the picture, and the
// uniform format is what lets the batch concat stream-copy.
func audioArgs() []string {
	return []string{"-c:a", "aac", "-b:a", "160k", "-ar", "48000", "-ac", "2", "-af", "apad", "-shortest"}
}

// muxArgs combines the recorded MP4 video (no audio: the HLAE preset
// writes video.mp4) with the WAV audio into ONE MP4 with sound. When
// HLAE produced no WAV, a silent AAC track is generated instead, so a
// delivered clip never comes out mute-and-separate and every clip in
// the batch has the same streams for concatenation.
func muxArgs(mp4, wav, output string) []string {
	args := []string{"-y", "-i", mp4}
	if wav != "" {
		args = append(args, "-i", wav)
	} else {
		args = append(args, "-f", "lavfi", "-i", "anullsrc=channel_layout=stereo:sample_rate=48000")
	}
	args = append(args, "-map", "0:v:0", "-map", "1:a:0", "-c:v", "copy")
	args = append(args, audioArgs()...)
	return append(args, "-movflags", "+faststart", output)
}

// encodeArgs is the TGA-frames fallback encode (only used if the direct
// FFmpeg preset produced frames instead of an MP4). Os frames estão
// na resolução de gravação, então usa o preset da gravação, com a
// escala para a resolução de saída.
func encodeArgs(listPath, wav, output string, s Settings) []string {
	args := []string{"-y", "-r", strconv.Itoa(s.FPS), "-f", "concat", "-safe", "0", "-i", listPath}
	if wav != "" {
		args = append(args, "-i", wav)
	} else {
		args = append(args, "-f", "lavfi", "-i", "anullsrc=channel_layout=stereo:sample_rate=48000")
	}
	args = append(args, "-map", "0:v:0", "-map", "1:a:0")
	args = append(args, strings.Fields(recordingEncoderPreset(s))...)
	args = append(args, "-r", strconv.Itoa(s.FPS))
	args = append(args, audioArgs()...)
	args = append(args, "-movflags", "+faststart", output)
	return args
}

func writeConcatList(frames []string, listPath string) error {
	var b strings.Builder
	for _, f := range frames {
		fmt.Fprintf(&b, "file '%s'\n", strings.ReplaceAll(f, "'", `'\''`))
	}
	return os.WriteFile(listPath, []byte(b.String()), 0o644)
}

// mediaInfo is what ffprobe reports about a finished MP4.
type mediaInfo struct {
	duration float64
	hasVideo bool
	hasAudio bool
	width    int
	height   int
}

// probeMedia validates a finished file: duration and stream presence.
// ffprobe ships next to ffmpeg.exe in the pinned essentials build.
func probeMedia(ctx context.Context, path string) (mediaInfo, error) {
	var info mediaInfo
	cmd := exec.CommandContext(ctx, ffprobeExe(), "-v", "error",
		"-show_entries", "stream=codec_type,width,height", "-show_entries", "format=duration",
		"-of", "default=noprint_wrappers=1", path)
	hideWindow(cmd)
	b, err := cmd.Output()
	if err != nil {
		return info, fmt.Errorf("ffprobe em %s: %w", filepath.Base(path), err)
	}
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		switch {
		case line == "codec_type=video":
			info.hasVideo = true
		case line == "codec_type=audio":
			info.hasAudio = true
		case strings.HasPrefix(line, "duration="):
			info.duration, _ = strconv.ParseFloat(strings.TrimPrefix(line, "duration="), 64)
		case strings.HasPrefix(line, "width="):
			if info.width == 0 {
				info.width, _ = strconv.Atoi(strings.TrimPrefix(line, "width="))
			}
		case strings.HasPrefix(line, "height="):
			if info.height == 0 {
				info.height, _ = strconv.Atoi(strings.TrimPrefix(line, "height="))
			}
		}
	}
	return info, nil
}

// runFFmpeg runs one FFmpeg command, logging the command and the tail
// of its output on failure so the job.log is conclusive.
func (a *App) runFFmpeg(ctx context.Context, job *Job, what string, args []string) error {
	a.jobLog(job, what+": ffmpeg "+strings.Join(args, " "))
	cmd := exec.CommandContext(ctx, ffmpegExe(), args...)
	hideWindow(cmd)
	if b, err := cmd.CombinedOutput(); err != nil {
		a.jobLog(job, "FFmpeg: "+tailLines(string(b), 20))
		return fmt.Errorf("%s falhou: %w", what, err)
	}
	return nil
}

// validateOutput probes a finished MP4 and checks it has video+audio
// and (when expected > 0) roughly the expected duration. A missing
// ffprobe only logs a warning — the file was still produced.
func (a *App) validateOutput(ctx context.Context, job *Job, path string, expected float64) error {
	info, err := probeMedia(ctx, path)
	if err != nil {
		a.jobLog(job, "Aviso: não consegui validar "+filepath.Base(path)+" com ffprobe ("+err.Error()+"); mantendo o arquivo.")
		return nil
	}
	a.jobLog(job, fmt.Sprintf("Validação %s: %.1fs, vídeo=%v, áudio=%v", filepath.Base(path), info.duration, info.hasVideo, info.hasAudio))
	if !info.hasVideo || !info.hasAudio || info.duration <= 0 {
		return fmt.Errorf("%s inválido (duração %.1fs, vídeo=%v, áudio=%v)", filepath.Base(path), info.duration, info.hasVideo, info.hasAudio)
	}
	if expected > 0 {
		tol := 1.5 + expected*0.05
		if info.duration < expected-tol || info.duration > expected+tol {
			return fmt.Errorf("%s com duração %.1fs, esperado ~%.1fs", filepath.Base(path), info.duration, expected)
		}
	}
	return nil
}

func concatArgs(listPath, output string, s Settings, streamCopy bool) []string {
	args := []string{"-y", "-f", "concat", "-safe", "0", "-i", listPath, "-map", "0:v:0", "-map", "0:a:0"}
	if streamCopy {
		args = append(args, "-c", "copy")
	} else {
		s.ColorGrade = "" // clips já saíram com a cor aplicada
		args = append(args, strings.Fields(encoderPreset(s))...)
		args = append(args, "-r", strconv.Itoa(s.FPS), "-c:a", "aac", "-b:a", "160k", "-ar", "48000", "-ac", "2")
	}
	return append(args, "-movflags", "+faststart", output)
}

// concatOutputs joins the finished clips (already muxed with audio,
// in demo order) into ONE video in the output folder — the main
// delivery. Stream copy first (same encoder settings for every clip);
// if that fails or the result does not validate (duration ≈ sum of
// clips, audio present), re-encode with the chosen settings, then
// with x264 as last resort. Written to a temp file and only renamed
// after validation, so a failed concat never leaves a broken video
// looking like the final delivery.
func (a *App) concatOutputs(ctx context.Context, job *Job, outputs []string, mapName, playerName string) (string, error) {
	s := normalizeSettings(a.store.settings)
	if err := os.MkdirAll(s.OutputDir, 0o755); err != nil {
		return "", err
	}
	listPath := filepath.Join(dataDir(), "jobs", job.ID, "concat.txt")
	if err := os.MkdirAll(filepath.Dir(listPath), 0o755); err != nil {
		return "", err
	}
	if err := writeConcatList(outputs, listPath); err != nil {
		return "", err
	}
	expected := 0.0
	for _, o := range outputs {
		if info, err := probeMedia(ctx, o); err == nil {
			expected += info.duration
		}
	}
	out := filepath.Join(s.OutputDir, fmt.Sprintf("cs2-clipei-%s-%s-%s.mp4",
		sanitizeFilename(mapName), sanitizeFilename(playerName), time.Now().Format("2006-01-02_1504")))
	tmp := out + ".tmp.mp4"
	a.jobLog(job, fmt.Sprintf("Juntando %d clips (com áudio) em um vídeo único: %s", len(outputs), out))

	attempts := []struct {
		what string
		args []string
	}{
		{"Concat (stream copy)", concatArgs(listPath, tmp, s, true)},
		{"Concat (re-encode " + s.Encoder + ")", concatArgs(listPath, tmp, s, false)},
	}
	if s.Encoder != "x264" {
		sx := s
		sx.Encoder = "x264"
		attempts = append(attempts, struct {
			what string
			args []string
		}{"Concat (re-encode x264)", concatArgs(listPath, tmp, sx, false)})
	}
	var lastErr error
	for i, att := range attempts {
		a.setJobStatus(job, "encoding", 30+i*25)
		if err := a.runFFmpeg(ctx, job, att.what, att.args); err != nil {
			lastErr = err
			continue
		}
		if err := a.validateOutput(ctx, job, tmp, expected); err != nil {
			a.jobLog(job, "Vídeo único não validou ("+err.Error()+"); tentando o próximo método…")
			lastErr = err
			continue
		}
		if err := os.Rename(tmp, out); err != nil {
			return "", err
		}
		a.jobLog(job, "Vídeo único pronto (todos os clips, com áudio): "+out)
		return out, nil
	}
	_ = os.Remove(tmp)
	return "", fmt.Errorf("não consegui gerar o vídeo único: %w", lastErr)
}

func keysOf(m map[int]bool) []int {
	out := make([]int, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Ints(out)
	return out
}

// collectConsoleLog copies the CS2 console.log (from -condebug) into
// the job folder and returns its tail plus where it was found. It
// searches every real candidate location (see consoleLogCandidates)
// and prefers a file modified since the session launched, so a
// stale log from an earlier CS2 run is never mistaken for this
// session's output; a stale-only find is still returned, labelled.
func collectConsoleLog(plan renderPlan, since time.Time) (tail, found string) {
	type cand struct {
		path string
		mod  time.Time
	}
	var cands []cand
	for _, c := range consoleLogCandidates(plan) {
		if st, err := os.Stat(c); err == nil && st.Size() > 0 {
			cands = append(cands, cand{c, st.ModTime()})
		}
	}
	if len(cands) == 0 {
		return "", ""
	}
	sort.Slice(cands, func(i, j int) bool { return cands[i].mod.After(cands[j].mod) })
	best := cands[0]
	b, err := os.ReadFile(best.path)
	if err != nil || len(b) == 0 {
		return "", ""
	}
	_ = os.WriteFile(filepath.Join(plan.JobDir, "console.log"), b, 0o644)
	if best.mod.Before(since.Add(-10 * time.Second)) {
		return tailLines(string(b), 60), best.path + " (antigo, anterior a esta sessão)"
	}
	return tailLines(string(b), 60), best.path
}

// recentRecordings lists MP4/WAV/TGA files modified since the
// session launched under the CS2 bin folder — where HLAE writes by
// default when record name is not applied. Diagnostic only: if the
// clip folders are empty but files appeared here, the job log says
// exactly where the recording actually went.
func recentRecordings(plan renderPlan, since time.Time) []string {
	if plan.CS2Exe == "" {
		return nil
	}
	root := filepath.Dir(plan.CS2Exe)
	var found []string
	_ = filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || len(found) >= 20 {
			return nil
		}
		switch strings.ToLower(filepath.Ext(path)) {
		case ".mp4", ".wav", ".tga", ".mov", ".avi":
			if info.ModTime().After(since.Add(-10 * time.Second)) {
				found = append(found, fmt.Sprintf("%s (%d bytes)", path, info.Size()))
			}
		}
		return nil
	})
	return found
}

// finalizeClip muxes/encodes one recorded take folder (video.mp4
// without sound + audio.wav, as HLAE writes them) into ONE MP4 with
// audio in the output folder. Written to a temp file and renamed only
// after ffprobe validation (audio stream present), so the output
// folder never holds a half-written or mute clip as the final result.
// overlayList != "" compõe o input overlay no mux (re-encode);
// "" é o pipeline de sempre (stream-copy do vídeo gravado).
func (a *App) finalizeClip(ctx context.Context, job *Job, clipDir, outputPath string, s Settings, overlayList string) error {
	mp4, frames, wav := findRecorded(clipDir)
	a.jobLog(job, fmt.Sprintf("Gravação: mp4=%v, %d frames TGA, áudio=%v", mp4 != "", len(frames), wav != ""))
	if mp4 == "" && len(frames) == 0 {
		found := []string{}
		_ = filepath.Walk(clipDir, func(path string, info os.FileInfo, err error) error {
			if err == nil && !info.IsDir() {
				rel, _ := filepath.Rel(clipDir, path)
				found = append(found, fmt.Sprintf("%s (%d bytes)", rel, info.Size()))
			}
			return nil
		})
		if len(found) == 0 {
			return fmt.Errorf("nenhum vídeo gravado para este clip (pasta %s vazia; o HLAE não escreveu nada — veja o console.log)", clipDir)
		}
		return fmt.Errorf("nenhum vídeo gravado para este clip (encontrado em %s: %s)", clipDir, strings.Join(found, ", "))
	}
	if wav == "" {
		a.jobLog(job, "Aviso: HLAE não gerou audio.wav para este clip; o MP4 sai com trilha de áudio silenciosa.")
	}
	if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
		return err
	}
	tmp := outputPath + ".tmp.mp4"
	a.setJobStatus(job, "encoding", 80)
	var err error
	if mp4 != "" && overlayList != "" {
		err = a.runFFmpeg(ctx, job, "Mux vídeo+áudio+input overlay do clip (re-encode)", overlayMuxArgs(mp4, wav, overlayList, tmp, s))
	} else if mp4 != "" {
		err = a.runFFmpeg(ctx, job, "Mux vídeo+áudio do clip", muxArgs(mp4, wav, tmp))
	} else {
		listPath := filepath.Join(filepath.Dir(clipDir), filepath.Base(clipDir)+"-frames.txt")
		if err := writeConcatList(frames, listPath); err != nil {
			return err
		}
		if overlayList != "" {
			err = a.runFFmpeg(ctx, job, "Encode dos frames+input overlay do clip", overlayEncodeArgs(listPath, wav, overlayList, tmp, s))
		} else {
			err = a.runFFmpeg(ctx, job, "Encode dos frames do clip", encodeArgs(listPath, wav, tmp, s))
		}
	}
	if err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := a.validateOutput(ctx, job, tmp, 0); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, outputPath); err != nil {
		return err
	}
	job.Output = outputPath
	a.jobLog(job, "MP4 pronto (com áudio): "+outputPath)
	return nil
}

// runBatchSession records ALL selected clips in ONE CS2/HLAE launch
// (user requirement) and finalizes each clip afterwards. jobs[i]
// corresponds to req.Sequences[i]; clips are recorded in start-tick
// order inside the session. A clip that fails to record is reported
// on its own job; finished clips are kept. Watchdogs: first recording
// must start within 4 minutes, byte growth must not stall for
// 3 minutes, and a hard deadline bounds the whole session — on
// watchdog kill, unfinished clips get a clear error instead of the
// game hanging open.
// Returns the raw-takes record dir and whether any clip failed; the
// caller deletes the takes only after the single-video delivery is
// validated (or immediately when no concat was requested).
// Com o POV do inimigo ligado, a MESMA sessão grava também os
// segmentos das vítimas (buildSessionSegments, victim.go):
// clip, POV de cada vítima na ordem das kills, próximo clip —
// sem segunda abertura do CS2 e sem job separado.
func (a *App) runBatchSession(ctx context.Context, jobs []*Job, req BatchRenderRequest, entry LibraryEntry) (string, bool) {
	st := a.setupStatus()
	failAll := func(err error) {
		for _, job := range jobs {
			if job.Status == "done" {
				continue
			}
			job.Error = err.Error()
			a.jobLog(job, "Erro: "+err.Error())
			a.setJobStatus(job, "error", job.Progress)
			a.writeJobLog(job)
		}
	}
	if !st.CS2.Installed {
		failAll(fmt.Errorf("CS2 não encontrado; confira o setup"))
		return "", true
	}
	if !st.HLAE.Installed || !st.FFmpeg.Installed {
		failAll(fmt.Errorf("HLAE/FFmpeg não instalados; rode o setup primeiro"))
		return "", true
	}
	s := normalizeSettings(a.store.settings)
	// mirv_pov experimental (v0.3.0): pasta separada tools/hlae-pov
	// (HLAE oficial + DLL do fork WangChuDi/advancedfx). Se ainda não
	// estiver instalada, instala agora (download com hash pinado);
	// falha aqui não lança nada e manda desligar a opção — o caminho
	// padrão continua intacto. Desligado: exe/hook idênticos aos de
	// sempre.
	hlaeExePath, hookDLL, hlaeFFmpegPath := hlaeExe(), hlaeHook(), hlaeFFmpegExe()
	hlaeDir := filepath.Join(toolsDir(), "hlae")
	if s.MirvPov {
		if !mirvPovInstalled() {
			a.jobLog(jobs[0], "HUD POV (mirv_pov experimental) ligado e ainda não instalado; instalando na pasta separada "+hlaePovDir()+" …")
			if err := installMirvPov(func(line string) { a.jobLog(jobs[0], line) }, nil); err != nil {
				failAll(fmt.Errorf("mirv_pov experimental: %w. Desligue a opção \"HUD POV (mirv_pov experimental)\" em Configurações e renderize de novo pelo caminho padrão", err))
				return "", true
			}
		}
		hlaeExePath, hookDLL, hlaeFFmpegPath = hlaePovExe(), hlaePovHook(), hlaePovFFmpegExe()
		hlaeDir = hlaePovDir()
		voice := "team (só a voz do time do jogador)"
		if s.MirvPovVoiceOff {
			voice = "off (roteamento original)"
		}
		a.jobLog(jobs[0], fmt.Sprintf("HUD POV (mirv_pov experimental) LIGADO: fork WangChuDi/advancedfx %s, DLL %s (SHA-256 %s, AGPL-3.0-only, fonte correspondente em %s). Pasta separada %s. Voz: %s; buy menu/scoreboard desligados. Só demo com -insecure; pode quebrar em updates do CS2 — se falhar, desligue a opção e renderize pelo caminho padrão.", mirvPovVersion, hookDLL, mirvPovDLLSHA256, mirvPovSourceURL, hlaePovDir(), voice))
	}
	if err := ensureFFmpegIn(hlaeDir); err != nil {
		failAll(fmt.Errorf("FFmpeg do HLAE ausente e não consegui copiar: %w (sem ele a gravação não gera arquivo)", err))
		return "", true
	}
	// GPU encoder preflight (v0.2.1): the first session that used
	// NVENC died during startup and the encoder was a suspect; test
	// it up front and fall back to x264 with a clear log line
	// instead of burning a whole CS2 session to find out.
	if gpuEncoderCodec(s.Encoder) != "" {
		if ok, why := testGPUEncoder(ctx, s.Encoder, hlaeFFmpegPath); !ok {
			a.jobLog(jobs[0], fmt.Sprintf("Encoder %s nao funcionou no pre-teste (%s); usando x264 (CPU) nesta sessao. Confira placa/driver ou troque o encoder em Configuracoes.", s.Encoder, why))
			s.Encoder = "x264"
		} else {
			a.jobLog(jobs[0], fmt.Sprintf("Encoder %s aprovado no pre-teste.", s.Encoder))
		}
	}
	batchID := jobs[0].BatchID
	// Skins (v0.6.0): reescreve uma cópia temporária da demo com o
	// finish trocado e renderiza nela; original intacta, cópia
	// apagada no fim da sessão. Falha = original + aviso.
	demoPath := entry.Summary.DemoPath
	if s.SkinSwap {
		if slots := activeSkinSlots(s); len(slots) > 0 {
			dir := filepath.Join(dataDir(), "jobs", batchID)
			// Seleção multi-jogador: o mesmo loadout é aplicado
			// a cada dono de clip, encadeando as cópias (pasta
			// por jogador p/ os passos não colidirem).
			seen := map[string]bool{}
			var details []string
			applied := false
			for _, clip := range req.clips() {
				if seen[clip.PlayerSteamID] {
					continue
				}
				seen[clip.PlayerSteamID] = true
				sub := filepath.Join(dir, "skins-"+sanitizeFilename(clip.PlayerName))
				_ = os.MkdirAll(sub, 0o755)
				// Só tenta o que o jogador usa nos clipes dele
				// (v0.45.1): arma fora dos clipes e luva de outro
				// modelo viram resumo, não "falhou" por item.
				relevant, skipped := filterSkinSlotsForClips(slots,
					weaponDefsUsedInClips(entry, req.clips(), clip.PlayerSteamID))
				copyPath, det, warnings, skippedDemo := rewriteDemoSkins(ctx, demoPath, clip.PlayerSteamID, sub, relevant)
				skipped += skippedDemo
				for _, w := range warnings {
					a.jobLog(jobs[0], "Troca de skin falhou numa troca de "+clip.PlayerName+" ("+w+"); as outras seguem.")
				}
				if skipped > 0 {
					a.jobLog(jobs[0], fmt.Sprintf("Loadout de %s: %d aplicada(s), %d ignorada(s) — arma não usada nos clipes ou luva de outro modelo.", clip.PlayerName, len(det), skipped))
				}
				if copyPath != "" {
					demoPath = copyPath
					applied = true
					details = append(details, clip.PlayerName+": "+strings.Join(det, "; "))
				}
			}
			if !applied {
				a.jobLog(jobs[0], "Troca de skin LIGADA, mas nenhuma troca funcionou; renderizando a demo ORIGINAL.")
			} else {
				defer func() {
					copies, _ := filepath.Glob(filepath.Join(dir, "skins-*", "demo-skin-*.dem"))
					for _, c := range copies {
						os.Remove(c)
					}
				}()
				a.jobLog(jobs[0], "Troca de skin LIGADA: "+strings.Join(details, " | ")+" numa cópia temporária da demo. A original não foi tocada; as cópias são apagadas no fim. Finish só funciona se o item já tinha skin na demo; stickers/charm entram na arma do jogador.")
			}
		}
	}
	var plan renderPlan
	var err error
	var segments []recordSegment
	var segmentOutputs []string
	if s.VictimPov || req.multiPlayer() {
		segments, segmentOutputs = a.buildSessionSegments(jobs, req, entry, s.VictimPov)
	}
	if segments != nil {
		plan, err = prepareSegmentsRender(batchID, demoPath, segments, segmentOutputs, true, s.OutputDir, entry.Summary.Map, req.playerNames(), st.CS2.Path, s)
	} else {
		plan, err = prepareBatchRender(batchID, demoPath, req.PlayerName, req.PlayerSteamID, req.PlayerEntityID, req.Sequences, s.OutputDir, entry.Summary.Map, st.CS2.Path, s)
	}
	if err != nil {
		failAll(err)
		return "", true
	}
	// Segmento -> job dono (replay da vítima pertence ao job do
	// clip principal).
	jobByMain := map[string]*Job{}
	clipByMain := map[string]ClipSelection{}
	for i, job := range jobs {
		clip := req.clips()[i]
		jobByMain[clip.Sequence.ID] = job
		clipByMain[clip.Sequence.ID] = clip
	}
	jobBySeq := map[string]*Job{}
	for _, seg := range plan.Segments {
		jobBySeq[seg.Seq.ID] = jobByMain[seg.ParentID]
	}
	totalSeconds := 0.0
	for i, seq := range plan.Sequences {
		job := jobBySeq[seq.ID]
		secs := float64(seq.EndTick-seq.StartTick) / entry.Summary.TickRate
		totalSeconds += secs
		if plan.Segments[i].Victim {
			a.jobLog(job, fmt.Sprintf("Segmento %d/%d da sessão: POV do inimigo %s, ticks %d–%d (%.1fs), logo depois do clip.", i+1, len(plan.Sequences), plan.Segments[i].VictimName, seq.StartTick, seq.EndTick, secs))
			continue
		}
		ow, oh := outputSize(s)
		a.jobLog(job, fmt.Sprintf("Clip %d/%d na sessão única: round %d, %.1fs, gravação %dx%d@%d (%s), vídeo final %dx%d, qualidade %s, encoder %s, HUD %s. Estimado ~%.0f MB.",
			i+1, len(plan.Sequences), seq.Round, secs, s.Width, s.Height, s.FPS, s.DisplayMode, ow, oh, s.Quality, s.Encoder, s.HudPreset, estimateMB(s, secs)))
		a.jobLog(job, "Comandos de HUD aplicados: "+strings.Join(hudCommands(s), "; "))
		if vs := visualSummary(s); vs != "" {
			a.jobLog(job, "Efeitos visuais ativos: "+vs)
		}
		if clipByMain[seq.ID].PlayerEntityID <= 0 {
			a.jobLog(job, "Aviso: demo sem entityId; reimporte a demo para travar a câmera no jogador.")
		}
		a.setJobStatus(job, "recording", 10)
	}
	a.jobLog(jobs[0], "Plano da sessão: "+plan.JobDir+" (cfg em "+plan.CfgPath+")")
	if graphicsHighActive(s) {
		a.jobLog(jobs[0], "Qualidade gráfica da gravação: ALTA (sombras/textura/shader/partículas/AO no máximo, MSAA 8x, anisotrópico 16x, HDR qualidade, FSR desligado) via cs2_video.txt só na pasta isolada desta sessão ("+filepath.Join(plan.CfgRoot, "cfg", "cs2_video.txt")+"). Suas configurações pessoais do CS2 não são tocadas.")
	}
	a.jobLog(jobs[0], "Pasta de gravação (onde o HLAE escreve e o app coleta): "+plan.RecordDir+" (record name relativo no cfg: "+plan.RecordCfgPath+")")
	a.jobLog(jobs[0], "FFmpeg do HLAE: "+hlaeFFmpegPath)
	if editEnabled(s) {
		a.jobLog(jobs[0], "Edição automática LIGADA ("+editSummary(s, 0)+"): cada clip ganha um arquivo adicional editado; clip original e vídeo único inalterados.")
	}
	// Input overlay (v0.5.0): extrai os usercmds do jogador nos
	// ticks dos clips ANTES de abrir o CS2 (parse extra da demo).
	// Falha aqui nunca quebra o render: segue sem overlay.
	inputTLs := map[string]*inputTimeline{}
	if s.InputOverlay {
		byPlayer := map[string][]sequences.Sequence{}
		nameOf := map[string]string{}
		for _, seg := range plan.Segments {
			if !seg.Victim {
				byPlayer[seg.PlayerSteamID] = append(byPlayer[seg.PlayerSteamID], seg.Seq)
				nameOf[seg.PlayerSteamID] = seg.PlayerName
			}
		}
		for steamID, seqs := range byPlayer {
			tl, err := extractInputs(entry.Summary.DemoPath, steamID, nameOf[steamID], seqs)
			if err != nil {
				a.jobLog(jobs[0], "Input overlay LIGADO, mas a extração de inputs de "+nameOf[steamID]+" falhou ("+err.Error()+"); clips dele sem overlay.")
				continue
			}
			inputTLs[steamID] = tl
			a.jobLog(jobs[0], fmt.Sprintf("Input overlay LIGADO (%s): %d amostras de botões nos clips, %d presses subtick (jump/mouse), posição %s, tamanho %s, offset %d ms. Cada clip é re-encodado no mux para queimar o overlay; o vídeo único continua stream-copy.", nameOf[steamID], tl.samples, len(tl.presses), overlayPosLabel(s), overlaySizeLabel(s), s.InputOverlayOffsetMs))
		}
	}

	if !tcpPortFree(vconsolePort) {
		a.jobLog(jobs[0], fmt.Sprintf("Porta %d (VConsole do CS2) ocupada; aguardando liberar para não travar no diálogo VConComm…", vconsolePort))
		if !waitVConsolePortFree(ctx, 20*time.Second) {
			if ctx.Err() != nil {
				failAll(fmt.Errorf("cancelado pelo usuário"))
				return plan.RecordDir, true
			}
			failAll(fmt.Errorf("a porta %d, que o CS2 usa para o VConsole, está ocupada por outro processo (pode ser o próprio cs2-clipei); feche e reabra o cs2-clipei e renderize de novo", vconsolePort))
			return plan.RecordDir, true
		}
		a.jobLog(jobs[0], "Porta do VConsole liberada.")
	}
	// Remove any stale console.log in OUR cfg root so the VConComm
	// watchdog only reacts to this session's output. The game's own
	// console.log (game/csgo) is never deleted; freshness there is
	// judged by modification time (collectConsoleLog).
	_ = os.Remove(filepath.Join(plan.CfgRoot, "console.log"))
	_ = os.Remove(filepath.Join(plan.CfgRoot, "cfg", "console.log"))
	before := cs2PIDs()
	if len(before) > 0 {
		failAll(fmt.Errorf("já existe um CS2 aberto; feche o CS2 e renderize de novo (a gravação precisa abrir a própria instância via HLAE)"))
		return plan.RecordDir, true
	}
	// Captura automática da gravação (v0.23.0): com o toggle
	// ligado, grava a tela do lançamento do CS2 até o fim da
	// sessão para o vídeo de apresentação. Falha aqui é só aviso —
	// o render segue igual. O defer garante parar em qualquer
	// caminho de saída; o timelapse é gerado após finalizar os
	// clips, junto da cópia do clip final.
	var screenCap *screenCapture
	if s.RecordScreenCapture {
		sc, err := startScreenCapture(s.OutputDir)
		if err != nil {
			a.jobLog(jobs[0], "Captura de tela LIGADA, mas não iniciou ("+err.Error()+"); renderizando sem captura.")
		} else {
			screenCap = sc
			defer screenCap.stop()
			a.jobLog(jobs[0], fmt.Sprintf("Captura de tela LIGADA: gravando a tela a %d fps (largura máx. %dpx, sem áudio) em %s para o vídeo de apresentação. Nada sai do PC sozinho.", screenCaptureFPS, screenCaptureMaxWidth, sc.rawPath))
		}
	}
	args := hlaeArgs(hookDLL, st.CS2.Path, plan.CfgRoot, s)
	victimSegs := 0
	for _, seg := range plan.Segments {
		if seg.Victim {
			victimSegs++
		}
	}
	if victimSegs > 0 {
		a.jobLog(jobs[0], fmt.Sprintf("Lançando CS2 via HLAE uma única vez para %d segmento(s): %d clip(s) + %d POV(s) do inimigo logo depois de cada clip, na mesma sessão (somente demo, -insecure)…", len(plan.Sequences), len(plan.Sequences)-victimSegs, victimSegs))
	} else {
		a.jobLog(jobs[0], fmt.Sprintf("Lançando CS2 via HLAE uma única vez para %d clip(s) (somente demo, -insecure)…", len(plan.Sequences)))
	}
	// The HLAE loader normally exits right after injecting, but run
	// it async anyway: monitoring/watchdogs must not depend on the
	// loader returning (a blocking CombinedOutput meant that if the
	// loader only exited when CS2 closed, nothing was monitored
	// while the game sat open).
	started := time.Now()
	cmd := exec.Command(hlaeExePath, args...)
	hideWindow(cmd)
	loaderOut := &strings.Builder{}
	cmd.Stdout = loaderOut
	cmd.Stderr = loaderOut
	if err := cmd.Start(); err != nil {
		failAll(fmt.Errorf("HLAE falhou ao lançar o CS2: %w", err))
		return plan.RecordDir, true
	}
	loaderDone := make(chan error, 1)
	go func() { loaderDone <- cmd.Wait() }()
	loaderErr := error(nil)
	loaderFinished := false

	recordDeadline := started.Add(4 * time.Minute)
	hardDeadline := started.Add(6*time.Minute + time.Duration(totalSeconds)*time.Second + time.Duration(len(plan.Sequences))*2*time.Minute)
	// CS2's first process can be a transient bootstrap that exits
	// and is replaced by the real game process. Tracking a single
	// PID and breaking the moment it vanished ended the session in
	// the same second it was detected (job.log 2026-12-11 00:57:57:
	// "CS2 rodando" and "nenhum vídeo gravado" together, real CS2
	// left open in the menu). Track the set of new PIDs and only
	// conclude CS2 exited after a grace period with none alive.
	knownPIDs := map[int]bool{}
	pidFirstSeen := map[int]time.Time{}
	pidGoneLogged := map[int]bool{}
	waitingReplacementLogged := false
	var lastAlive time.Time
	clipBytes := make([]int64, len(plan.Sequences))
	clipStarted := make([]bool, len(plan.Sequences))
	clipStartAt := make([]time.Time, len(plan.Sequences))
	lastGrowth := time.Now()
	sawAny := false
	var lastConsoleBytes int64
	lastConsoleProgress := time.Now()
	startupStallWarned := false
	watchdogErr := error(nil)
	for {
		if !loaderFinished {
			select {
			case loaderErr = <-loaderDone:
				loaderFinished = true
				if out := strings.TrimSpace(loaderOut.String()); out != "" {
					a.jobLog(jobs[0], "HLAE: "+out)
				}
				// Always log how the loader exited (v0.2.1): in the
				// 2026-12-11 08:59 failure the CS2 PID vanished during
				// startup and the loader result was never recorded,
				// leaving nothing to diagnose from.
				if loaderErr != nil {
					a.jobLog(jobs[0], fmt.Sprintf("Loader do HLAE terminou com erro apos %.0fs: %v (monitoramento continua)", time.Since(started).Seconds(), loaderErr))
				} else {
					a.jobLog(jobs[0], fmt.Sprintf("Loader do HLAE terminou OK apos %.0fs (injecao feita; monitoramento continua).", time.Since(started).Seconds()))
				}
			default:
			}
		}
		if ctx.Err() != nil {
			for pid := range knownPIDs {
				killPID(pid)
			}
			if tail, found := collectConsoleLog(plan, started); tail != "" {
				a.jobLog(jobs[0], "console.log de "+found+" (fim):\n"+tail)
			}
			for _, job := range jobs {
				job.Error = "Cancelado pelo usuário."
				a.setJobStatus(job, "cancelled", job.Progress)
				a.writeJobLog(job)
			}
			return plan.RecordDir, true
		}
		aliveNow := 0
		currentPIDs := cs2PIDs()
		for pid := range currentPIDs {
			if before[pid] {
				continue
			}
			aliveNow++
			if !knownPIDs[pid] {
				knownPIDs[pid] = true
				pidFirstSeen[pid] = time.Now()
				waitingReplacementLogged = false
				a.jobLog(jobs[0], fmt.Sprintf("CS2 rodando (PID %d) apos %.0fs, carregando demo…", pid, time.Since(started).Seconds()))
			}
		}
		for pid := range knownPIDs {
			if !currentPIDs[pid] && !pidGoneLogged[pid] {
				pidGoneLogged[pid] = true
				a.jobLog(jobs[0], fmt.Sprintf("Processo CS2 PID %d sumiu apos %.0fs de sessao (viveu ~%.0fs).", pid, time.Since(started).Seconds(), time.Since(pidFirstSeen[pid]).Seconds()))
			}
		}
		if aliveNow > 0 {
			lastAlive = time.Now()
		}
		if len(knownPIDs) == 0 && time.Since(started) > 120*time.Second {
			if loaderFinished && loaderErr != nil {
				failAll(fmt.Errorf("HLAE falhou ao lançar o CS2: %w", loaderErr))
			} else {
				failAll(fmt.Errorf("CS2 não abriu em 120s; confira o HLAE/CS2 e o log em %s", plan.JobDir))
			}
			return plan.RecordDir, true
		}
		for i := range plan.Sequences {
			bytes := recordedBytes(plan.ClipDirs[i])
			if bytes > clipBytes[i] {
				clipBytes[i] = bytes
				lastGrowth = time.Now()
				if !clipStarted[i] {
					clipStarted[i] = true
					clipStartAt[i] = time.Now()
					sawAny = true
					job := jobBySeq[plan.Sequences[i].ID]
					a.jobLog(job, fmt.Sprintf("Gravando clip %d/%d…", i+1, len(plan.Sequences)))
					a.setJobStatus(job, "recording", 40)
					if i > 0 {
						prev := jobBySeq[plan.Sequences[i-1].ID]
						a.setJobStatus(prev, "encoding", 70)
						// Recording speed: demo seconds vs wall time.
						// Frame-by-frame recording runs at encode
						// speed, so <1x (slow motion) is expected on
						// CPU encoding; GPU encoders get closer to
						// or above realtime.
						prevSecs := float64(plan.Sequences[i-1].EndTick-plan.Sequences[i-1].StartTick) / entry.Summary.TickRate
						if wall := time.Since(clipStartAt[i-1]).Seconds(); wall > 0 && prevSecs > 0 {
							a.jobLog(prev, fmt.Sprintf("Velocidade de gravação do clip %d: %.2fx o tempo real (%.1fs de demo em %.1fs). Abaixo de 1x é o esperado gravando frame a frame; encoder GPU (NVENC/AMF/QSV) e FPS/resolução menores aceleram.", i, prevSecs/wall, prevSecs, wall))
						}
					}
				}
			}
		}
		// Session over only when no new CS2 process has been alive
		// for a grace period (bootstrap PID handoff, see above).
		// v0.2.1: the initial grace is much longer. On 2026-12-11
		// 08:59 the detected PID vanished during startup, no fresh
		// console.log was written, and the old 15 s grace ended the
		// session at 08:59:29 with "o jogo nem abriu". Before
		// any recording/fresh console.log, wait up to 90 s for a
		// replacement process (slow Steam/bootstrap handoff); once
		// recording or logging, 15 s is enough. The monitor never
		// kills CS2 on this path — it only concludes it exited.
		grace := 15 * time.Second
		if !sawAny && !consoleLogFresh(plan, started) {
			grace = 90 * time.Second
		}
		if len(knownPIDs) > 0 && aliveNow == 0 {
			if !waitingReplacementLogged {
				waitingReplacementLogged = true
				a.jobLog(jobs[0], fmt.Sprintf("Nenhum CS2 vivo no momento; aguardando processo substituto por ate %.0fs antes de concluir que o CS2 fechou (graca %s).", grace.Seconds(), map[bool]string{true: "inicial, sem gravacao/console.log novo", false: "pos-gravacao"}[grace > 15*time.Second]))
			}
			if time.Since(lastAlive) > grace {
				a.jobLog(jobs[0], fmt.Sprintf("Concluindo sessao: nenhum CS2 vivo ha %.0fs (graca de %.0fs esgotada, PIDs vistos: %v, gravacao comecou: %v, console.log novo: %v). O monitoramento nao encerrou o jogo; ele saiu sozinho.", time.Since(lastAlive).Seconds(), grace.Seconds(), keysOf(knownPIDs), sawAny, consoleLogFresh(plan, started)))
				break
			}
		}
		if cb := consoleLogProgress(plan, started); cb != lastConsoleBytes {
			lastConsoleBytes = cb
			lastConsoleProgress = time.Now()
			startupStallWarned = false
		}
		if !sawAny && aliveNow > 0 && lastConsoleBytes > 0 && !startupStallWarned && time.Since(lastConsoleProgress) > 30*time.Second {
			startupStallWarned = true
			a.jobLog(jobs[0], "CS2 vivo, mas o console.log nao cresce ha 30s e a demo ainda nao carregou — possivel travamento na subida (Steam/Workshop). Aguardando mais um pouco antes de concluir travamento.")
		}
		if startupStalled(time.Now(), lastConsoleProgress, sawAny, aliveNow > 0, lastConsoleBytes) {
			watchdogErr = fmt.Errorf("o CS2 travou na subida (vivo, mas sem progresso no console.log ha mais de 75s, antes de carregar a demo — na sessao de 2026-12-11 09:14 ele parou em [Workshop] Requesting subscribed files); CS2 fechado pelo watchdog. Feche qualquer CS2 residual, abra o CS2 uma vez pela Steam ate o menu (deixa o Workshop/Steam sincronizar), verifique os arquivos do jogo na Steam se repetir, e renderize de novo. Veja console.log em %s", plan.JobDir)
		} else if !sawAny && consoleLogContains(plan, "VConComm failed to listen") {
			watchdogErr = fmt.Errorf("o CS2 não conseguiu abrir a porta %d do VConsole e mostrou um diálogo de erro; CS2 fechado pelo watchdog. Feche o diálogo se ele ainda estiver na tela e renderize de novo. Veja console.log em %s", vconsolePort, plan.JobDir)
		} else if !sawAny && time.Now().After(recordDeadline) {
			watchdogErr = fmt.Errorf("a gravação não começou em 4 minutos (seek/spec/record não disparou); CS2 fechado pelo watchdog. Veja console.log em %s", plan.JobDir)
		} else if sawAny && time.Since(lastGrowth) > 3*time.Minute {
			watchdogErr = fmt.Errorf("gravação travou (sem progresso por 3 minutos); CS2 fechado pelo watchdog. Veja console.log em %s", plan.JobDir)
		} else if time.Now().After(hardDeadline) {
			watchdogErr = fmt.Errorf("tempo esgotado na sessão de gravação; CS2 fechado pelo watchdog. Veja %s", plan.JobDir)
		}
		if watchdogErr != nil {
			for pid := range knownPIDs {
				killPID(pid)
			}
			break
		}
		select {
		case <-ctx.Done():
		case <-time.After(1 * time.Second):
		}
	}
	if tail, found := collectConsoleLog(plan, started); tail != "" {
		a.jobLog(jobs[0], "console.log de "+found+" (fim):\n"+tail)
	} else {
		a.jobLog(jobs[0], "console.log não encontrado em nenhum local conhecido ("+strings.Join(consoleLogCandidates(plan), "; ")+").")
	}
	if recs := recentRecordings(plan, started); len(recs) > 0 {
		a.jobLog(jobs[0], "Arquivos de gravação recentes na pasta do CS2 (destino padrão do HLAE): "+strings.Join(recs, "; "))
	}
	if s.MirvPov {
		if lines := consoleLogLinesContaining(plan, started, "mirv_pov", 15); len(lines) > 0 {
			a.jobLog(jobs[0], "Linhas do mirv_pov no console.log:\n"+strings.Join(lines, "\n"))
		} else {
			a.jobLog(jobs[0], "Nenhuma linha mirv_pov no console.log desta sessão — o comando pode não ter executado (DLL não carregou ou demo não chegou ao ponto de ligar). Se o vídeo saiu com HUD de demo, desligue \"HUD POV (mirv_pov experimental)\" e renderize pelo caminho padrão, e envie o job.log + console.log.")
		}
	}
	// A sessão do CS2 acabou: para a captura de tela aqui para o
	// vídeo mostrar a gravação, não a espera da finalização.
	if screenCap != nil {
		screenCap.stop()
	}

	// Finalize each segment; failures are per segment, finished
	// ones kept. Replay de vítima que falha nunca perde o clip
	// principal nem marca o job como erro.
	segOK := make([]bool, len(plan.Sequences))
	for i, seq := range plan.Sequences {
		seg := plan.Segments[i]
		job := jobBySeq[seq.ID]
		a.setJobStatus(job, "encoding", 70)
		overlayList := ""
		if tl := inputTLs[seg.PlayerSteamID]; tl != nil && !seg.Victim {
			list, states, err := prepareOverlay(tl, seq, entry.Summary.TickRate, s, filepath.Join(plan.JobDir, fmt.Sprintf("overlay-clip%02d", i+1)))
			if err != nil {
				a.jobLog(job, "Input overlay: falha ao gerar o overlay deste clip ("+err.Error()+"); finalizando SEM overlay.")
			} else {
				overlayList = list
				a.jobLog(job, fmt.Sprintf("Input overlay do clip: %d estados únicos de teclas, offset %d ms.", states, s.InputOverlayOffsetMs))
			}
		}
		if err := a.finalizeClip(ctx, job, plan.ClipDirs[i], plan.OutputPaths[i], s, overlayList); err != nil {
			if seg.Victim {
				a.jobLog(job, fmt.Sprintf("POV do inimigo: replay de %s não finalizou (%s); clip principal mantido sem esse replay.", seg.VictimName, err.Error()))
				a.writeJobLog(job)
				continue
			}
			if watchdogErr != nil {
				job.Error = watchdogErr.Error()
			} else {
				job.Error = err.Error() + " Veja console.log em " + plan.JobDir
			}
			if s.MirvPov && !sawAny {
				job.Error += " A sessão com mirv_pov não gravou nada: desligue \"HUD POV (mirv_pov experimental)\" em Configurações e renderize de novo pelo caminho padrão (HLAE oficial), que continua funcionando."
			}
			a.jobLog(job, "Erro: "+job.Error)
			a.setJobStatus(job, "error", job.Progress)
		} else {
			segOK[i] = true
		}
		a.writeJobLog(job)
	}
	// Emenda os replays das vítimas (todas, na ordem das kills)
	// no fim de cada clip principal e só então fecha o job:
	// metadado com a duração final e edição automática sobre o
	// clip já com os POVs do inimigo.
	for i, seg := range plan.Segments {
		if seg.Victim || !segOK[i] {
			continue
		}
		seq := seg.Seq
		job := jobBySeq[seq.ID]
		job.Output = plan.OutputPaths[i]
		joined := 0
		for j, vseg := range plan.Segments {
			if !vseg.Victim || vseg.ParentID != seq.ID || !segOK[j] {
				continue
			}
			if err := a.joinVictimPov(ctx, job, plan.OutputPaths[i], plan.OutputPaths[j], s); err != nil {
				a.jobLog(job, fmt.Sprintf("POV do inimigo: não consegui emendar o replay de %s (%s); clip mantido sem esse replay, arquivo guardado em %s", vseg.VictimName, err.Error(), plan.OutputPaths[j]))
				continue
			}
			_ = os.Remove(plan.OutputPaths[j])
			joined++
			a.jobLog(job, fmt.Sprintf("POV do inimigo emendado no clip: replay de %s com transição whip de %.1fs, sem tela preta.", vseg.VictimName, victimTransitionSeconds))
		}
		if joined > 0 {
			a.jobLog(job, fmt.Sprintf("POV do inimigo: %d replay(s) de vítima emendado(s) neste clip, na ordem das kills.", joined))
		}
		// Metadado de kills (v0.26.0): sidecar ao lado do MP4
		// para a compilação fragmovie sincronizar a kill com
		// a batida. Falha só avisa, nunca derruba o render. A
		// duração é a final (com os replays); as âncoras de
		// kill não mudam, os replays entram depois do fim do
		// clip principal.
		meta := buildClipMeta(entry, seq, seg.PlayerSteamID, seg.PlayerName)
		if info, err := probeMedia(ctx, plan.OutputPaths[i]); err == nil && info.duration > 0 {
			meta.Duration = info.duration
		}
		if err := writeClipMeta(plan.OutputPaths[i], meta); err != nil {
			a.jobLog(job, "Metadado de kills não gravado ("+err.Error()+"); a compilação fragmovie usará âncora aproximada neste clip.")
		}
		// Edição automática (v0.14.0): pós-produção sobre o clip
		// pronto, arquivo adicional; falha só avisa no log.
		a.applyEdit(ctx, job, plan.OutputPaths[i], seq, entry, seg.PlayerSteamID, seg.PlayerName, s)
		a.setJobStatus(job, "done", 100)
		a.writeJobLog(job)
	}
	// Captura de tela: timelapse + cópia do primeiro clip que
	// finalizou, na pasta de capturas. Erro aqui é só aviso no log.
	if screenCap != nil {
		clipFinal := ""
		for i, seq := range plan.Sequences {
			if !plan.Segments[i].Victim && jobBySeq[seq.ID].Status == "done" {
				clipFinal = plan.OutputPaths[i]
				break
			}
		}
		a.finishScreenCapture(ctx, jobs[0], screenCap, clipFinal)
		a.writeJobLog(jobs[0])
	}
	// The raw takes are NOT deleted here: when any clip failed they
	// are the primary evidence of what HLAE wrote, and even on success
	// they are only removed after the single-video delivery validates
	// (runBatch decides).
	failed := false
	for _, job := range jobs {
		if job.Status == "error" {
			failed = true
		}
	}
	if failed {
		a.jobLog(jobs[0], "Pasta de gravação mantida para diagnóstico: "+plan.RecordDir)
	}
	return plan.RecordDir, failed
}

func tailLines(s string, n int) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}
