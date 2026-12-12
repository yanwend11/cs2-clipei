package main

// Miniatura automática da compilação (v0.30.0) + dados da partida
// para o upload: ao terminar uma compilação, o app gera um PNG
// 1280x720 ao lado do MP4 ("<video>-miniatura.png") no padrão da
// miniatura do README — frame forte da melhor kill, tipografia
// grande à esquerda com barra laranja, logo do app e play laranja
// no canto — e grava um sidecar "<video>.compilacao.json" com os
// dados reais dos clips (mapa, placar, jogador, K/D) para o
// título/descrição automáticos do YouTube nascerem pré-preenchidos
// e editáveis. Nada é inventado: clip sem metadado contribui só
// com o que o nome do arquivo entrega, e campo sem dado some.
//
// A melhor kill sai do metadado dos clips (multi-kill, headshot e
// arma pesam); sem metadado nenhum, o frame é representativo do
// clip mais longo. Falha na miniatura nunca derruba a compilação:
// o job só avisa no log e o vídeo sai sem PNG.

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	_ "image/jpeg"
	"image/png"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"golang.org/x/image/draw"
)

const (
	thumbW = 1280
	thumbH = 720
)

// thumbnailPathFor é o PNG ao lado do vídeo da compilação.
func thumbnailPathFor(videoPath string) string {
	return strings.TrimSuffix(videoPath, filepath.Ext(videoPath)) + "-miniatura.png"
}

// compilationMetaPath é o sidecar com os dados da compilação.
func compilationMetaPath(videoPath string) string {
	return videoPath + ".compilacao.json"
}

// compilationClipInfo resume um clip da compilação para a
// miniatura/sugestão (metadado quando existe, nome do arquivo
// quando não).
type compilationClipInfo struct {
	Path    string
	Meta    ClipMeta
	HasMeta bool
}

// compilationMeta é o sidecar gravado ao lado da compilação.
type compilationMeta struct {
	Version     int               `json:"version"`
	Title       string            `json:"title,omitempty"` // título da intro/canal
	Clips       int               `json:"clips"`
	Thumbnail   string            `json:"thumbnail,omitempty"` // nome do PNG ao lado
	ClipMetas   []ClipMeta        `json:"clipMetas,omitempty"`
	ClipNames   []string          `json:"clipNames,omitempty"` // p/ clips sem metadado
	Best        *bestKillPickJSON `json:"best,omitempty"`
	GeneratedAt string            `json:"generatedAt,omitempty"`
}

type bestKillPickJSON struct {
	Map      string `json:"map,omitempty"`
	Player   string `json:"player,omitempty"`
	Round    int    `json:"round,omitempty"`
	Weapon   string `json:"weapon,omitempty"`
	Headshot bool   `json:"headshot,omitempty"`
	Kills    int    `json:"kills,omitempty"` // kills do clip da melhor jogada
	Label    string `json:"label,omitempty"` // ACE/4K/HEADSHOT/...
}

// bestKillPick é a escolha do frame da miniatura.
type bestKillPick struct {
	ClipIndex int
	Offset    float64 // segundos dentro do clip
	Meta      ClipMeta
	HasMeta   bool
	Kill      ClipKillMeta
	HasKill   bool
	Label     string // destaque desenhado (ACE, 4K, HEADSHOT...)
	Score     float64
}

// weaponWeight: arma incomum/difícil vale mais como destaque.
func weaponWeight(weapon string) float64 {
	w := strings.ToLower(weapon)
	switch {
	case strings.Contains(w, "knife") || strings.Contains(w, "bayonet") ||
		strings.Contains(w, "karambit") || strings.Contains(w, "faca"):
		return 6
	case strings.Contains(w, "awp"):
		return 4
	case strings.Contains(w, "desert eagle") || strings.Contains(w, "revolver"):
		return 3.5
	case strings.Contains(w, "ssg"):
		return 3
	case strings.Contains(w, "grenade") || strings.Contains(w, "molotov") ||
		strings.Contains(w, "incendiary"):
		return 3
	case strings.Contains(w, "nova") || strings.Contains(w, "xm1014") ||
		strings.Contains(w, "mag-7") || strings.Contains(w, "sawed"):
		return 2.5
	case strings.Contains(w, "zeus") || strings.Contains(w, "taser"):
		return 5
	default:
		return 1
	}
}

