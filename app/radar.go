package main

// Radar do mapa para a Biblioteca (mapa de kills estilo HLTV).
//
// Nada da Valve é redistribuído: a imagem do radar e o overview
// (pos_x/pos_y/scale) são lidos em runtime da instalação do CS2 do
// usuário — arquivos soltos em game/csgo ou dentro do pak01_dir.vpk
// (resource/overviews/<map>.txt e
// panorama/images/overheadmaps/<map>_radar_psd.vtex_c).
// Se algo não for encontrado/decodificado, devolve o overview (se
// houver) sem imagem e a UI desenha o fundo esquemático com grade.

import (
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
)

type RadarSection struct {
	Name  string  `json:"name"`  // "default", "lower", ...
	Image string  `json:"image"` // data URL PNG (vazio = sem imagem)
	MinZ  float64 `json:"minZ"`
	MaxZ  float64 `json:"maxZ"`
	HasZ  bool    `json:"hasZ"`
}

type MapRadar struct {
	Map      string         `json:"map"`
	PosX     float64        `json:"posX"`
	PosY     float64        `json:"posY"`
	Scale    float64        `json:"scale"`
	Rotate   float64        `json:"rotate"`
	HasGeo   bool           `json:"hasGeo"` // overview encontrado
	Sections []RadarSection `json:"sections"`
	Detail   string         `json:"detail"` // por que caiu no fallback, se caiu
}

var radarCache sync.Map // mapName -> MapRadar

// GetMapRadar devolve overview + imagem(ns) do radar do mapa, lidos
// da instalação do CS2. Nunca falha: sem CS2/overview/imagem, a UI
// usa o fundo esquemático.
func (a *App) GetMapRadar(mapName string) MapRadar {
	mapName = strings.ToLower(strings.TrimSpace(mapName))
	if mapName == "" || strings.ContainsAny(mapName, `/\`) {
		return MapRadar{Map: mapName, Detail: "mapa desconhecido"}
	}
	if cached, ok := radarCache.Load(mapName); ok {
		return cached.(MapRadar)
	}
	radar := a.loadMapRadar(mapName)
	radarCache.Store(mapName, radar)
	return radar
}

func (a *App) loadMapRadar(mapName string) MapRadar {
	out := MapRadar{Map: mapName, Sections: []RadarSection{}}
	csgoDir := a.csgoDir()
	if csgoDir == "" {
		out.Detail = "CS2 não encontrado — radar esquemático"
		return out
	}

	// Fonte de arquivos: soltos primeiro, depois o pak01.
	var pak *vpkArchive
	readFile := func(rel string) ([]byte, error) {
		if b, err := os.ReadFile(filepath.Join(csgoDir, filepath.FromSlash(rel))); err == nil {
			return b, nil
		}
		if pak == nil {
			p, err := openVPK(filepath.Join(csgoDir, "pak01_dir.vpk"))
			if err != nil {
				return nil, err
			}
			pak = p
		}
		return pak.read(rel)
	}

	overviewRaw, err := readFile("resource/overviews/" + mapName + ".txt")
	if err != nil {
		out.Detail = "overview do mapa não encontrado na instalação do CS2 — radar esquemático"
		return out
	}
	ov := parseOverview(string(overviewRaw))
	if ov.Scale <= 0 {
		out.Detail = "overview sem scale válido — radar esquemático"
		return out
	}
	out.PosX, out.PosY, out.Scale, out.Rotate, out.HasGeo = ov.PosX, ov.PosY, ov.Scale, ov.Rotate, true

	sections := ov.Sections
	if len(sections) == 0 {
		sections = []overviewSection{{Name: "default"}}
	}
	missing := []string{}
	for _, s := range sections {
		sec := RadarSection{Name: s.Name, MinZ: s.MinZ, MaxZ: s.MaxZ, HasZ: s.HasZ}
		// default → <map>_radar_psd; lower → <map>_lower_radar_psd
		// (variantes sem _psd também existem em mapas antigos).
		base := mapName + "_radar_psd"
		if s.Name != "default" {
			base = mapName + "_" + s.Name + "_radar_psd"
		}
		img := ""
		for _, cand := range []string{base, strings.TrimSuffix(base, "_psd")} {
			raw, err := readFile("panorama/images/overheadmaps/" + cand + ".vtex_c")
			if err != nil {
				continue
			}
			png, err := decodeVTexPNG(raw)
			if err != nil {
				missing = append(missing, fmt.Sprintf("%s: %v", cand, err))
				continue
			}
			img = "data:image/png;base64," + base64.StdEncoding.EncodeToString(png)
			break
		}
		if img == "" {
			missing = append(missing, base+" não encontrado/decodificado")
		}
		sec.Image = img
		out.Sections = append(out.Sections, sec)
	}
	if len(missing) > 0 {
		out.Detail = "imagem do radar indisponível (" + strings.Join(missing, "; ") + ") — fundo esquemático com as coordenadas do overview"
	}
	return out
}

// csgoDir deriva game/csgo a partir do cs2.exe configurado/detectado
// (game/bin/win64/cs2.exe).
func (a *App) csgoDir() string {
	cs2 := a.store.settings.CS2Path
	if cs2 == "" || !fileExists(cs2) {
		cs2 = detectCS2()
	}
	if cs2 == "" {
		return ""
	}
	// .../game/bin/win64/cs2.exe → .../game/csgo
	game := filepath.Dir(filepath.Dir(filepath.Dir(cs2)))
	dir := filepath.Join(game, "csgo")
	if st, err := os.Stat(dir); err == nil && st.IsDir() {
		return dir
	}
	return ""
}

type overviewSection struct {
	Name string
	MinZ float64
	MaxZ float64
	HasZ bool
}

type overview struct {
	PosX, PosY, Scale, Rotate float64
	Sections                  []overviewSection
}

var kvPair = regexp.MustCompile(`"([^"]+)"\s+"([^"]*)"`)

// parseOverview lê o KeyValues de resource/overviews/<map>.txt.
// Só interessam pos_x/pos_y/scale/rotate e o bloco verticalsections
// (mapas de dois níveis, ex.: Nuke/Vertigo), com AltitudeMin/Max.
func parseOverview(text string) overview {
	var ov overview
	// Bloco verticalsections separado para não confundir chaves.
	sectionsText := ""
	if i := strings.Index(strings.ToLower(text), "verticalsections"); i >= 0 {
		if j := strings.Index(text[i:], "{"); j >= 0 {
			depth, start := 0, i+j
			for k := start; k < len(text); k++ {
				switch text[k] {
				case '{':
					depth++
				case '}':
					depth--
					if depth == 0 {
						sectionsText = text[start : k+1]
						text = text[:i] + text[k+1:]
						k = len(text)
					}
				}
			}
		}
	}
	for _, m := range kvPair.FindAllStringSubmatch(text, -1) {
		v, err := strconv.ParseFloat(strings.TrimSpace(m[2]), 64)
		if err != nil {
			continue
		}
		switch strings.ToLower(m[1]) {
		case "pos_x":
			ov.PosX = v
		case "pos_y":
			ov.PosY = v
		case "scale":
			ov.Scale = v
		case "rotate":
			ov.Rotate = v
		}
	}
	if sectionsText != "" {
		// "nome" { "AltitudeMin" "-10000" "AltitudeMax" "-495" }
		secRe := regexp.MustCompile(`"([^"]+)"\s*\{([^{}]*)\}`)
		for _, m := range secRe.FindAllStringSubmatch(sectionsText, -1) {
			sec := overviewSection{Name: strings.ToLower(m[1])}
			for _, kv := range kvPair.FindAllStringSubmatch(m[2], -1) {
				v, err := strconv.ParseFloat(strings.TrimSpace(kv[2]), 64)
				if err != nil {
					continue
				}
				switch strings.ToLower(kv[1]) {
				case "altitudemin":
					sec.MinZ, sec.HasZ = v, true
				case "altitudemax":
					sec.MaxZ, sec.HasZ = v, true
				}
			}
			ov.Sections = append(ov.Sections, sec)
		}
	}
	return ov
}

