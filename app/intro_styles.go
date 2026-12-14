package main

// Estilos de intro escolhidos pelo Yan dos previews de
// 2026-12-12 (v0.42.0): neon, cinematográfico e tipografia.
//
// Como cada um se monta (PNGs com alpha sobre o primeiro clip,
// ~3,4 s, sem tela preta — a saída sempre devolve o gameplay):
//   - neon: o gameplay desfocado/escurecido é uma camada FFmpeg
//     na compilação (introFxFilter); aqui vai o letreiro —
//     contorno luminoso com glow, acendendo com flicker de placa
//     de neon e pulsando de leve nas batidas da música.
//   - cinematográfico: barras de letterbox desenhadas por frame
//     (fecham, seguram, abrem revelando o clip), grão de filme
//     como camada FFmpeg, título espaçado que respira.
//   - tipografia: fundo quase preto com as letras RECORTADAS
//     (alpha furado); o clip em duotone esmeralda (camada FFmpeg)
//     roda dentro das letras. No fim as letras crescem e o fundo
//     some — o vídeo toma a tela.

import (
	"image"
	"image/color"
	"math"
)

// beatPulse: 1 no instante da batida, decaindo em ~0,18 s.
// Sem batidas (preset limpo/sem música) devolve 0.
func beatPulse(beats []float64, t float64) float64 {
	p := 0.0
	for _, b := range beats {
		if t >= b && t-b < 0.6 {
			if v := math.Exp(-(t - b) / 0.18); v > p {
				p = v
			}
		}
	}
	return p
}

// outlineOf extrai o contorno da máscara do texto: pixels do
// glifo que estão a até `r` px da borda (máscara menos a máscara
// erodida). É o tubo do letreiro neon.
func outlineOf(mask *image.NRGBA, r int, c color.NRGBA) *image.NRGBA {
	b := mask.Bounds()
	out := image.NewNRGBA(b)
	alpha := func(x, y int) uint8 {
		if x < 0 || y < 0 || x >= b.Dx() || y >= b.Dy() {
			return 0
		}
		return mask.Pix[y*mask.Stride+x*4+3]
	}
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			a := alpha(x, y)
			if a == 0 {
				continue
			}
			eroded := a
			for dy := -r; dy <= r && eroded > 0; dy++ {
				for dx := -r; dx <= r; dx++ {
					if v := alpha(x+dx, y+dy); v < eroded {
						eroded = v
					}
				}
			}
			edge := int(a) - int(eroded)
			if edge <= 0 {
				continue
			}
			i := y*out.Stride + x*4
			out.Pix[i+0] = c.R
			out.Pix[i+1] = c.G
			out.Pix[i+2] = c.B
			out.Pix[i+3] = uint8(edge)
		}
	}
	return out
}

// scaleNRGBA redimensiona com interpolação bilinear em alpha
// pré-multiplicado (sem franja escura nas bordas).
func scaleNRGBA(src *image.NRGBA, w, h int) *image.NRGBA {
	if w < 1 || h < 1 {
		return image.NewNRGBA(image.Rect(0, 0, 1, 1))
	}
	sb := src.Bounds()
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		fy := (float64(y)+0.5)*float64(sb.Dy())/float64(h) - 0.5
		y0 := int(math.Floor(fy))
		ty := fy - float64(y0)
		for x := 0; x < w; x++ {
			fx := (float64(x)+0.5)*float64(sb.Dx())/float64(w) - 0.5
			x0 := int(math.Floor(fx))
			tx := fx - float64(x0)
			var acc [4]float64
			for _, p := range []struct {
				dx, dy int
				w      float64
			}{
				{0, 0, (1 - tx) * (1 - ty)}, {1, 0, tx * (1 - ty)},
				{0, 1, (1 - tx) * ty}, {1, 1, tx * ty},
			} {
				sx, sy := x0+p.dx, y0+p.dy
				if sx < 0 || sy < 0 || sx >= sb.Dx() || sy >= sb.Dy() {
					continue
				}
				i := sy*src.Stride + sx*4
				a := float64(src.Pix[i+3]) / 255
				acc[0] += float64(src.Pix[i+0]) * a * p.w
				acc[1] += float64(src.Pix[i+1]) * a * p.w
				acc[2] += float64(src.Pix[i+2]) * a * p.w
				acc[3] += float64(src.Pix[i+3]) * p.w
			}
			i := y*out.Stride + x*4
			if acc[3] > 0.5 {
				af := acc[3] / 255
				for c := 0; c < 3; c++ {
					v := acc[c] / af
					if v > 255 {
						v = 255
					}
					out.Pix[i+c] = uint8(v + 0.5)
				}
				out.Pix[i+3] = uint8(acc[3] + 0.5)
			}
		}
	}
	return out
}