// highlightLabel nomeia a jogada do clip: ACE/4K/3K pelo tamanho
// do multi-kill; senão o feito da kill (faca, headshot de AWP...).
func highlightLabel(meta ClipMeta, kill ClipKillMeta) string {
	switch n := len(meta.Kills); {
	case n >= 5:
		return "ACE"
	case n == 4:
		return "4K"
	case n == 3:
		return "3K"
	case n == 2:
		return "DOUBLE KILL"
	}
	w := strings.ToLower(kill.Weapon)
	switch {
	case weaponWeight(kill.Weapon) >= 6:
		return "FACA!"
	case strings.Contains(w, "awp") && kill.Headshot:
		return "AWP HEADSHOT"
	case strings.Contains(w, "desert eagle") && kill.Headshot:
		return "DEAGLE HEADSHOT"
	case kill.Headshot:
		return "HEADSHOT"
	case kill.Weapon != "":
		return strings.ToUpper(kill.Weapon)
	default:
		return "FRAGMOVIE"
	}
}

// pickBestKill escolhe clip+instante do frame: multi-kill e
// headshots do clip pesam, arma/headshot da kill pesam, kill mais
// tarde desempata (clímax do multi). Sem metadado em nenhum clip,
// devolve frame representativo (40% do clip mais longo).
func pickBestKill(clips []string, durations []float64) bestKillPick {
	best := bestKillPick{ClipIndex: -1, Score: math.Inf(-1)}
	for i, c := range clips {
		meta, ok := readClipMeta(c)
		if !ok || len(meta.Kills) == 0 {
			continue
		}
		clipBase := float64(len(meta.Kills)-1) * 4
		for _, k := range meta.Kills {
			if k.Headshot {
				clipBase += 1.2
			}
		}
		for j, k := range meta.Kills {
			score := clipBase + weaponWeight(k.Weapon) + float64(j)*0.4
			if k.Headshot {
				score += 2
			}
			if score > best.Score {
				best = bestKillPick{
					ClipIndex: i, Offset: k.Offset, Meta: meta, HasMeta: true,
					Kill: k, HasKill: true, Label: highlightLabel(meta, k),
					Score: score,
				}
			}
		}
	}
	if best.ClipIndex >= 0 {
		// Um respiro depois do tiro: killfeed já entrou e o
		// frame ainda é o da jogada.
		best.Offset += 0.12
		return best
	}
	// Sem metadado: clip mais longo, frame representativo.
	idx, longest := 0, -1.0
	for i := range clips {
		d := 0.0
		if i < len(durations) {
			d = durations[i]
		}
		if d > longest {
			idx, longest = i, d
		}
	}
	offset := 1.0
	if longest > 2 {
		offset = longest * 0.4
	}
	pick := bestKillPick{ClipIndex: idx, Offset: offset, Label: "FRAGMOVIE"}
	if meta, ok := readClipMeta(clips[idx]); ok {
		pick.Meta, pick.HasMeta = meta, true
	}
	return pick
}

