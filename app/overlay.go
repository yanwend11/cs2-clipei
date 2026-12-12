package main

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	demoinfocs "github.com/markus-wa/demoinfocs-golang/v6/pkg/demoinfocs"
	"github.com/markus-wa/demoinfocs-golang/v6/pkg/demoinfocs/common"
	"github.com/markus-wa/demoinfocs-golang/v6/pkg/demoinfocs/events"
	"github.com/markus-wa/demoinfocs-golang/v6/pkg/demoinfocs/option"
	"github.com/yanwend11/cs2-clipei/core/sequences"
)

// Input overlay (v0.5.0): WASD + mouse do jogador queimados no
// vídeo na pós-produção. Os dados vêm dos usercmds da própria demo
// (demoinfocs v6, parsing Full): buttonstate1 por tick, amostrado no
// tick da demo em que o evento é despachado (validado na demo real:
// M1+D exatamente no tick da kill), mais os subtick moves para o
// que nunca aparece "segurado" — o jump no scroll do Yan é
// press+release dentro do tick (0 ticks com Jump no buttonstate,
// centenas de presses subtick), então press subtick vira um flash
// de ~200 ms no overlay. O mesmo flash vale para taps de M1/M2.
//
// Renderização: um PNG alpha por estado único do clip + lista concat
// com a duração de cada trecho, composto com o filtro overlay do
// FFmpeg no mux de cada clip (re-encode; o concat do batch continua
// stream-copy). Desligado = pipeline idêntico ao de antes.
//
// Sincronia (medida com QA de frames): cada arquivo da lista concat precisa
// de "option framerate <fps do clip>". Sem isso o demuxer image2 usa
// o padrão de 25 fps e os timestamps de cada PNG são quantizados
// para a grade de 40 ms (ceil): o overlay acendia 0–40 ms atrasado
// (1–2 frames a 60 fps, até ~10 a 240 fps) e estados de 1 frame
// sumiam quando dois trechos caíam no mesmo timestamp. Com a option,
// os pts saem exatos no fps do clip e o estado troca no frame certo
// (QA de frames em overlay_test.go). A extração em si já era exata:
// na demo de referência o onset do M1 no buttonstate cai no tick do
// WeaponFire (mediana 0 tick), então não há compensação mágica —
// offset padrão continua 0.

const (
	ovW uint16 = 1 << iota
	ovA
	ovS
	ovD
	ovM1
	ovM2
	ovShift
	ovCtrl
	ovSpace
)

// overlayMask reduz o buttonstate1 do usercmd às teclas exibidas.
func overlayMask(state uint64) uint16 {
	var m uint16
	if state&uint64(common.ButtonForward) != 0 {
		m |= ovW
	}
	if state&uint64(common.ButtonMoveLeft) != 0 {
		m |= ovA
	}
	if state&uint64(common.ButtonBack) != 0 {
		m |= ovS
	}
	if state&uint64(common.ButtonMoveRight) != 0 {
		m |= ovD
	}
	if state&uint64(common.ButtonAttack) != 0 {
		m |= ovM1
	}
	if state&uint64(common.ButtonAttack2) != 0 {
		m |= ovM2
	}
	if state&uint64(common.ButtonSpeed) != 0 {
		m |= ovShift
	}
	if state&uint64(common.ButtonDuck) != 0 {
		m |= ovCtrl
	}
	if state&uint64(common.ButtonJump) != 0 {
		m |= ovSpace
	}
	return m
}

// subtickBit mapeia o botão de um subtick move para a tecla do
// overlay (0 = não exibida).
func subtickBit(button uint64) uint16 {
	switch common.ButtonBitMask(button) {
	case common.ButtonJump:
		return ovSpace
	case common.ButtonAttack:
		return ovM1
	case common.ButtonAttack2:
		return ovM2
	}
	return 0
}

type inputPress struct {
	tick int
	bit  uint16
}