// glowOf: halo largo do contorno — reduz 4x, desfoca, volta ao
// tamanho. Barato e suave; o brilho fino fica com o contorno.
func glowOf(outline *image.NRGBA) *image.NRGBA {
	b := outline.Bounds()
	small := scaleNRGBA(outline, maxInt(1, b.Dx()/4), maxInt(1, b.Dy()/4))
	// Recolore para o esmeralda do app antes de desfocar.
	for i := 0; i+3 < len(small.Pix); i += 4 {
		if small.Pix[i+3] > 0 {
			small.Pix[i+0], small.Pix[i+1], small.Pix[i+2] = 15, 191, 122
		}
	}
	blurred := boxBlur(small, 5)
	return scaleNRGBA(blurred, b.Dx(), b.Dy())
}

// punch fura o alpha de dst onde a máscara tem glifo (as letras
// da tipografia viram janela para o clip em duotone).
func punch(dst, mask *image.NRGBA, x, y int, strength float64) {
	if strength <= 0 {
		return
	}
	if strength > 1 {
		strength = 1
	}
	db, mb := dst.Bounds(), mask.Bounds()
	for sy := 0; sy < mb.Dy(); sy++ {
		dy := y + sy
		if dy < 0 || dy >= db.Dy() {
			continue
		}
		for sx := 0; sx < mb.Dx(); sx++ {
			dx := x + sx
			if dx < 0 || dx >= db.Dx() {
				continue
			}
			ma := float64(mask.Pix[sy*mask.Stride+sx*4+3]) / 255 * strength
			if ma <= 0 {
				continue
			}
			di := dy*dst.Stride + dx*4 + 3
			dst.Pix[di] = uint8(float64(dst.Pix[di])*(1-ma) + 0.5)
		}
	}
}

// neonFlicker: o letreiro acendendo — dois engasgos curtos e
// firma. Transições de ~40 ms para não virar tremida.
func neonFlicker(t float64) float64 {
	seg := func(a, b, from, to float64) (float64, bool) {
		if t < a || t > b {
			return 0, false
		}
		return from + (to-from)*clamp01((t-a)/(b-a)), true
	}
	switch {
	case t < 0.22:
		return 0
	case t < 0.30:
		v, _ := seg(0.22, 0.30, 0, 0.75)
		return v
	case t < 0.40:
		v, _ := seg(0.30, 0.40, 0.75, 0.15)
		return v
	case t < 0.52:
		v, _ := seg(0.40, 0.52, 0.15, 0.95)
		return v
	case t < 0.60:
		v, _ := seg(0.52, 0.60, 0.95, 0.45)
		return v
	case t < 0.72:
		v, _ := seg(0.60, 0.72, 0.45, 1)
		return v
	default:
		return 1
	}
}