// thumbnailTexts monta os textos desenhados a partir da escolha —
// só dado real (mapa/round/jogador/arma do metadado ou do nome).
func thumbnailTexts(pick bestKillPick, clipPath string) (kicker, line1, line2, sub string) {
	mapName, player, round := "", "", 0
	if pick.HasMeta {
		mapName, player, round = pick.Meta.Map, pick.Meta.Player, pick.Meta.Round
	}
	if mapName == "" || player == "" {
		nameMap, namePlayer := parseClipName(filepath.Base(clipPath))
		if mapName == "" {
			mapName = nameMap
		}
		if player == "" {
			player = namePlayer
		}
	}
	pretty := prettyMapName(mapName)
	var kick []string
	if pretty != "" {
		kick = append(kick, strings.ToUpper(pretty))
	}
	if round > 0 {
		kick = append(kick, fmt.Sprintf("ROUND %d", round))
	}
	kicker = strings.Join(kick, " · ")
	if kicker == "" {
		kicker = "CS2-CLIPEI"
	}
	line1 = pick.Label
	if line1 == "" {
		line1 = "FRAGMOVIE"
	}
	switch {
	case player != "":
		line2 = strings.ToUpper(player)
	case pretty != "" && !strings.EqualFold(line1, pretty):
		line2 = strings.ToUpper(pretty)
	default:
		line2 = "FRAGMOVIE"
	}
	var subs []string
	if pick.HasKill && pick.Kill.Weapon != "" {
		w := pick.Kill.Weapon
		if pick.Kill.Headshot {
			w += " · headshot"
		}
		subs = append(subs, w)
	}
	if pick.HasMeta && len(pick.Meta.Kills) > 1 {
		subs = append(subs, fmt.Sprintf("%d kills no round", len(pick.Meta.Kills)))
	}
	if len(subs) == 0 {
		subs = append(subs, "clips automáticos da demo de CS2")
	}
	return kicker, line1, line2, strings.Join(subs, " · ")
}

// drawThumbnail compõe a miniatura sobre o frame (1280x720):
// scrim à esquerda/base, barra laranja vertical, kicker com
// tracking, destaque gigante (laranja quando é multi-kill/ace,
// branco senão), jogador em branco/laranja, subtítulo, logo com
// wordmark no topo e play laranja no canto inferior direito —
// o padrão da miniatura do README.
func drawThumbnail(frame image.Image, kicker, line1, line2, sub string) (*image.NRGBA, error) {
	parsed, err := loadDrawFont()
	if err != nil {
		return nil, err
	}
	img := image.NewNRGBA(image.Rect(0, 0, thumbW, thumbH))
	draw.CatmullRom.Scale(img, img.Bounds(), frame, frame.Bounds(), draw.Src, nil)

	// Scrim: escurece esquerda e base para o texto respirar
	// sobre qualquer gameplay, sem apagar o frame.
	for y := 0; y < thumbH; y++ {
		fy := float64(y) / thumbH
		for x := 0; x < thumbW; x++ {
			fx := float64(x) / thumbW
			a := 0.0
			if fx < 0.72 {
				a += math.Pow(1-fx/0.72, 1.5) * 0.72
			}
			if fy > 0.45 {
				a += math.Pow((fy-0.45)/0.55, 1.6) * 0.45
			}
			if a > 0.86 {
				a = 0.86
			}
			if a <= 0.003 {
				continue
			}
			c := img.NRGBAAt(x, y)
			keep := 1 - a
			img.SetNRGBA(x, y, color.NRGBA{
				uint8(float64(c.R) * keep), uint8(float64(c.G) * keep),
				uint8(float64(c.B) * keep), 255,
			})
		}
	}

	text := func(size float64, s string, tracking int, c color.NRGBA, maxW int) *image.NRGBA {
		for {
			face, err := faceAt(parsed, size)
			if err != nil {
				return image.NewNRGBA(image.Rect(0, 0, 1, 1))
			}
			layer := renderText(face, s, tracking, c)
			if layer.Bounds().Dx() <= maxW || size <= 28 {
				if layer.Bounds().Dx() > maxW {
					// Corta com reticências no menor tamanho.
					for len([]rune(s)) > 4 && layer.Bounds().Dx() > maxW {
						s = string([]rune(s)[:len([]rune(s))-2]) + "…"
						layer = renderText(face, s, tracking, c)
					}
				}
				return layer
			}
			size *= float64(maxW) / float64(layer.Bounds().Dx()) * 0.98
		}
	}
	shadow := func(layer *image.NRGBA, x, y int) {
		// Sombra suave deslocada (preto translúcido da silhueta).
		dark := image.NewNRGBA(layer.Bounds())
		for yy := 0; yy < layer.Bounds().Dy(); yy++ {
			for xx := 0; xx < layer.Bounds().Dx(); xx++ {
				if a := layer.NRGBAAt(xx, yy).A; a > 0 {
					dark.SetNRGBA(xx, yy, color.NRGBA{0, 0, 0, a})
				}
			}
		}
		blit(img, boxBlur(dark, 3), x+4, y+5, 0.55)
		blit(img, layer, x, y, 1)
	}

	margin := 64
	maxTextW := thumbW * 68 / 100

	// Logo + wordmark no topo esquerdo.
	logo := drawLogoMark(56)
	blit(img, logo, margin, 44, 1)
	word := text(34, "cs2-clipei", 0, introWhite, 320)
	shadow(word, margin+72, 44+(56-word.Bounds().Dy())/2)

	// Bloco principal ancorado na base, como no README.
	kickLayer := text(30, kicker, 6, introOrange, maxTextW)
	line1Color := introWhite
	line2Color := introOrange
	if line1 == "ACE" || strings.HasSuffix(line1, "K") && len(line1) == 2 {
		line1Color, line2Color = introOrange, introWhite
	}
	l1 := text(118, line1, 1, line1Color, maxTextW)
	l2 := text(92, line2, 1, line2Color, maxTextW)
	subLayer := text(30, sub, 1, introMuted, maxTextW)

	barW := 12
	textX := margin + barW + 30
	baseY := thumbH - 64 // base do subtítulo
	subY := baseY - subLayer.Bounds().Dy()
	l2Y := subY - 14 - l2.Bounds().Dy()
	l1Y := l2Y - 6 - l1.Bounds().Dy()
	kickY := l1Y - 18 - kickLayer.Bounds().Dy()

	// Barra laranja vertical acompanhando o bloco.
	barTop := kickY + 4
	fillRect(img, margin, barTop, barW, baseY-barTop, introOrange)

	shadow(kickLayer, textX, kickY)
	shadow(l1, textX, l1Y)
	shadow(l2, textX, l2Y)
	shadow(subLayer, textX, subY)

	// Play laranja no canto inferior direito (README).
	cx, cy, r := thumbW-118, thumbH-112, 62
	for y := cy - r; y <= cy+r; y++ {
		for x := cx - r; x <= cx+r; x++ {
			dx, dy := float64(x-cx), float64(y-cy)
			if dx*dx+dy*dy <= float64(r*r) && x >= 0 && x < thumbW && y >= 0 && y < thumbH {
				img.SetNRGBA(x, y, introOrange)
			}
		}
	}
	// Triângulo escuro centrado (centro óptico levemente à direita).
	half := float64(r) * 0.42
	tcx, tcy := float64(cx)+6, float64(cy)
	for y := 0; y < thumbH; y++ {
		for x := 0; x < thumbW; x++ {
			fx, fy := float64(x), float64(y)
			if fx >= tcx-half*0.8 && fx <= tcx+half {
				t := (fx - (tcx - half*0.8)) / (half * 1.8)
				if math.Abs(fy-tcy) <= half*(1-t) {
					img.SetNRGBA(x, y, color.NRGBA{16, 10, 4, 255})
				}
			}
		}
	}
	return img, nil
}

