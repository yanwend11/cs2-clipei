package main

// Intro sobreposta do fragmovie (v0.26.0): sequência de PNGs com
// alpha desenhada em Go (mesma técnica do input overlay, mas com
// desenho de verdade) e composta pelo FFmpeg sobre os primeiros
// segundos do primeiro clip — nada de drawtext cru, que o Yan
// rejeitou como básico/feio.
//
// Desenho (identidade do app: preto/neutro + esmeralda):
//   - scrim em gradiente escuro subindo da base e da esquerda,
//     para o texto respirar sobre qualquer gameplay;
//   - marca do app desenhada vetorialmente (quadrado arredondado
//     quase preto, play esmeralda, ticks de mira) — sem depender de
//     asset binário no repo;
//   - kicker pequeno com tracking largo ("CS2-CLIPEI APRESENTA"),
//     título grande em caixa alta com peso (fonte bold/black do
//     sistema), barra esmeralda vertical que cresce, subtítulo com
//     tracking ("FRAGMOVIE • N CLIPS");
//   - animação com easing cúbico: elementos entram deslizando e
//     com fade, o título entra com blur que resolve (camada
//     desfocada em box blur decrescente), segura, e sai com fade +
//     deslize curto. Render em 2x e downscale para anti-aliasing.
//
// A fonte é a bold/black do sistema do usuário (Arial Black /
// Segoe UI Black / Arial Bold no Windows), rasterizada com
// golang.org/x/image/font — nenhum arquivo de fonte é redistribuído.

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

const (
	introFPS    = 30
	introDurSec = 3.4
	introSS     = 2 // supersampling
)

var (
	introAccent = color.NRGBA{15, 191, 122, 255}
	introWhite  = color.NRGBA{245, 246, 248, 255}
	introMuted  = color.NRGBA{200, 204, 214, 255}
)

// findIntroFont prefere pesos black/heavy para o título ter presença.
func findIntroFont() string {
	candidates := []string{
		`C:\Windows\Fonts\ariblk.ttf`,   // Arial Black
		`C:\Windows\Fonts\seguibl.ttf`,  // Segoe UI Black
		`C:\Windows\Fonts\segoeuib.ttf`, // Segoe UI Bold
		`C:\Windows\Fonts\arialbd.ttf`,  // Arial Bold
		"/usr/share/fonts/truetype/dejavu/DejaVuSans-Bold.ttf",
		"/usr/share/fonts/truetype/noto/NotoSans-Bold.ttf",
		"/usr/share/fonts/truetype/liberation/LiberationSans-Bold.ttf",
	}
	if windir := os.Getenv("WINDIR"); windir != "" {
		candidates = append([]string{
			filepath.Join(windir, "Fonts", "ariblk.ttf"),
			filepath.Join(windir, "Fonts", "seguibl.ttf"),
			filepath.Join(windir, "Fonts", "arialbd.ttf"),
		}, candidates...)
	}
	if v := os.Getenv("CS2CLIPEI_FONT"); v != "" && fileExists(v) {
		return v
	}
	for _, c := range candidates {
		if fileExists(c) {
			return c
		}
	}
	return ""
}

type introSpec struct {
	Title    string // título/canal (caixa alta aplicada)
	Subtitle string // ex.: "FRAGMOVIE • 8 CLIPS"
	Width    int
	Height   int
	// Style (v0.29.0): "classica" (a intro da v0.26.0, padrão),
	// "minimalista" (centrada, só logo/título/linha/subtítulo) ou
	// "impacto" (título gigante inclinado com sombra esmeralda e
	// faixa diagonal). v0.42.0, escolhidos pelo Yan dos previews:
	// "neon" (contorno brilhando como letreiro sobre gameplay
	// desfocado), "cinematografico" (letterbox + grão + título
	// espaçado) e "tipografia" (clip rodando dentro das letras
	// em duotone, letras abrindo para o vídeo). O desfoque/grão/
	// duotone do gameplay entram como camada FFmpeg na compilação;
	// aqui vão os PNGs com alpha. Nenhum usa texto básico.
	Style string
	// Beats: instantes das batidas da música em tempo de vídeo
	// dentro da intro (só fragmovie com música); o neon pulsa o
	// brilho nelas e a tipografia respira de leve. Vazio = sem
	// pulso, animação só pelo relógio.
	Beats []float64
}