// introFrameNeon: letreiro centrado sobre o gameplay desfocado
// (camada FFmpeg). Kicker espaçado, título em contorno com glow
// pulsando na batida, linha com pontos nas pontas, subtítulo.
func introFrameNeon(spec introSpec, layers *introLayers, t float64) *image.NRGBA {
	W, H := spec.Width, spec.Height
	img := image.NewNRGBA(image.Rect(0, 0, W, H))
	outP := phase(t, introDurSec-0.55, introDurSec)
	global := 1 - outP
	if global <= 0 {
		return img
	}
	blit(img, layers.scrim, 0, 0, phase(t, 0, 0.45)*global)
	cx, cy := W/2, H*50/100

	kickerP := phase(t, 0.1, 0.7)
	blit(img, layers.kicker, cx-layers.kicker.Bounds().Dx()/2,
		cy-H*185/1080, kickerP*global)

	// Letreiro: flicker de acendimento, glow respirando na batida.
	on := neonFlicker(t) * global
	pulse := beatPulse(spec.Beats, t)
	title := layers.titleDark
	tx := cx - title.Bounds().Dx()/2
	ty := cy - title.Bounds().Dy()/2 - H*30/1080
	if layers.titleGlow != nil {
		blit(img, layers.titleGlow, tx, ty, on*(0.55+0.45*pulse))
		blit(img, layers.titleGlow, tx, ty, on*0.35*pulse)
	}
	blit(img, title, tx, ty, math.Max(on, phase(t, 0.05, 0.4)*0.85)*global)
	if layers.titleOutline != nil {
		blit(img, layers.titleOutline, tx, ty, on)
	}

	// Linha com pontos nas pontas, crescendo do centro.
	lineP := phase(t, 0.75, 1.45)
	lineW := int(float64(title.Bounds().Dx()) * lineP)
	lineY := ty + title.Bounds().Dy() + H*26/1080
	lineH := maxInt(2, H*3/1080)
	la := uint8(255 * lineP * global)
	fillRect(img, cx-lineW/2, lineY, lineW, lineH, color.NRGBA{15, 191, 122, la})
	dot := maxInt(4, H*9/1080)
	if lineP > 0.05 {
		fillRoundRect(img, cx-lineW/2-dot/2, lineY+lineH/2-dot/2, dot, dot, dot/2,
			color.NRGBA{15, 191, 122, la})
		fillRoundRect(img, cx+lineW/2-dot/2, lineY+lineH/2-dot/2, dot, dot, dot/2,
			color.NRGBA{15, 191, 122, la})
	}

	subP := phase(t, 1.0, 1.7)
	blit(img, layers.subtitle, cx-layers.subtitle.Bounds().Dx()/2,
		lineY+H*34/1080, subP*global)
	return img
}

// introFrameCinematografico: letterbox que fecha, segura com o
// título espaçado respirando (tracking abrindo de leve via
// deslize das metades não — só fade/subida curta, sem tremida) e
// abre revelando o clip. Grão vem da camada FFmpeg.
func introFrameCinematografico(spec introSpec, layers *introLayers, t float64) *image.NRGBA {
	W, H := spec.Width, spec.Height
	img := image.NewNRGBA(image.Rect(0, 0, W, H))
	// Barras: fecham em 0,7 s, abrem de 2,65 s até o fim.
	closeP := phase(t, 0, 0.7)
	openP := phase(t, 2.65, introDurSec)
	barH := int(float64(H) * 0.115 * closeP * (1 - openP))
	black := color.NRGBA{4, 4, 5, 255}
	if barH > 0 {
		fillRect(img, 0, 0, W, barH, black)
		fillRect(img, 0, H-barH, W, barH, black)
	}
	textOut := 1 - phase(t, 2.45, 3.0)
	if textOut <= 0 {
		return img
	}
	blit(img, layers.scrim, 0, 0, phase(t, 0, 0.6)*textOut)
	cx, cy := W/2, H*47/100
	rise := func(p float64) int { return int((1 - p) * float64(H) * 0.016) }

	kickerP := phase(t, 0.45, 1.2)
	blit(img, layers.kicker, cx-layers.kicker.Bounds().Dx()/2,
		cy-H*170/1080+rise(kickerP), kickerP*textOut)

	titleP := phase(t, 0.65, 1.55)
	blit(img, layers.title, cx-layers.title.Bounds().Dx()/2,
		cy-layers.title.Bounds().Dy()/2+rise(titleP), titleP*textOut)

	lineP := phase(t, 1.25, 1.95)
	lineW := int(float64(W) * 0.19 * lineP)
	lineY := cy + layers.title.Bounds().Dy()/2 + H*22/1080
	fillRect(img, cx-lineW/2, lineY, lineW, maxInt(2, H*4/1080),
		color.NRGBA{15, 191, 122, uint8(255 * lineP * textOut)})

	subP := phase(t, 1.45, 2.15)
	blit(img, layers.subtitle, cx-layers.subtitle.Bounds().Dx()/2,
		lineY+H*36/1080+rise(subP), subP*textOut)

	// Marca discreta dentro da barra inferior, como crédito.
	if barH > layers.brand.Bounds().Dy()+8 {
		brandP := phase(t, 0.9, 1.6) * (1 - openP)
		blit(img, layers.brand, cx-layers.brand.Bounds().Dx()/2,
			H-barH+(barH-layers.brand.Bounds().Dy())/2, brandP*0.9)
	}
	return img
}