// inputTimeline são os inputs do jogador nos ticks dos clips.
type inputTimeline struct {
	ticks   []int // ordenados, um por amostra
	states  []uint16
	presses []inputPress // presses subtick (jump/mouse)
	samples int
}

// extractInputs relê a demo com parsing Full de usercmds e coleta
// os inputs do jogador apenas nos intervalos dos clips (com margem
// para o flash e para o carry-forward do estado inicial). É um
// parse extra de ~10 s feito uma vez por batch, antes de abrir o
// CS2; qualquer falha aqui vira "renderiza sem overlay" no chamador.
func extractInputs(demoPath, playerSteamID, playerName string, seqs []sequences.Sequence) (*inputTimeline, error) {
	f, err := os.Open(demoPath)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	p := demoinfocs.NewParser(f, option.UserCmdParsing(option.UserCmdParsingFull))
	defer p.Close()

	inRange := func(tick int) bool {
		for _, s := range seqs {
			if tick >= s.StartTick-64 && tick <= s.EndTick+64 {
				return true
			}
		}
		return false
	}
	byTick := map[int]uint16{}
	var presses []inputPress
	p.RegisterEventHandler(func(e events.UserCmd) {
		if e.Player == nil {
			return
		}
		if playerSteamID != "" && !strings.HasPrefix(playerSteamID, "name:") {
			if strconv.FormatUint(e.Player.SteamID64, 10) != playerSteamID {
				return
			}
		} else if e.Player.Name != playerName {
			return
		}
		tick := p.CurrentFrame()
		if !inRange(tick) {
			return
		}
		base := e.Command.GetBase()
		byTick[tick] = overlayMask(base.GetButtonsPb().GetButtonstate1())
		for _, sm := range base.GetSubtickMoves() {
			if !sm.GetPressed() {
				continue
			}
			if bit := subtickBit(sm.GetButton()); bit != 0 {
				presses = append(presses, inputPress{tick: tick, bit: bit})
			}
		}
	})
	if err := p.ParseToEnd(context.Background()); err != nil {
		return nil, fmt.Errorf("parse de inputs: %w", err)
	}
	if len(byTick) == 0 {
		return nil, fmt.Errorf("nenhum usercmd do jogador nos ticks dos clips (demo sem inputs?)")
	}
	tl := &inputTimeline{presses: presses, samples: len(byTick)}
	for tick := range byTick {
		tl.ticks = append(tl.ticks, tick)
	}
	sort.Ints(tl.ticks)
	for _, tick := range tl.ticks {
		tl.states = append(tl.states, byTick[tick])
	}
	sort.Slice(tl.presses, func(i, j int) bool { return tl.presses[i].tick < tl.presses[j].tick })
	return tl, nil
}

// maskAt é o estado exibido no tick dado: última amostra até o tick
// (carry-forward) + flash dos presses subtick recentes (jump
// 200 ms, mouse 120 ms). O tick é fracionário para o offset de
// sincronia em ms valer de verdade (10 ms = 0,64 tick a 64 tickrate;
// truncar para tick inteiro fazia o slider de 10 em 10 ms não mudar
// nada abaixo de ~16 ms). O press subtick acende no tick dele, sem
// somar o "when": na demo de referência o WeaponFire cai no tick do
// press (when médio 0,44), então o tick é o instante do tiro.
func (tl *inputTimeline) maskAt(tick float64, tickRate float64) uint16 {
	var m uint16
	i := sort.Search(len(tl.ticks), func(i int) bool { return float64(tl.ticks[i]) > tick }) - 1
	if i >= 0 {
		m = tl.states[i]
	}
	for _, pr := range tl.presses {
		if float64(pr.tick) > tick {
			break
		}
		flash := 0.12 * tickRate
		if pr.bit == ovSpace {
			flash = 0.20 * tickRate
		}
		if tick-float64(pr.tick) <= flash {
			m |= pr.bit
		}
	}
	return m
}

type overlaySegment struct {
	mask   uint16
	frames int
}

