package main

// Cartão por clip (v0.29.0, etapa 2 do fragmovie): lower-third
// desenhado em Go (PNGs com alpha, mesma técnica da intro) no
// início de cada clip da compilação, com o mapa e o round vindos
// do metadado do clip — placa escura inclinada, barra esmeralda,
// nome do mapa grande e detalhe com tracking ("ROUND 12 ·
// 3 KILLS"). Nada de drawtext básico.
//
// Clip sem metadado: mostra só o que o nome do arquivo entrega
// (mapa/round do padrão que o próprio app gera); sem nem isso,
// não mostra cartão nenhum — nunca inventa dado. O nome do
// jogador não entra no cartão.

import (
	"fmt"
	"image"
	"image/color"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/image/font"
)

const (
	cardFPS    = 30
	cardDurSec = 2.6
)

// prettyMapName: de_dust2 -> "Dust II", de_ancient -> "Ancient"
// (mesma regra da UI em App.jsx).
func prettyMapName(mapName string) string {
	base := mapName
	for _, p := range []string{"de_", "cs_", "ar_"} {
		base = strings.TrimPrefix(base, p)
	}
	if base == "dust2" {
		return "Dust II"
	}
	base = strings.ReplaceAll(base, "_", " ")
	if base == "" {
		return ""
	}
	return strings.ToUpper(base[:1]) + base[1:]
}

var clipRoundInName = regexp.MustCompile(`(?i)round0*(\d+)`)

// clipCardText monta os textos do cartão a partir do metadado
// (preferido) ou do nome do arquivo. ok=false = sem dado nenhum,
// sem cartão.
func clipCardText(meta ClipMeta, hasMeta bool, clipPath string) (mapLabel, detail string, ok bool) {
	mapName, round, kills := "", 0, 0
	if hasMeta {
		mapName, round, kills = meta.Map, meta.Round, len(meta.Kills)
	}
	if mapName == "" || round == 0 {
		// Completa com o que o nome do arquivo entrega (clips
		// antigos/avulsos gerados pelo app).
		nameMap, _ := parseClipName(filepath.Base(clipPath))
		if mapName == "" {
			mapName = nameMap
		}
		if round == 0 {
			if m := clipRoundInName.FindStringSubmatch(filepath.Base(clipPath)); m != nil {
				round, _ = strconv.Atoi(m[1])
			}
		}
	}
	mapLabel = prettyMapName(mapName)
	if mapLabel == "" {
		return "", "", false
	}
	var parts []string
	if round > 0 {
		parts = append(parts, fmt.Sprintf("ROUND %d", round))
	}
	if kills == 1 {
		parts = append(parts, "1 KILL")
	} else if kills > 1 {
		parts = append(parts, fmt.Sprintf("%d KILLS", kills))
	}
	return mapLabel, strings.Join(parts, " · "), true
}

type clipCardSpec struct {
	MapLabel string // ex.: "Dust II" (caixa alta aplicada)
	Detail   string // ex.: "ROUND 12 · 3 KILLS" ("" = só o mapa)
	Width    int
	Height   int
}

type clipCardLayers struct {
	mapText *image.NRGBA
	detail  *image.NRGBA // nil sem detalhe
}

func buildClipCardLayers(spec clipCardSpec, mapFace, smallFace font.Face) *clipCardLayers {
	l := &clipCardLayers{
		mapText: renderText(mapFace, strings.ToUpper(spec.MapLabel), spec.Height*3/1080, introWhite),
	}
	if spec.Detail != "" {
		l.detail = renderText(smallFace, strings.ToUpper(spec.Detail), spec.Height*7/1080+2, introAccent)
	}
	return l
}

// clipCardFrame compõe um frame do cartão no tempo t (segundos
// desde o início do cartão): entra deslizando da esquerda com
// fade, segura, sai deslizando + fade nos últimos 0,5 s.
func clipCardFrame(spec clipCardSpec, layers *clipCardLayers, t float64) *image.NRGBA {
	W, H := spec.Width, spec.Height
	img := image.NewNRGBA(image.Rect(0, 0, W, H))
	inP := phase(t, 0, 0.45)
	outP := phase(t, cardDurSec-0.5, cardDurSec)
	alpha := inP * (1 - outP)
	if alpha <= 0 {
		return img
	}
	slide := int((1-inP)*float64(W)*0.045) + int(outP*float64(W)*0.02)

	margin := W * 72 / 1920
	if margin < 36 {
		margin = 36
	}
	padX := W * 26 / 1920
	padY := H * 16 / 1080
	barW := W * 8 / 1920
	if barW < 4 {
		barW = 4
	}
	textW := layers.mapText.Bounds().Dx()
	textH := layers.mapText.Bounds().Dy()
	if layers.detail != nil {
		if dw := layers.detail.Bounds().Dx(); dw > textW {
			textW = dw
		}
		textH += layers.detail.Bounds().Dy() + H*4/1080
	}
	plateW := barW + padX*2 + textW
	plateH := padY*2 + textH
	// Acima do HUD inferior (vida/armadura), sem cobrir a mira.
	plateX := margin - slide
	plateY := H - H*104/1080 - plateH
	const skew = 0.07

	// Placa escura inclinada com borda sutil no topo.
	fillParallelogram(img, plateX, plateY, plateW, plateH, skew,
		color.NRGBA{8, 8, 10, uint8(205 * alpha)})
	fillParallelogram(img, plateX, plateY, plateW, maxInt(2, H*2/1080), skew,
		color.NRGBA{255, 255, 255, uint8(52 * alpha)})
	// Barra esmeralda à esquerda.
	fillParallelogram(img, plateX, plateY, barW, plateH, skew,
		color.NRGBA{15, 191, 122, uint8(255 * alpha)})

	textX := plateX + barW + padX
	textY := plateY + padY
	blitSkew(img, layers.mapText, textX, textY, alpha, skew)
	if layers.detail != nil {
		blitSkew(img, layers.detail, textX,
			textY+layers.mapText.Bounds().Dy()+H*4/1080, alpha, skew)
	}
	return img
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// generateClipCardFrames escreve a sequência PNG do cartão em dir
// e devolve o padrão de entrada do FFmpeg (card-%03d.png).
func generateClipCardFrames(spec clipCardSpec, dir string) (string, error) {
	parsed, err := loadDrawFont()
	if err != nil {
		return "", err
	}
	mapFace, err := faceAt(parsed, float64(spec.Height)*54/1080)
	if err != nil {
		return "", err
	}
	smallFace, err := faceAt(parsed, float64(spec.Height)*26/1080)
	if err != nil {
		return "", err
	}
	layers := buildClipCardLayers(spec, mapFace, smallFace)
	frames := int(cardDurSec * cardFPS)
	return writePNGSequence(dir, "card", frames, func(i int) *image.NRGBA {
		return clipCardFrame(spec, layers, float64(i)/cardFPS)
	})
}