// introFrameTipografia: fundo quase preto, letras recortadas
// mostrando o clip em duotone (camada FFmpeg). Entrada com as
// letras assentando, respiro de leve na batida e saída com as
// letras crescendo enquanto o fundo some — o vídeo toma a tela.
func introFrameTipografia(spec introSpec, layers *introLayers, t float64) *image.NRGBA {
	W, H := spec.Width, spec.Height
	img := image.NewNRGBA(image.Rect(0, 0, W, H))
	// Fundo: entra rápido, sai de 2,6 s ao fim.
	bgIn := phase(t, 0, 0.35)
	bgOut := phase(t, 2.6, introDurSec)
	bgAlpha := bgIn * (1 - bgOut)
	if bgAlpha <= 0 {
		return img
	}
	blit(img, layers.scrim, 0, 0, bgAlpha)

	cx, cy := W/2, H*50/100
	// Escala das letras: assenta de 0,96→1 na entrada, respira
	// +0,8% na batida, abre para 1,55 na saída.
	enterP := phase(t, 0.1, 0.9)
	scale := 0.96 + 0.04*enterP
	scale += 0.008 * beatPulse(spec.Beats, t) * (1 - bgOut)
	scale += 0.55 * easeOutCubic(bgOut)
	title := layers.title
	// Escala quantizada em passos de 0,5%: a máscara redimensionada
	// é cacheada (frames vizinhos reusam), sem degrau visível.
	scale = math.Round(scale*200) / 200
	tw := int(float64(title.Bounds().Dx()) * scale)
	th := int(float64(title.Bounds().Dy()) * scale)
	mask := title
	if tw != title.Bounds().Dx() || th != title.Bounds().Dy() {
		if cached, ok := layers.maskCache.Load(tw); ok {
			mask = cached.(*image.NRGBA)
		} else {
			mask = scaleNRGBA(title, tw, th)
			layers.maskCache.Store(tw, mask)
		}
	}
	punch(img, mask, cx-tw/2, cy-th/2-H*24/1080, bgIn)

	textAlpha := phase(t, 0.35, 1.0) * (1 - phase(t, 2.35, 2.85))
	if textAlpha > 0 {
		blit(img, layers.kicker, cx-layers.kicker.Bounds().Dx()/2,
			cy-th/2-H*120/1080, textAlpha)
		subY := cy + th/2 + H*6/1080
		blit(img, layers.subtitle, cx-layers.subtitle.Bounds().Dx()/2, subY, textAlpha)
		barW := int(float64(W) * 0.07 * phase(t, 0.8, 1.5))
		fillRect(img, cx-barW/2, subY+layers.subtitle.Bounds().Dy()+H*18/1080,
			barW, maxInt(3, H*5/1080),
			color.NRGBA{15, 191, 122, uint8(255 * textAlpha)})
	}
	return img
}