// overlaySegments amostra a timeline frame a frame do clip (o vídeo
// gravado é frame a frame no FPS escolhido, começando no StartTick)
// e agrupa frames consecutivos de mesmo estado.
func overlaySegments(tl *inputTimeline, seq sequences.Sequence, tickRate float64, fps, offsetMs int) []overlaySegment {
	if tickRate <= 0 {
		tickRate = 64
	}
	if fps <= 0 {
		fps = 60
	}
	durTicks := seq.EndTick - seq.StartTick
	frames := int(float64(durTicks)/tickRate*float64(fps) + 0.5)
	if frames < 1 {
		frames = 1
	}
	// Offset positivo amostra ticks futuros: as teclas acendem mais
	// cedo no vídeo (compensa atraso percebido); negativo atrasa.
	offsetTicks := float64(offsetMs) / 1000 * tickRate
	var segs []overlaySegment
	for i := 0; i < frames; i++ {
		tick := float64(seq.StartTick) + float64(i)/float64(fps)*tickRate + offsetTicks
		m := tl.maskAt(tick, tickRate)
		if n := len(segs); n > 0 && segs[n-1].mask == m {
			segs[n-1].frames++
		} else {
			segs = append(segs, overlaySegment{mask: m, frames: 1})
		}
	}
	return segs
}

// overlayUnit é o tamanho da tecla (px) para o preset e a altura do
// vídeo; escala com a resolução para o overlay não sumir em 4K nem
// dominar em 720p.
func overlayUnit(size string, videoHeight int) int {
	base := map[string]int{"p": 34, "m": 44, "g": 56}[size]
	if base == 0 {
		base = 44
	}
	scale := float64(videoHeight) / 1080
	if scale < 0.5 {
		scale = 0.5
	}
	if scale > 2 {
		scale = 2
	}
	return int(float64(base)*scale + 0.5)
}

// prepareOverlay gera os PNGs de estado + a lista concat do clip em
// dir e devolve o caminho da lista e quantos estados únicos houve.
func prepareOverlay(tl *inputTimeline, seq sequences.Sequence, tickRate float64, s Settings, dir string) (string, int, error) {
	segs := overlaySegments(tl, seq, tickRate, s.FPS, s.InputOverlayOffsetMs)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", 0, err
	}
	_, oh := outputSize(s)
	unit := overlayUnit(s.InputOverlaySize, oh)
	files := map[uint16]string{}
	for _, seg := range segs {
		if _, ok := files[seg.mask]; ok {
			continue
		}
		path := filepath.Join(dir, fmt.Sprintf("ov-%03d.png", seg.mask))
		f, err := os.Create(path)
		if err != nil {
			return "", 0, err
		}
		err = png.Encode(f, drawOverlay(seg.mask, unit))
		_ = f.Close()
		if err != nil {
			return "", 0, err
		}
		files[seg.mask] = path
	}
	fps := s.FPS
	if fps <= 0 {
		fps = 60
	}
	var b strings.Builder
	for _, seg := range segs {
		// "option framerate" por arquivo: sem ela o image2 assume
		// 25 fps e quantiza os timestamps para a grade de 40 ms,
		// atrasando o overlay (ver comentário no topo do arquivo).
		fmt.Fprintf(&b, "file '%s'\noption framerate %d\nduration %.6f\n",
			strings.ReplaceAll(filepath.ToSlash(files[seg.mask]), "'", `'\''`),
			fps,
			float64(seg.frames)/float64(fps))
	}
	// O demuxer concat exige repetir o último arquivo para a
	// duração dele valer.
	last := files[segs[len(segs)-1].mask]
	fmt.Fprintf(&b, "file '%s'\n", strings.ReplaceAll(filepath.ToSlash(last), "'", `'\''`))
	listPath := filepath.Join(dir, "overlay.txt")
	if err := os.WriteFile(listPath, []byte(b.String()), 0o644); err != nil {
		return "", 0, err
	}
	return listPath, len(files), nil
}