// normalizeIntroStyle: valor desconhecido/ausente = clássica.
func normalizeIntroStyle(s string) string {
	switch s {
	case "minimalista", "impacto", "neon", "cinematografico", "tipografia":
		return s
	default:
		return "classica"
	}
}

// easeOutCubic: movimento com desaceleração, sem
// linearidade mecânica.
func easeOutCubic(t float64) float64 {
	if t < 0 {
		t = 0
	}
	if t > 1 {
		t = 1
	}
	return 1 - math.Pow(1-t, 3)
}

// easeOutBack: passa um pouco do ponto e assenta (entrada com
// energia do estilo impacto, sem bounce de desenho animado).
func easeOutBack(t float64) float64 {
	if t < 0 {
		t = 0
	}
	if t > 1 {
		t = 1
	}
	const c = 1.70158
	u := t - 1
	return 1 + (c+1)*u*u*u + c*u*u
}

// phase é o progresso 0..1 de uma janela [start,end] no tempo t,
// já com easing.
func phase(t, start, end float64) float64 {
	if end <= start {
		return 1
	}
	return easeOutCubic((t - start) / (end - start))
}

// renderText desenha texto com tracking (espaçamento entre letras)
// numa camada própria, na cor dada. Devolve a camada e a largura.
func renderText(face font.Face, text string, tracking int, c color.NRGBA) *image.NRGBA {
	// Mede.
	w := 0
	for _, r := range text {
		adv, ok := face.GlyphAdvance(r)
		if !ok {
			adv, _ = face.GlyphAdvance('?')
		}
		w += adv.Ceil() + tracking
	}
	if len(text) > 0 {
		w -= tracking
	}
	m := face.Metrics()
	h := (m.Ascent + m.Descent).Ceil()
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	d := &font.Drawer{
		Dst:  img,
		Src:  image.NewUniform(c),
		Face: face,
	}
	x := 0
	for _, r := range text {
		d.Dot = fixed.P(x, m.Ascent.Ceil())
		d.DrawString(string(r))
		adv, ok := face.GlyphAdvance(r)
		if !ok {
			adv, _ = face.GlyphAdvance('?')
		}
		x += adv.Ceil() + tracking
	}
	return img
}

// blit compõe src sobre dst em (x,y) com alpha global 0..1.
// Caminho rápido direto nos pixels (a intro compõe 102 frames
// 1920x1080; o caminho ingênuo com NRGBAAt/SetNRGBA levava ~10 s).
func blit(dst, src *image.NRGBA, x, y int, alpha float64) {
	blitSkew(dst, src, x, y, alpha, 0)
}

// blitSkew é o blit com inclinação horizontal (itálico desenhado):
// cada linha desloca skew*(altura-linha) px — o título do estilo
// impacto entra inclinado sem depender de fonte itálica.
func blitSkew(dst, src *image.NRGBA, x, y int, alpha, skew float64) {
	if alpha <= 0 {
		return
	}
	if alpha > 1 {
		alpha = 1
	}
	sb, db := src.Bounds(), dst.Bounds()
	for sy := 0; sy < sb.Dy(); sy++ {
		dy := y + sy
		if dy < 0 || dy >= db.Dy() {
			continue
		}
		rowShift := int(skew * float64(sb.Dy()-sy))
		sRow := src.Pix[sy*src.Stride:]
		dRow := dst.Pix[dy*dst.Stride:]
		for sx := 0; sx < sb.Dx(); sx++ {
			dx := x + sx + rowShift
			if dx < 0 || dx >= db.Dx() {
				continue
			}
			si := sx * 4
			sa8 := sRow[si+3]
			if sa8 == 0 {
				continue
			}
			di := dx * 4
			sa := float64(sa8) / 255 * alpha
			da := float64(dRow[di+3]) / 255
			outA := sa + da*(1-sa)
			if outA <= 0 {
				continue
			}
			for c := 0; c < 3; c++ {
				v := (float64(sRow[si+c])*sa + float64(dRow[di+c])*da*(1-sa)) / outA
				if v > 255 {
					v = 255
				}
				dRow[di+c] = uint8(v + 0.5)
			}
			dRow[di+3] = uint8(outA*255 + 0.5)
		}
	}
}