// extractThumbFrame tira o frame do clip no instante escolhido,
// já 1280x720 (scale+crop) com leve realce de cor/contraste.
func extractThumbFrame(ctx context.Context, clipPath string, offset float64) (image.Image, error) {
	tmp, err := os.CreateTemp("", "cs2clipei-thumb-*.png")
	if err != nil {
		return nil, err
	}
	tmpPath := tmp.Name()
	_ = tmp.Close()
	defer os.Remove(tmpPath)
	if offset < 0 {
		offset = 0
	}
	args := []string{"-y", "-ss", strconv.FormatFloat(offset, 'f', 3, 64),
		"-i", clipPath, "-frames:v", "1",
		"-vf", fmt.Sprintf("scale=%d:%d:force_original_aspect_ratio=increase,crop=%d:%d,eq=saturation=1.15:contrast=1.05,unsharp=5:5:0.6",
			thumbW, thumbH, thumbW, thumbH),
		tmpPath}
	cmd := exec.CommandContext(ctx, ffmpegExe(), args...)
	hideWindow(cmd)
	if out, err := cmd.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("ffmpeg não extraiu o frame da miniatura: %v (%s)",
			err, strings.TrimSpace(string(out)))
	}
	f, err := os.Open(tmpPath)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	return img, err
}