// overlayXY é a posição do overlay no frame: quatro cantos ou
// personalizada X/Y em % do espaço livre ((W-w)*X/100 — 0 encosta
// na esquerda, 100 na direita, sem sair do frame em nenhum tamanho).
func overlayXY(s Settings) string {
	_, oh := outputSize(s)
	margin := overlayUnit("p", oh) / 2
	if s.InputOverlayPos == "personalizada" {
		return fmt.Sprintf("overlay=x=(W-w)*%d/100:y=(H-h)*%d/100:format=auto",
			s.InputOverlayX, s.InputOverlayY)
	}
	x := fmt.Sprintf("W-w-%d", margin)
	if s.InputOverlayPos == "esquerda" || s.InputOverlayPos == "sup-esquerda" {
		x = strconv.Itoa(margin)
	}
	y := fmt.Sprintf("H-h-%d", margin)
	if s.InputOverlayPos == "sup-direita" || s.InputOverlayPos == "sup-esquerda" {
		y = strconv.Itoa(margin)
	}
	return fmt.Sprintf("overlay=x=%s:y=%s:format=auto", x, y)
}

// overlayFilter compõe o overlay (entrada ovIndex) sobre o vídeo
// (entrada 0) e fecha em yuv420p. A correção de cor NÃO entra aqui:
// ela já foi aplicada no encode da gravação. scaleBase=true no
// fallback TGA, cujos frames ainda estão na resolução de gravação:
// escala para a resolução de saída antes de compor (no mux MP4 o
// vídeo gravado já nasce no tamanho final).
func overlayFilter(s Settings, ovIndex int, scaleBase bool) string {
	if scaleBase {
		if sc := outputScaleFilter(s); sc != "" {
			return fmt.Sprintf("[0:v]%s[base];[base][%d:v]%s,format=yuv420p,setparams=range=tv:color_primaries=bt709:color_trc=bt709:colorspace=bt709[v]", sc, ovIndex, overlayXY(s))
		}
	}
	return fmt.Sprintf("[0:v][%d:v]%s,format=yuv420p,setparams=range=tv:color_primaries=bt709:color_trc=bt709:colorspace=bt709[v]", ovIndex, overlayXY(s))
}

// overlayMuxArgs é o mux de um clip com overlay: re-encode de vídeo
// (o stream-copy do muxArgs não serve queimando overlay), áudio
// igual ao de sempre.
func overlayMuxArgs(mp4, wav, overlayList, output string, s Settings) []string {
	args := []string{"-y", "-i", mp4}
	if wav != "" {
		args = append(args, "-i", wav)
	} else {
		args = append(args, "-f", "lavfi", "-i", "anullsrc=channel_layout=stereo:sample_rate=48000")
	}
	args = append(args, "-f", "concat", "-safe", "0", "-i", overlayList)
	args = append(args, "-filter_complex", overlayFilter(s, 2, false), "-map", "[v]", "-map", "1:a:0")
	args = append(args, strings.Fields(encoderCodecArgs(s))...)
	args = append(args, "-r", strconv.Itoa(s.FPS))
	args = append(args, audioArgs()...)
	return append(args, "-movflags", "+faststart", output)
}

// overlayEncodeArgs é o fallback TGA com overlay (mesma composição,
// entrada de vídeo é a lista de frames).
func overlayEncodeArgs(listPath, wav, overlayList, output string, s Settings) []string {
	args := []string{"-y", "-r", strconv.Itoa(s.FPS), "-f", "concat", "-safe", "0", "-i", listPath}
	if wav != "" {
		args = append(args, "-i", wav)
	} else {
		args = append(args, "-f", "lavfi", "-i", "anullsrc=channel_layout=stereo:sample_rate=48000")
	}
	args = append(args, "-f", "concat", "-safe", "0", "-i", overlayList)
	args = append(args, "-filter_complex", overlayFilter(s, 2, true), "-map", "[v]", "-map", "1:a:0")
	args = append(args, strings.Fields(encoderCodecArgs(s))...)
	args = append(args, "-r", strconv.Itoa(s.FPS))
	args = append(args, audioArgs()...)
	return append(args, "-movflags", "+faststart", output)
}