// boxBlur desfoca a camada (raio em px) — usado no blur de entrada
// do título, que resolve conforme ele assenta.
func boxBlur(src *image.NRGBA, radius int) *image.NRGBA {
	if radius < 1 {
		return src
	}
	b := src.Bounds()
	tmp := image.NewNRGBA(b)
	out := image.NewNRGBA(b)
	pass := func(from, to *image.NRGBA, horizontal bool) {
		for y := 0; y < b.Dy(); y++ {
			for x := 0; x < b.Dx(); x++ {
				var r, g, bl, a, n float64
				for k := -radius; k <= radius; k++ {
					xx, yy := x, y
					if horizontal {
						xx += k
					} else {
						yy += k
					}
					if xx < 0 || yy < 0 || xx >= b.Dx() || yy >= b.Dy() {
						continue
					}
					c := from.NRGBAAt(b.Min.X+xx, b.Min.Y+yy)
					// Pré-multiplica para o blur não vazar cor de
					// pixels transparentes.
					af := float64(c.A) / 255
					r += float64(c.R) * af
					g += float64(c.G) * af
					bl += float64(c.B) * af
					a += float64(c.A)
					n++
				}
				if n == 0 || a == 0 {
					continue
				}
				af := a / n / 255
				clamp := func(v float64) uint8 {
					v = v / n / math.Max(af, 0.001)
					if v > 255 {
						v = 255
					}
					return uint8(v + 0.5)
				}
				to.SetNRGBA(b.Min.X+x, b.Min.Y+y, color.NRGBA{
					clamp(r), clamp(g), clamp(bl), uint8(a/n + 0.5),
				})
			}
		}
	}
	pass(src, tmp, true)
	pass(tmp, out, false)
	return out
}

// drawLogoMark desenha a marca do app: quadrado arredondado quase
// preto com borda sutil, play esmeralda e ticks de mira nos cantos.
func drawLogoMark(size int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	r := size / 5
	fillRoundRect(img, 0, 0, size, size, r, color.NRGBA{13, 13, 15, 255})
	strokeRoundRect(img, 0, 0, size, size, r, color.NRGBA{255, 255, 255, 46})
	// Play: triângulo centrado, levemente à direita (centro óptico).
	cx, cy := float64(size)*0.54, float64(size)*0.5
	half := float64(size) * 0.21
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			fx, fy := float64(x), float64(y)
			// Triângulo: x entre cx-half*0.8 e cx+half, altura
			// afunilando até a ponta.
			if fx >= cx-half*0.8 && fx <= cx+half {
				t := (fx - (cx - half*0.8)) / (half * 1.8)
				span := half * (1 - t)
				if math.Abs(fy-cy) <= span {
					img.SetNRGBA(x, y, introAccent)
				}
			}
		}
	}
	// Ticks de mira (cima/baixo/esquerda/direita), curtos e finos.
	tick := size / 9
	gap := size / 14
	w := size / 36
	if w < 2 {
		w = 2
	}
	c := color.NRGBA{15, 191, 122, 200}
	fillRect(img, size/2-w/2, gap, w, tick, c)
	fillRect(img, size/2-w/2, size-gap-tick, w, tick, c)
	fillRect(img, gap, size/2-w/2, tick, w, c)
	fillRect(img, size-gap-tick, size/2-w/2, tick, w, c)
	return img
}