// generateCompilationThumbnail gera o PNG ao lado do vídeo e o
// sidecar de dados. Devolve o caminho do PNG ("" se falhou —
// quem chama só avisa no log, a compilação já está pronta).
func generateCompilationThumbnail(ctx context.Context, videoPath, title string,
	clips []string, durations []float64) (string, bestKillPick, error) {
	pick := pickBestKill(clips, durations)
	clipPath := clips[pick.ClipIndex]
	frame, err := extractThumbFrame(ctx, clipPath, pick.Offset)
	if err != nil {
		return "", pick, err
	}
	kicker, line1, line2, sub := thumbnailTexts(pick, clipPath)
	img, err := drawThumbnail(frame, kicker, line1, line2, sub)
	if err != nil {
		return "", pick, err
	}
	out := thumbnailPathFor(videoPath)
	tmp := out + ".tmp.png"
	f, err := os.Create(tmp)
	if err != nil {
		return "", pick, err
	}
	encErr := png.Encode(f, img)
	closeErr := f.Close()
	if encErr != nil || closeErr != nil {
		_ = os.Remove(tmp)
		if encErr != nil {
			return "", pick, encErr
		}
		return "", pick, closeErr
	}
	if err := os.Rename(tmp, out); err != nil {
		_ = os.Remove(tmp)
		return "", pick, err
	}
	return out, pick, nil
}

// writeCompilationMeta grava o sidecar de dados da compilação
// (mapas/placar/K-D reais dos clips + melhor jogada + miniatura).
func writeCompilationMeta(videoPath, title string, clips []string,
	thumbPath string, pick bestKillPick, generatedAt string) error {
	meta := compilationMeta{
		Version: 1, Title: title, Clips: len(clips), GeneratedAt: generatedAt,
	}
	if thumbPath != "" {
		meta.Thumbnail = filepath.Base(thumbPath)
	}
	for _, c := range clips {
		if m, ok := readClipMeta(c); ok {
			meta.ClipMetas = append(meta.ClipMetas, m)
		} else {
			meta.ClipNames = append(meta.ClipNames, filepath.Base(c))
		}
	}
	if pick.HasMeta || pick.HasKill {
		meta.Best = &bestKillPickJSON{
			Map: pick.Meta.Map, Player: pick.Meta.Player, Round: pick.Meta.Round,
			Weapon: pick.Kill.Weapon, Headshot: pick.Kill.Headshot,
			Kills: len(pick.Meta.Kills), Label: pick.Label,
		}
	}
	b, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return err
	}
	tmp := compilationMetaPath(videoPath) + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, compilationMetaPath(videoPath))
}

func readCompilationMeta(videoPath string) (compilationMeta, bool) {
	b, err := os.ReadFile(compilationMetaPath(videoPath))
	if err != nil {
		return compilationMeta{}, false
	}
	var meta compilationMeta
	if json.Unmarshal(b, &meta) != nil || meta.Version != 1 {
		return compilationMeta{}, false
	}
	return meta, true
}

// --- Agregação para título/descrição automáticos ---

type matchFacts struct {
	Map            string
	Player         string
	HasScore       bool
	TeamScore      int
	OpponentScore  int
	HasPlayerStats bool
	Kills          int
	Deaths         int
	Assists        int
	Clips          int
}

type compilationFacts struct {
	Player      string
	Maps        []string // nomes bonitos, ordem de aparição
	Clips       int
	TotalKills  int // kills nos clips (só metadado)
	Headshots   int
	HasKillData bool
	Matches     []matchFacts
	Best        *bestKillPickJSON
	Title       string // título da intro/canal (fallback)
}