// worldToRadar converte coordenadas do mundo para frações 0..1 do
// radar (imagem quadrada de 1024 no overview). Espelhado na UI.
//
// O "rotate" do overview NÃO rotaciona esta projeção: a imagem do
// radar já vem orientada. Prova no de_dust2 (rotate=1): os ícones
// de loading do próprio overview (bombA 0.80/0.16, bombB 0.21/0.12,
// TSpawn 0.39/0.91, CTSpawn 0.62/0.21) batem com a fórmula direta
// sobre as coordenadas reais desses lugares. Rotacionar os pontos
// jogava as kills para a margem preta do mapa (bug v0.12.0).
func worldToRadar(ov overview, x, y float64) (float64, float64) {
	if ov.Scale <= 0 {
		return 0, 0
	}
	rx := (x - ov.PosX) / ov.Scale / 1024
	ry := (ov.PosY - y) / ov.Scale / 1024
	return rx, ry
}

// clampRadarPoint contém um ponto projetado na área do radar
// (0..1). Posições legitimamente fora do overview (queda, spawn
// fora da área, ragdoll) viram marcador na borda em vez de ponto
// perdido fora da imagem; o bool avisa que houve clamp para a UI
// indicar a direção. Espelhado na UI.
func clampRadarPoint(rx, ry float64) (float64, float64, bool) {
	cx := min(max(rx, 0), 1)
	cy := min(max(ry, 0), 1)
	return cx, cy, cx != rx || cy != ry
}