// introLayers são as camadas pré-renderizadas uma única vez
// (scrim, textos, logo, variantes de blur do título) — compor cada
// frame vira só blits, sem re-rasterizar fonte nem recalcular o
// gradiente 102 vezes.
type introLayers struct {
	scrim       *image.NRGBA
	kicker      *image.NRGBA // esmeralda (clássica)
	kickerWhite *image.NRGBA // branco sobre placa esmeralda (impacto)
	title       *image.NRGBA
	titleAccent *image.NRGBA // sombra deslocada do impacto
	titleBlur   map[int]*image.NRGBA
	subtitle    *image.NRGBA
	logo        *image.NRGBA
	// v0.42.0: neon (preenchimento escuro, contorno e glow do
	// título), cinematográfico (marca na barra inferior) e
	// tipografia (o título branco vira máscara de recorte).
	titleDark    *image.NRGBA
	titleOutline *image.NRGBA
	titleGlow    *image.NRGBA
	brand        *image.NRGBA
	maskCache    sync.Map // tipografia: máscara por escala quantizada
}

func buildIntroLayers(spec introSpec, titleFace, smallFace font.Face) *introLayers {
	W, H := spec.Width, spec.Height
	style := normalizeIntroStyle(spec.Style)
	scrim := image.NewNRGBA(image.Rect(0, 0, W, H))
	for y := 0; y < H; y++ {
		fy := float64(y) / float64(H)
		for x := 0; x < W; x++ {
			fx := float64(x) / float64(W)
			var a float64
			switch style {
			case "tipografia":
				// Fundo quase preto opaco; as letras são recortadas
				// dele (punch) e o clip em duotone aparece dentro.
				a = 1
			case "neon":
				// Vinheta: o desfoque do gameplay vem do FFmpeg;
				// aqui só escurece as bordas para o letreiro ler.
				dx, dy := (fx-0.5)*1.25, (fy-0.5)*1.9
				d := math.Sqrt(dx*dx + dy*dy)
				a = 0.18 + math.Max(0, d-0.42)*0.85
				a = math.Min(0.72, a)
			case "cinematografico":
				// Véu leve + vinheta; as barras do letterbox são
				// desenhadas por frame (fecham e abrem).
				dx, dy := (fx-0.5)*1.2, (fy-0.5)*1.8
				d := math.Sqrt(dx*dx + dy*dy)
				a = 0.14 + math.Max(0, d-0.5)*0.7
				a = math.Min(0.6, a)
			case "minimalista":
				// Vinheta central suave: escurece o miolo onde o
				// título centrado mora, sem apagar o gameplay.
				dx, dy := (fx-0.5)*1.15, (fy-0.56)*1.7
				d := math.Sqrt(dx*dx + dy*dy)
				a = math.Max(0, 0.74-d*0.95)
			case "impacto":
				// Base bem escura para o título gigante respirar.
				if fy > 0.34 {
					a = math.Pow((fy-0.34)/0.66, 1.35) * 0.9
				}
				if fx < 0.6 {
					a += (1 - fx/0.6) * 0.3 * math.Max(0, fy-0.2)
				}
				a = math.Min(0.93, a)
			default: // classica (v0.26.0, sem mudança)
				base := 0.0
				if fy > 0.42 {
					base = math.Pow((fy-0.42)/0.58, 1.6) * 0.82
				}
				left := 0.0
				if fx < 0.55 {
					left = (1 - fx/0.55) * 0.38 * math.Max(0, fy-0.25)
				}
				a = math.Min(0.88, base+left)
			}
			if a > 0.003 {
				scrim.SetNRGBA(x, y, color.NRGBA{6, 6, 8, uint8(a * 255)})
			}
		}
	}
	titleTracking := H * 4 / 1080
	if style == "minimalista" {
		titleTracking = H * 14 / 1080 // tracking largo, ar editorial
	}
	if style == "cinematografico" {
		titleTracking = H * 10 / 1080 // espaçado, ar de cartaz de filme
	}
	if style == "tipografia" {
		titleTracking = 0 // letras coladas, massa tipográfica
	}
	logoSize := H * 84 / 1080
	if style == "minimalista" {
		logoSize = H * 64 / 1080
	}
	// Os estilos novos preservam a caixa que o Yan digitou
	// (jogador continua jogador, como nos previews aprovados).
	titleText := strings.ToUpper(spec.Title)
	kickerText := "CS2-CLIPEI APRESENTA"
	switch style {
	case "neon", "tipografia":
		titleText = spec.Title
		kickerText = "FRAGMOVIE"
	case "cinematografico":
		titleText = spec.Title
		kickerText = "UM FRAGMOVIE"
	}
	layers := &introLayers{
		scrim:       scrim,
		kicker:      renderText(smallFace, kickerText, H*10/1080+2, introAccent),
		kickerWhite: renderText(smallFace, kickerText, H*8/1080+2, color.NRGBA{16, 10, 4, 255}),
		title:       renderText(titleFace, titleText, titleTracking, introWhite),
		titleAccent: renderText(titleFace, titleText, titleTracking, introAccent),
		titleBlur:   map[int]*image.NRGBA{},
		subtitle:    renderText(smallFace, strings.ToUpper(spec.Subtitle), H*8/1080+2, introMuted),
		logo:        drawLogoMark(logoSize),
		brand:       renderText(smallFace, "CS2-CLIPEI", H*12/1080+2, introMuted),
	}
	if style == "neon" {
		// Interior escuro quente + contorno luminoso + glow largo:
		// o tubo do letreiro é o contorno, não o preenchimento.
		layers.titleDark = renderText(titleFace, titleText, titleTracking,
			color.NRGBA{38, 18, 4, 255})
		layers.titleOutline = outlineOf(layers.title, maxInt(2, H*3/1080),
			color.NRGBA{255, 190, 130, 255})
		layers.titleGlow = glowOf(layers.titleOutline)
	}
	return layers
}