func aggregateFacts(meta compilationMeta) compilationFacts {
	facts := compilationFacts{Clips: meta.Clips, Best: meta.Best, Title: meta.Title}
	seenMap := map[string]bool{}
	playerCount := map[string]int{}
	matchIdx := map[string]int{}
	addMapPlayer := func(mapName, player string) {
		if pretty := prettyMapName(mapName); pretty != "" && !seenMap[pretty] {
			seenMap[pretty] = true
			facts.Maps = append(facts.Maps, pretty)
		}
		if player != "" {
			playerCount[player]++
		}
	}
	for _, m := range meta.ClipMetas {
		addMapPlayer(m.Map, m.Player)
		if len(m.Kills) > 0 {
			facts.HasKillData = true
		}
		facts.TotalKills += len(m.Kills)
		for _, k := range m.Kills {
			if k.Headshot {
				facts.Headshots++
			}
		}
		if m.HasScore || m.HasPlayerStats {
			key := strings.Join([]string{m.Map, m.Player,
				strconv.Itoa(m.TeamScore), strconv.Itoa(m.OpponentScore),
				strconv.Itoa(m.PlayerKills), strconv.Itoa(m.PlayerDeaths),
				strconv.Itoa(m.PlayerAssists)}, "|")
			if i, ok := matchIdx[key]; ok {
				facts.Matches[i].Clips++
			} else {
				matchIdx[key] = len(facts.Matches)
				facts.Matches = append(facts.Matches, matchFacts{
					Map: prettyMapName(m.Map), Player: m.Player,
					HasScore: m.HasScore, TeamScore: m.TeamScore,
					OpponentScore: m.OpponentScore, HasPlayerStats: m.HasPlayerStats,
					Kills: m.PlayerKills, Deaths: m.PlayerDeaths,
					Assists: m.PlayerAssists, Clips: 1,
				})
			}
		}
	}
	for _, name := range meta.ClipNames {
		mapName, player := parseClipName(name)
		addMapPlayer(mapName, player)
	}
	if facts.Clips == 0 {
		facts.Clips = len(meta.ClipMetas) + len(meta.ClipNames)
	}
	// Jogador mais frequente (empate: primeiro a aparecer vence
	// pela ordenação estável da contagem máxima).
	bestN := 0
	for _, m := range meta.ClipMetas {
		if playerCount[m.Player] > bestN {
			bestN, facts.Player = playerCount[m.Player], m.Player
		}
	}
	if facts.Player == "" {
		for _, name := range meta.ClipNames {
			_, player := parseClipName(name)
			if player != "" && playerCount[player] > bestN {
				bestN, facts.Player = playerCount[player], player
			}
		}
	}
	return facts
}

func kdRatio(kills, deaths int) string {
	if deaths <= 0 {
		return ""
	}
	return strings.Replace(fmt.Sprintf("%.2f", float64(kills)/float64(deaths)), ".", ",", 1)
}

