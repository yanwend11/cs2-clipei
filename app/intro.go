package main

// Intro sobreposta do fragmovie (v0.26.0): sequência de PNGs com
// alpha desenhada em Go (mesma técnica do input overlay, mas com
// desenho de verdade) e composta pelo FFmpeg sobre os primeiros
// segundos do primeiro clip — nada de drawtext cru, que o Yan
// rejeitou como básico/feio.
//
// Desenho (identidade do app: preto/neutro + laranja):
//   - scrim em gradiente escuro subindo da base e da esquerda,
//     para o texto respirar sobre qualquer gameplay;
//   - marca do app desenhada vetorialmente (quadrado arredondado
//     quase preto, play laranja, ticks de mira) — sem depender de
//     asset binário no repo;
//   - kicker pequeno com tracking largo ("CS2-CLIPEI APRESENTA"),
//     título grande em caixa alta com peso (fonte bold/black do
//     sistema), barra laranja vertical que cresce, subtítulo com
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
	"runtime"
	"sync"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"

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
	introOrange = color.NRGBA{255, 122, 26, 255}
	introWhite  = color.NRGBA{245, 246, 248, 255}
	introMuted  = color.NRGBA{200, 204, 214, 255}
	introDark   = color.NRGBA{10, 10, 11, 255}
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
}

// easeOutCubic / easeInOutCubic: movimento com desaceleração, sem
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

func easeInOutCubic(t float64) float64 {
	if t < 0 {
		t = 0
	}
	if t > 1 {
		t = 1
	}
	if t < 0.5 {
		return 4 * t * t * t
	}
	return 1 - math.Pow(-2*t+2, 3)/2
}

// phase é o progresso 0..1 de uma janela [start,end] no tempo t,
// já com easing.
func phase(t, start, end float64) float64 {
	if end <= start {
		return 1
	}
	return easeOutCubic((t - start) / (end - start))
}

type textLayer struct {
	img *image.NRGBA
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
		sRow := src.Pix[sy*src.Stride:]
		dRow := dst.Pix[dy*dst.Stride:]
		for sx := 0; sx < sb.Dx(); sx++ {
			dx := x + sx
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
// preto com borda sutil, play laranja e ticks de mira nos cantos.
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
					img.SetNRGBA(x, y, introOrange)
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
	c := color.NRGBA{255, 122, 26, 200}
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
	scrim    *image.NRGBA
	kicker   *image.NRGBA
	title    *image.NRGBA
	titleBlur map[int]*image.NRGBA
	subtitle *image.NRGBA
	logo     *image.NRGBA
}

func buildIntroLayers(spec introSpec, titleFace, smallFace font.Face) *introLayers {
	W, H := spec.Width, spec.Height
	scrim := image.NewNRGBA(image.Rect(0, 0, W, H))
	for y := 0; y < H; y++ {
		fy := float64(y) / float64(H)
		base := 0.0
		if fy > 0.42 {
			base = math.Pow((fy-0.42)/0.58, 1.6) * 0.82
		}
		for x := 0; x < W; x++ {
			fx := float64(x) / float64(W)
			left := 0.0
			if fx < 0.55 {
				left = (1 - fx/0.55) * 0.38 * math.Max(0, fy-0.25)
			}
			a := math.Min(0.88, base+left)
			if a > 0.003 {
				scrim.SetNRGBA(x, y, color.NRGBA{6, 6, 8, uint8(a * 255)})
			}
		}
	}
	return &introLayers{
		scrim:     scrim,
		kicker:    renderText(smallFace, "CS2-CLIPEI APRESENTA", H*10/1080+2, introOrange),
		title:     renderText(titleFace, strings.ToUpper(spec.Title), H*4/1080, introWhite),
		titleBlur: map[int]*image.NRGBA{},
		subtitle:  renderText(smallFace, strings.ToUpper(spec.Subtitle), H*8/1080+2, introMuted),
		logo:      drawLogoMark(H * 84 / 1080),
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

// introFrame compõe um frame da intro no tempo t (segundos).
func introFrame(spec introSpec, layers *introLayers, t float64) *image.NRGBA {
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

	// Barra laranja vertical que cresce à esquerda do título.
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
		color.NRGBA{255, 122, 26, uint8(255 * globalAlpha)})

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

// generateIntroFrames escreve a sequência PNG da intro em dir e
// devolve o padrão de entrada do FFmpeg (intro-%03d.png).
func generateIntroFrames(spec introSpec, dir string) (string, error) {
	fontPath := findIntroFont()
	if fontPath == "" {
		return "", fmt.Errorf("nenhuma fonte do sistema encontrada para a intro (procuradas Arial Black/Segoe UI/Arial em C:\\Windows\\Fonts)")
	}
	raw, err := os.ReadFile(fontPath)
	if err != nil {
		return "", err
	}
	parsed, err := opentype.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("fonte %s ilegível: %w", fontPath, err)
	}
	titleSize := float64(spec.Height) * 108 / 1080
	smallSize := float64(spec.Height) * 30 / 1080
	titleFace, err := opentype.NewFace(parsed, &opentype.FaceOptions{
		Size: titleSize, DPI: 72, Hinting: font.HintingFull,
	})
	if err != nil {
		return "", err
	}
	smallFace, err := opentype.NewFace(parsed, &opentype.FaceOptions{
		Size: smallSize, DPI: 72, Hinting: font.HintingFull,
	})
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	layers := buildIntroLayers(spec, titleFace, smallFace)
	// Pré-aquece as variantes de blur (o mapa é lido em paralelo).
	for r := 1; r <= int(float64(spec.Height)*0.012)+1; r++ {
		layers.blurredTitle(r)
	}
	frames := int(introDurSec * introFPS)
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
				img := introFrame(spec, layers, float64(i)/introFPS)
				path := filepath.Join(dir, fmt.Sprintf("intro-%03d.png", i))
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
	return filepath.Join(dir, "intro-%03d.png"), nil
}