// fillParallelogram desenha um retângulo inclinado (placa/faixa
// diagonal do estilo impacto e do cartão por clip).
func fillParallelogram(img *image.NRGBA, x, y, w, h int, skew float64, c color.NRGBA) {
	for row := 0; row < h; row++ {
		shift := int(skew * float64(h-row))
		fillRect(img, x+shift, y+row, w, 1, c)
	}
}

func (l *introLayers) blurredTitle(radius int) *image.NRGBA {
	if radius < 1 {
		return l.title
	}
	if img, ok := l.titleBlur[radius]; ok {
		return img
	}
	img := boxBlur(l.title, radius)
	l.titleBlur[radius] = img
	return img
}

// introFrame compõe um frame da intro no tempo t (segundos), no
// estilo escolhido.
func introFrame(spec introSpec, layers *introLayers, t float64) *image.NRGBA {
	switch normalizeIntroStyle(spec.Style) {
	case "minimalista":
		return introFrameMinimalista(spec, layers, t)
	case "impacto":
		return introFrameImpacto(spec, layers, t)
	case "neon":
		return introFrameNeon(spec, layers, t)
	case "cinematografico":
		return introFrameCinematografico(spec, layers, t)
	case "tipografia":
		return introFrameTipografia(spec, layers, t)
	default:
		return introFrameClassica(spec, layers, t)
	}
}