// suggestYoutubeTexts monta título/descrição/tags só com dado
// real; o que não existe, não entra. Título respeita os 100
// caracteres do YouTube cortando o sufixo opcional primeiro.
func suggestYoutubeTexts(facts compilationFacts) (title, description, tags string) {
	mapLabel := ""
	if len(facts.Maps) == 1 {
		mapLabel = facts.Maps[0]
	}
	highlight := ""
	if facts.Best != nil && facts.Best.Label != "" && facts.Best.Label != "FRAGMOVIE" {
		highlight = facts.Best.Label
		// "DOUBLE KILL"/"HEADSHOT" crus no título ficam longos;
		// multi-kill e feitos raros é que vendem o clique.
		if highlight == "DOUBLE KILL" || highlight == "HEADSHOT" {
			highlight = ""
		}
	}
	score := ""
	if len(facts.Matches) == 1 && facts.Matches[0].HasScore {
		score = fmt.Sprintf("%d–%d", facts.Matches[0].TeamScore, facts.Matches[0].OpponentScore)
	}
	var core string
	switch {
	case facts.Player != "" && highlight != "" && mapLabel != "":
		core = fmt.Sprintf("%s %s no %s", facts.Player, highlight, mapLabel)
	case facts.Player != "" && mapLabel != "":
		core = fmt.Sprintf("%s no %s", facts.Player, mapLabel)
	case facts.Player != "" && highlight != "":
		core = fmt.Sprintf("%s %s", facts.Player, highlight)
	case facts.Player != "":
		core = facts.Player
	case mapLabel != "":
		core = "Fragmovie no " + mapLabel
	case facts.Title != "":
		core = facts.Title
	default:
		core = "Fragmovie CS2"
	}
	title = core
	if score != "" {
		title += " (" + score + ")"
	}
	if !strings.Contains(strings.ToLower(title), "fragmovie") {
		if len([]rune(title+" | Fragmovie CS2")) <= 100 {
			title += " | Fragmovie CS2"
		}
	}
	if len([]rune(title)) > 100 {
		title = string([]rune(title)[:97]) + "…"
	}

	var lines []string
	intro := "Fragmovie de CS2"
	if facts.Player != "" {
		intro += " com os melhores momentos de " + facts.Player
	}
	if mapLabel != "" {
		intro += " no " + mapLabel
	} else if len(facts.Maps) > 1 {
		intro += " (" + strings.Join(facts.Maps, ", ") + ")"
	}
	lines = append(lines, intro+".", "")
	for _, m := range facts.Matches {
		var parts []string
		if m.Map != "" {
			parts = append(parts, m.Map)
		}
		if m.HasScore {
			parts = append(parts, fmt.Sprintf("placar %d–%d", m.TeamScore, m.OpponentScore))
		}
		if m.HasPlayerStats {
			kda := fmt.Sprintf("K/D/A %d/%d/%d", m.Kills, m.Deaths, m.Assists)
			if kd := kdRatio(m.Kills, m.Deaths); kd != "" {
				kda += " (K/D " + kd + ")"
			}
			parts = append(parts, kda)
		}
		if len(parts) > 0 {
			lines = append(lines, "• Partida: "+strings.Join(parts, " · "))
		}
	}
	if facts.Clips > 0 {
		line := fmt.Sprintf("• %d clips", facts.Clips)
		if facts.HasKillData && facts.TotalKills > 0 {
			line += fmt.Sprintf(" · %d kills", facts.TotalKills)
			if facts.Headshots > 0 {
				line += fmt.Sprintf(" (%d headshots)", facts.Headshots)
			}
		}
		lines = append(lines, line)
	}
	if facts.Best != nil && facts.Best.Label != "" && facts.Best.Label != "FRAGMOVIE" {
		line := "• Melhor jogada: " + facts.Best.Label
		if facts.Best.Weapon != "" {
			line += " de " + facts.Best.Weapon
		}
		if pretty := prettyMapName(facts.Best.Map); pretty != "" {
			line += " no " + pretty
		}
		if facts.Best.Round > 0 {
			line += fmt.Sprintf(", round %d", facts.Best.Round)
		}
		lines = append(lines, line)
	}
	lines = append(lines, "",
		"Gerado com o cs2-clipei — da demo do CS2 ao fragmovie, sem editor.", "")
	hash := []string{"#CS2", "#CounterStrike2", "#Fragmovie"}
	for _, m := range facts.Maps {
		tag := "#" + strings.ReplaceAll(m, " ", "")
		hash = append(hash, tag)
	}
	lines = append(lines, strings.Join(hash, " "))
	description = strings.Join(lines, "\n")

	tagList := []string{"cs2", "counter-strike 2", "fragmovie", "highlights"}
	for _, m := range facts.Maps {
		tagList = append(tagList, strings.ToLower(m))
	}
	if facts.Player != "" {
		tagList = append(tagList, facts.Player)
	}
	sort.Strings(tagList[4:]) // mapas/jogador em ordem estável
	tags = strings.Join(tagList, ", ")
	return title, description, tags
}

// thumbnailPreviewDataURL: prévia pequena (JPEG) da miniatura
// gerada para a UI mostrar antes do upload. "" se não houver.
func thumbnailPreviewDataURL(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return ""
	}
	small := image.NewNRGBA(image.Rect(0, 0, 480, 270))
	draw.CatmullRom.Scale(small, small.Bounds(), img, img.Bounds(), draw.Src, nil)
	var buf bytes.Buffer
	if jpeg.Encode(&buf, small, &jpeg.Options{Quality: 82}) != nil {
		return ""
	}
	return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
}