// ---- desenho do overlay (PNG alpha, fonte bitmap própria) ----

var (
	ovIdleBG     = color.NRGBA{18, 20, 26, 175}
	ovIdleBorder = color.NRGBA{255, 255, 255, 95}
	ovIdleText   = color.NRGBA{235, 238, 245, 255}
	ovPressBG    = color.NRGBA{255, 122, 26, 240}
	ovPressText  = color.NRGBA{24, 16, 8, 255}
)

// glyphs 3x5 para os rótulos das teclas.
var ovGlyphs = map[rune][]string{
	'W': {"#...#", "#...#", "#.#.#", "##.##", "#...#"},
	'A': {".#.", "#.#", "###", "#.#", "#.#"},
	'S': {".##", "#..", ".#.", "..#", "##."},
	'D': {"##.", "#.#", "#.#", "#.#", "##."},
	'H': {"#.#", "#.#", "###", "#.#", "#.#"},
	'I': {"###", ".#.", ".#.", ".#.", "###"},
	'F': {"###", "#..", "##.", "#..", "#.."},
	'T': {"###", ".#.", ".#.", ".#.", ".#."},
	'P': {"##.", "#.#", "##.", "#..", "#.."},
	'C': {".##", "#..", "#..", "#..", ".##"},
	'E': {"###", "#..", "##.", "#..", "###"},
	'R': {"##.", "#.#", "##.", "#.#", "#.#"},
	'L': {"#..", "#..", "#..", "#..", "###"},
	' ': {"...", "...", "...", "...", "..."},
}

func drawOverlay(mask uint16, unit int) *image.NRGBA {
	gap := unit / 7
	if gap < 3 {
		gap = 3
	}
	mouseW := unit * 6 / 5
	w := 3*unit + 2*gap + gap + mouseW
	h := 3*unit + 2*gap
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	key := func(x, y, kw, kh int, label string, pressed bool) {
		bg, fg := ovIdleBG, ovIdleText
		if pressed {
			bg, fg = ovPressBG, ovPressText
		}
		fillRoundRect(img, x, y, kw, kh, unit/6, bg)
		strokeRoundRect(img, x, y, kw, kh, unit/6, ovIdleBorder)
		drawLabel(img, x, y, kw, kh, label, fg)
	}
	u, g := unit, gap
	key(u+g, 0, u, u, "W", mask&ovW != 0)
	key(0, u+g, u, u, "A", mask&ovA != 0)
	key(u+g, u+g, u, u, "S", mask&ovS != 0)
	key(2*(u+g), u+g, u, u, "D", mask&ovD != 0)
	// Linha inferior: SHIFT | SPACE | CTRL somando a largura do WASD.
	rowW := 3*u + 2*g
	shiftW := rowW * 32 / 100
	ctrlW := rowW * 28 / 100
	spaceW := rowW - shiftW - ctrlW - 2*g
	y := 2 * (u + g)
	key(0, y, shiftW, u, "SHIFT", mask&ovShift != 0)
	key(shiftW+g, y, spaceW, u, "SPACE", mask&ovSpace != 0)
	key(shiftW+g+spaceW+g, y, ctrlW, u, "CTRL", mask&ovCtrl != 0)
	// Mouse: corpo arredondado, metades M1/M2 na parte superior.
	mx := 3*u + 3*g
	mh := 2*u + g
	fillRoundRect(img, mx, 0, mouseW, mh, mouseW/2, ovIdleBG)
	half := mouseW / 2
	btnH := mh * 45 / 100
	for yy := 0; yy < btnH; yy++ {
		for xx := mx; xx < mx+mouseW; xx++ {
			if !inRoundRect(xx, yy, mx, 0, mouseW, mh, mouseW/2) {
				continue
			}
			if xx < mx+half && mask&ovM1 != 0 {
				img.SetNRGBA(xx, yy, ovPressBG)
			}
			if xx >= mx+half && mask&ovM2 != 0 {
				img.SetNRGBA(xx, yy, ovPressBG)
			}
		}
	}
	strokeRoundRect(img, mx, 0, mouseW, mh, mouseW/2, ovIdleBorder)
	// divisórias do mouse
	fillRect(img, mx+half-1, 0, 2, btnH, ovIdleBorder)
	fillRect(img, mx, btnH-1, mouseW, 2, ovIdleBorder)
	return img
}