// introFrameMinimalista: centrada e quieta — logo pequeno, título
// com tracking largo, linha esmeralda fina que cresce do centro e
// subtítulo. Só fade + subida curta, nada deslizando de lado.
func introFrameMinimalista(spec introSpec, layers *introLayers, t float64) *image.NRGBA {
	W, H := spec.Width, spec.Height
	img := image.NewNRGBA(image.Rect(0, 0, W, H))
	outP := phase(t, introDurSec-0.6, introDurSec)
	globalAlpha := 1 - outP
	if globalAlpha <= 0 {
		return img
	}
	blit(img, layers.scrim, 0, 0, phase(t, 0, 0.6)*globalAlpha)

	cx := W / 2
	centerY := H * 56 / 100
	rise := func(p float64) int { return int((1 - p) * float64(H) * 0.018) }

	logoP := phase(t, 0.15, 0.85)
	logo := layers.logo
	blit(img, logo, cx-logo.Bounds().Dx()/2,
		centerY-H*150/1080+rise(logoP), logoP*globalAlpha)

	titleP := phase(t, 0.35, 1.15)
	title := layers.blurredTitle(int((1 - titleP) * float64(H) * 0.008))
	blit(img, title, cx-title.Bounds().Dx()/2,
		centerY-H*62/1080+rise(titleP), titleP*globalAlpha)

	// Linha esmeralda fina crescendo do centro para as bordas.
	lineP := phase(t, 0.8, 1.5)
	lineW := int(float64(W) * 0.16 * lineP)
	lineH := H * 3 / 1080
	if lineH < 2 {
		lineH = 2
	}
	fillRect(img, cx-lineW/2, centerY+H*52/1080, lineW, lineH,
		color.NRGBA{15, 191, 122, uint8(255 * globalAlpha)})

	subP := phase(t, 1.0, 1.7)
	blit(img, layers.subtitle, cx-layers.subtitle.Bounds().Dx()/2,
		centerY+H*74/1080+rise(subP), subP*globalAlpha)
	return img
}

// introFrameImpacto: título gigante inclinado com sombra esmeralda
// deslocada, kicker sobre placa esmeralda inclinada, faixa diagonal
// no canto e entrada rápida com overshoot. Energia de fragmovie
// clássico, sem virar bagunça: um acento por elemento.
func introFrameImpacto(spec introSpec, layers *introLayers, t float64) *image.NRGBA {
	W, H := spec.Width, spec.Height
	img := image.NewNRGBA(image.Rect(0, 0, W, H))
	outP := phase(t, introDurSec-0.5, introDurSec)
	globalAlpha := 1 - outP
	if globalAlpha <= 0 {
		return img
	}
	blit(img, layers.scrim, 0, 0, phase(t, 0, 0.35)*globalAlpha)

	margin := W * 72 / 1920
	if margin < 36 {
		margin = 36
	}
	const skew = 0.16
	slideOut := int(outP * float64(W) * 0.03)

	// Faixas diagonais no canto superior direito (esmeralda + escura),
	// entrando de cima.
	bandP := phase(t, 0.05, 0.55)
	bandY := -H*40/1080 + int(bandP*float64(H)*0.055)
	fillParallelogram(img, W-W*330/1920, bandY, W*260/1920, H*26/1080, -0.9,
		color.NRGBA{15, 191, 122, uint8(235 * globalAlpha)})
	fillParallelogram(img, W-W*300/1920, bandY+H*36/1080, W*200/1920, H*12/1080, -0.9,
		color.NRGBA{245, 246, 248, uint8(200 * globalAlpha)})

	// Logo no canto superior esquerdo.
	logoP := phase(t, 0.05, 0.5)
	blit(img, layers.logo, margin, margin-int((1-logoP)*float64(H)*0.03), logoP*globalAlpha)

	titleSize := H * 150 / 1080
	baseY := H - H*120/1080

	// Kicker sobre placa esmeralda inclinada.
	kickerP := phase(t, 0.2, 0.7)
	kicker := layers.kickerWhite
	platePadX, platePadY := W*18/1920, H*8/1080
	plateX := margin - int((1-kickerP)*float64(W)*0.05) - slideOut
	plateY := baseY - int(float64(titleSize)*1.92)
	fillParallelogram(img, plateX, plateY,
		kicker.Bounds().Dx()+platePadX*2, kicker.Bounds().Dy()+platePadY*2, skew,
		color.NRGBA{15, 191, 122, uint8(255 * kickerP * globalAlpha)})
	blitSkew(img, kicker, plateX+platePadX, plateY+platePadY, kickerP*globalAlpha, skew)

	// Título: entra rápido da esquerda com overshoot, sombra
	// esmeralda deslocada atrás (o "eco" do impacto).
	titleP := easeOutBack(clamp01((t - 0.3) / 0.65))
	titleX := margin - int((1-titleP)*float64(W)*0.22) - slideOut
	titleY := baseY - int(float64(titleSize)*1.62)
	shadowOff := H * 7 / 1080
	blitSkew(img, layers.titleAccent, titleX+shadowOff, titleY+shadowOff,
		math.Min(1, titleP)*0.9*globalAlpha, skew)
	blitSkew(img, layers.title, titleX, titleY, math.Min(1, titleP)*globalAlpha, skew)

	// Subtítulo com barrinha esmeralda antes.
	subP := phase(t, 0.75, 1.25)
	subY := baseY - int(float64(titleSize)*0.22)
	subX := margin + int((1-subP)*float64(W)*0.02) - slideOut
	barW := int(float64(W) * 0.045 * subP)
	fillRect(img, subX, subY+H*10/1080, barW, H*6/1080,
		color.NRGBA{15, 191, 122, uint8(255 * globalAlpha)})
	blit(img, layers.subtitle, subX+W*105/1920, subY, subP*globalAlpha)
	return img
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// introFrameClassica é a intro original da v0.26.0, sem mudança.
func introFrameClassica(spec introSpec, layers *introLayers, t float64) *image.NRGBA {
	W, H := spec.Width, spec.Height
	img := image.NewNRGBA(image.Rect(0, 0, W, H))

	// Saída: fade + deslize para baixo nos últimos 0,6 s.
	outP := phase(t, introDurSec-0.6, introDurSec)
	globalAlpha := 1 - outP
	if globalAlpha <= 0 {
		return img
	}
	slideOut := int(outP * float64(H) * 0.02)

	// Scrim: gradiente escuro da base e da esquerda (pré-renderizado).
	blit(img, layers.scrim, 0, 0, phase(t, 0, 0.5)*globalAlpha)

	margin := W * 72 / 1920
	if margin < 36 {
		margin = 36
	}
	baseY := H - H*150/1080 + slideOut // linha de base do bloco

	// Barra esmeralda vertical que cresce à esquerda do título.
	barP := phase(t, 0.15, 0.75)
	titleSize := H * 108 / 1080
	barH := int(float64(titleSize) * 2.05 * barP)
	barW := W * 10 / 1920
	if barW < 5 {
		barW = 5
	}
	barX := margin
	barY := baseY - int(float64(titleSize)*1.72)
	fillRect(img, barX, barY+(int(float64(titleSize)*2.05)-barH), barW, barH,
		color.NRGBA{15, 191, 122, uint8(255 * globalAlpha)})

	textX := margin + barW + W*28/1920

	// Kicker.
	kickerP := phase(t, 0.25, 0.85)
	blit(img, layers.kicker, textX+int((1-kickerP)*float64(W)*0.02),
		baseY-int(float64(titleSize)*1.78), kickerP*globalAlpha)

	// Título: desliza da esquerda, fade e blur que resolve.
	titleP := phase(t, 0.35, 1.15)
	title := layers.blurredTitle(int((1 - titleP) * float64(H) * 0.012))
	blit(img, title, textX-int((1-titleP)*float64(W)*0.035),
		baseY-int(float64(titleSize)*1.62), titleP*globalAlpha)

	// Subtítulo.
	subP := phase(t, 0.7, 1.3)
	blit(img, layers.subtitle, textX, baseY-int(float64(titleSize)*0.28), subP*globalAlpha)

	// Logo no canto superior esquerdo, fade + leve escala via
	// deslize (a marca já nasce no tamanho final).
	logoP := phase(t, 0.1, 0.7)
	blit(img, layers.logo, margin, margin-int((1-logoP)*float64(H)*0.02), logoP*globalAlpha)

	return img
}

// loadDrawFont carrega a fonte bold/black do sistema usada em
// tudo que é desenhado (intro, cartão por clip).
func loadDrawFont() (*opentype.Font, error) {
	fontPath := findIntroFont()
	if fontPath == "" {
		return nil, fmt.Errorf("nenhuma fonte do sistema encontrada para desenhar (procuradas Arial Black/Segoe UI/Arial em C:\\Windows\\Fonts)")
	}
	raw, err := os.ReadFile(fontPath)
	if err != nil {
		return nil, err
	}
	parsed, err := opentype.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("fonte %s ilegível: %w", fontPath, err)
	}
	return parsed, nil
}