func fillRect(img *image.NRGBA, x, y, w, h int, c color.NRGBA) {
	for yy := y; yy < y+h; yy++ {
		for xx := x; xx < x+w; xx++ {
			if (image.Point{xx, yy}.In(img.Bounds())) {
				img.SetNRGBA(xx, yy, c)
			}
		}
	}
}

func inRoundRect(px, py, x, y, w, h, r int) bool {
	if px < x || px >= x+w || py < y || py >= y+h {
		return false
	}
	cx, cy := px, py
	if px < x+r {
		cx = x + r
	} else if px >= x+w-r {
		cx = x + w - r - 1
	}
	if py < y+r {
		cy = y + r
	} else if py >= y+h-r {
		cy = y + h - r - 1
	}
	dx, dy := px-cx, py-cy
	return dx*dx+dy*dy <= r*r
}

func fillRoundRect(img *image.NRGBA, x, y, w, h, r int, c color.NRGBA) {
	for yy := y; yy < y+h; yy++ {
		for xx := x; xx < x+w; xx++ {
			if inRoundRect(xx, yy, x, y, w, h, r) {
				img.SetNRGBA(xx, yy, c)
			}
		}
	}
}

func strokeRoundRect(img *image.NRGBA, x, y, w, h, r int, c color.NRGBA) {
	for yy := y; yy < y+h; yy++ {
		for xx := x; xx < x+w; xx++ {
			if inRoundRect(xx, yy, x, y, w, h, r) && !inRoundRect(xx, yy, x+1, y+1, w-2, h-2, r) {
				img.SetNRGBA(xx, yy, c)
			}
		}
	}
}

// drawLabel centraliza o rótulo com a fonte bitmap 3x5, escalada
// para caber na tecla.
func drawLabel(img *image.NRGBA, x, y, w, h int, label string, c color.NRGBA) {
	// largura do texto em "pixels de glifo" (W tem 5, demais 3)
	gw := -1
	for _, ch := range label {
		gw += len(ovGlyphs[ch][0]) + 1
	}
	scale := (w - 8) / gw
	if s2 := (h - 8) / 5; s2 < scale {
		scale = s2
	}
	if scale < 1 {
		scale = 1
	}
	tw, th := gw*scale, 5*scale
	ox, oy := x+(w-tw)/2, y+(h-th)/2
	cx := 0
	for _, ch := range label {
		glyph := ovGlyphs[ch]
		for row := 0; row < 5; row++ {
			for col := 0; col < len(glyph[row]); col++ {
				if glyph[row][col] == '#' {
					fillRect(img, ox+(cx+col)*scale, oy+row*scale, scale, scale, c)
				}
			}
		}
		cx += len(glyph[0]) + 1
	}
}

func overlayPosLabel(s Settings) string {
	switch s.InputOverlayPos {
	case "esquerda":
		return "canto inferior esquerdo"
	case "sup-direita":
		return "canto superior direito"
	case "sup-esquerda":
		return "canto superior esquerdo"
	case "personalizada":
		return fmt.Sprintf("personalizada X=%d%% Y=%d%%", s.InputOverlayX, s.InputOverlayY)
	}
	return "canto inferior direito"
}

func overlaySizeLabel(s Settings) string {
	switch s.InputOverlaySize {
	case "p":
		return "P"
	case "g":
		return "G"
	}
	return "M"
}