func faceAt(parsed *opentype.Font, size float64) (font.Face, error) {
	return opentype.NewFace(parsed, &opentype.FaceOptions{
		Size: size, DPI: 72, Hinting: font.HintingFull,
	})
}

// writePNGSequence escreve frames PNG (prefix-000.png...) em dir,
// em paralelo, e devolve o padrão de entrada do FFmpeg.
func writePNGSequence(dir, prefix string, frames int, frameAt func(i int) *image.NRGBA) (string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	workers := runtime.NumCPU()
	if workers > 8 {
		workers = 8
	}
	if workers < 1 {
		workers = 1
	}
	jobs := make(chan int)
	errCh := make(chan error, 1)
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			enc := png.Encoder{CompressionLevel: png.BestSpeed}
			for i := range jobs {
				img := frameAt(i)
				path := filepath.Join(dir, fmt.Sprintf("%s-%03d.png", prefix, i))
				f, err := os.Create(path)
				if err == nil {
					err = enc.Encode(f, img)
					_ = f.Close()
				}
				if err != nil {
					select {
					case errCh <- err:
					default:
					}
					return
				}
			}
		}()
	}
	for i := 0; i < frames; i++ {
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	select {
	case err := <-errCh:
		return "", err
	default:
	}
	return filepath.Join(dir, prefix+"-%03d.png"), nil
}

// introTitleSize: tamanho do título por estilo (em px a 1080p).
func introTitleSize(style string, height int) float64 {
	switch normalizeIntroStyle(style) {
	case "minimalista":
		return float64(height) * 74 / 1080
	case "impacto":
		return float64(height) * 150 / 1080
	case "neon":
		return float64(height) * 175 / 1080
	case "cinematografico":
		return float64(height) * 155 / 1080
	case "tipografia":
		return float64(height) * 240 / 1080
	default:
		return float64(height) * 108 / 1080
	}
}

// generateIntroFrames escreve a sequência PNG da intro em dir e
// devolve o padrão de entrada do FFmpeg (intro-%03d.png).
func generateIntroFrames(spec introSpec, dir string) (string, error) {
	parsed, err := loadDrawFont()
	if err != nil {
		return "", err
	}
	titleSize := introTitleSize(spec.Style, spec.Height)
	titleFace, err := faceAt(parsed, titleSize)
	if err != nil {
		return "", err
	}
	// Título comprido encolhe para caber (antes ele era cortado na
	// borda): mede e reduz proporcionalmente, uma vez.
	probe := renderText(titleFace, spec.Title, spec.Height*14/1080, introWhite)
	maxW := float64(spec.Width) * 0.9
	if normalizeIntroStyle(spec.Style) == "tipografia" {
		maxW = float64(spec.Width) * 0.94 // massa tipográfica quase na borda
	}
	if float64(probe.Bounds().Dx()) > maxW && probe.Bounds().Dx() > 0 {
		titleFace, err = faceAt(parsed, titleSize*maxW/float64(probe.Bounds().Dx()))
		if err != nil {
			return "", err
		}
	}
	smallFace, err := faceAt(parsed, float64(spec.Height)*30/1080)
	if err != nil {
		return "", err
	}
	layers := buildIntroLayers(spec, titleFace, smallFace)
	// Pré-aquece as variantes de blur (o mapa é lido em paralelo);
	// só clássica/minimalista usam blur de título.
	if st := normalizeIntroStyle(spec.Style); st == "classica" || st == "minimalista" {
		for r := 1; r <= int(float64(spec.Height)*0.012)+1; r++ {
			layers.blurredTitle(r)
		}
	}
	frames := int(introDurSec * introFPS)
	return writePNGSequence(dir, "intro", frames, func(i int) *image.NRGBA {
		return introFrame(spec, layers, float64(i)/introFPS)
	})
}
