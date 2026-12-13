package main

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Skins: troca finish de arma/luva e modelo+finish de faca
// (v0.8.0, ex.: Classic -> Butterfly Doppler) reescrevendo uma
// CÓPIA temporária da demo com o sidecar Rust próprio (skins/,
// source2-demo vendorizado com patch, MIT/Apache; abordagem
// FragLight MIT com atribuição — ver skins/vendor/PATCH.md).
// A demo original nunca é tocada; falha numa troca = as outras
// seguem, aviso no job.log. Subconjunto honesto: arma/luva só
// finish de item que já tem skin, mesmo modelo; sem agentes.
// Stickers (5 slots + wear) e charm (troca ou adição com posição
// padrão conhecida por arma) entraram na v0.41.0, provados em
// parse na demo de referência; o visual no CS2 só o PC do usuário
// confirma.
// Catálogo de nomes/paints: ByMykel/CSGO-API (MIT), baixado em
// runtime com cache local — nenhum asset da Valve no app/repo.

//go:embed skin/cs2clipei-skins.exe
var skinSidecarExe []byte

// sha256Hex confere o hash do sidecar embutido/extraído antes de
// executar (mesma disciplina dos downloads pinados do setup).
func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

const skinSidecarSHA256 = "4e39ca1ee6aa88943e0dd5974ee11a7b9bc6e14ee9740b1ce84a49c7dfe72c7c"

const skinCatalogURL = "https://raw.githubusercontent.com/ByMykel/CSGO-API/main/public/api/en/skins.json"
const stickerCatalogURL = "https://raw.githubusercontent.com/ByMykel/CSGO-API/main/public/api/en/stickers.json"
const charmCatalogURL = "https://raw.githubusercontent.com/ByMykel/CSGO-API/main/public/api/en/keychains.json"

// weaponDefByName mapeia o nome da arma no catálogo para o
// defindex do item no jogo (só armas/facas cujo finish dá para
// trocar sem trocar o modelo).
var weaponDefByName = map[string]int{
	"Desert Eagle": 1, "Dual Berettas": 2, "Five-SeveN": 3, "Glock-18": 4,
	"AK-47": 7, "AUG": 8, "AWP": 9, "FAMAS": 10, "G3SG1": 11, "Galil AR": 13,
	"M249": 14, "M4A4": 16, "MAC-10": 17, "P90": 19, "MP5-SD": 23,
	"UMP-45": 24, "XM1014": 25, "PP-Bizon": 26, "MAG-7": 27, "Negev": 28,
	"Sawed-Off": 29, "Tec-9": 30, "P2000": 32, "MP7": 33, "MP9": 34,
	"Nova": 35, "P250": 36, "SCAR-20": 38, "SG 553": 39, "SSG 08": 40,
	"M4A1-S": 60, "USP-S": 61, "CZ75-Auto": 63, "R8 Revolver": 64,
	"Bayonet": 500, "Flip Knife": 505, "Gut Knife": 506, "Karambit": 507,
	"M9 Bayonet": 508, "Huntsman Knife": 509, "Falchion Knife": 512,
	"Bowie Knife": 514, "Butterfly Knife": 515, "Shadow Daggers": 516,
	"Paracord Knife": 517, "Survival Knife": 518, "Ursus Knife": 519,
	"Navaja Knife": 520, "Nomad Knife": 521, "Stiletto Knife": 522,
	"Talon Knife": 523, "Classic Knife": 503, "Skeleton Knife": 525,
	"Kukri Knife":       526,
	"Bloodhound Gloves": 5027, "Sport Gloves": 5030, "Driver Gloves": 5031,
	"Hand Wraps": 5032, "Moto Gloves": 5033, "Specialist Gloves": 5034,
	"Hydra Gloves": 5035, "Broken Fang Gloves": 5036,
}

type SkinOption struct {
	Name       string  `json:"name"`
	WeaponName string  `json:"weaponName"`
	DefIndex   int     `json:"defIndex"`
	Paint      int     `json:"paint"`
	MinFloat   float64 `json:"minFloat"`
	MaxFloat   float64 `json:"maxFloat"`
	Image      string  `json:"image"` // URL no catálogo (baixada em runtime pela UI)
	Slot       string  `json:"slot"`  // "arma" | "faca" | "luva"
}

// skinSlotOf classifica o defindex no slot visual correspondente.
func skinSlotOf(def int) string {
	switch {
	case def >= 5000:
		return "luva"
	case def >= 500:
		return "faca"
	default:
		return "arma"
	}
}

type catalogEntry struct {
	Name   string `json:"name"`
	Weapon struct {
		Name string `json:"name"`
	} `json:"weapon"`
	PaintIndex string  `json:"paint_index"`
	MinFloat   float64 `json:"min_float"`
	MaxFloat   float64 `json:"max_float"`
	Image      string  `json:"image"`
}

func parseSkinCatalog(b []byte) ([]SkinOption, error) {
	var entries []catalogEntry
	if err := json.Unmarshal(b, &entries); err != nil {
		return nil, err
	}
	var out []SkinOption
	for _, e := range entries {
		def, ok := weaponDefByName[e.Weapon.Name]
		if !ok {
			continue
		}
		paint, err := strconv.Atoi(e.PaintIndex)
		if err != nil || paint <= 0 {
			continue
		}
		out = append(out, SkinOption{Name: e.Name, WeaponName: e.Weapon.Name,
			DefIndex: def, Paint: paint, MinFloat: e.MinFloat, MaxFloat: e.MaxFloat,
			Image: e.Image, Slot: skinSlotOf(def)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// fetchCatalog baixa um catálogo público com cache local de 7
// dias (mesma disciplina p/ skins, stickers e charms).
func fetchCatalog(url, cacheName, label string) ([]byte, error) {
	cache := filepath.Join(dataDir(), cacheName)
	if fi, err := os.Stat(cache); err == nil && time.Since(fi.ModTime()) < 7*24*time.Hour {
		if b, err := os.ReadFile(cache); err == nil && len(b) > 0 {
			return b, nil
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("baixar catálogo de %s: %w", label, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("baixar catálogo de %s: HTTP %d", label, resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return nil, err
	}
	_ = os.MkdirAll(dataDir(), 0o755)
	_ = os.WriteFile(cache, b, 0o644)
	return b, nil
}

// ListSkinCatalog baixa (com cache de 7 dias) o catálogo público de
// skins e devolve só as trocáveis pelo subconjunto suportado.
func (a *App) ListSkinCatalog() ([]SkinOption, error) {
	b, err := fetchCatalog(skinCatalogURL, "skins-catalog.json", "skins")
	if err != nil {
		return nil, err
	}
	out, err := parseSkinCatalog(b)
	if err != nil {
		return nil, fmt.Errorf("catálogo de skins inválido: %w", err)
	}
	return out, nil
}

// DecorOption é um sticker ou charm do catálogo público. O ID é o
// def_index do item — o mesmo número que vai p/ a demo (bits-int).
type DecorOption struct {
	ID    int    `json:"id"`
	Name  string `json:"name"`
	Image string `json:"image"` // URL no catálogo (baixada em runtime pela UI)
}

type decorCatalogEntry struct {
	Name     string `json:"name"`
	DefIndex string `json:"def_index"`
	Image    string `json:"image"`
}

func parseDecorCatalog(b []byte) ([]DecorOption, error) {
	var entries []decorCatalogEntry
	if err := json.Unmarshal(b, &entries); err != nil {
		return nil, err
	}
	seen := map[int]bool{}
	var out []DecorOption
	for _, e := range entries {
		id, err := strconv.Atoi(e.DefIndex)
		if err != nil || id <= 0 || seen[id] || e.Name == "" {
			continue
		}
		seen[id] = true
		out = append(out, DecorOption{ID: id, Name: e.Name, Image: e.Image})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// ListStickerCatalog baixa (com cache) o catálogo de stickers.
func (a *App) ListStickerCatalog() ([]DecorOption, error) {
	b, err := fetchCatalog(stickerCatalogURL, "stickers-catalog.json", "stickers")
	if err != nil {
		return nil, err
	}
	out, err := parseDecorCatalog(b)
	if err != nil {
		return nil, fmt.Errorf("catálogo de stickers inválido: %w", err)
	}
	return out, nil
}

// ListCharmCatalog baixa (com cache) o catálogo de charms
// (keychains no nome do catálogo público).
func (a *App) ListCharmCatalog() ([]DecorOption, error) {
	b, err := fetchCatalog(charmCatalogURL, "charms-catalog.json", "charms")
	if err != nil {
		return nil, err
	}
	out, err := parseDecorCatalog(b)
	if err != nil {
		return nil, fmt.Errorf("catálogo de charms inválido: %w", err)
	}
	return out, nil
}

func ensureSkinSidecar() (string, error) {
	if got := sha256Hex(skinSidecarExe); got != skinSidecarSHA256 {
		return "", fmt.Errorf("sidecar de skins embutido com hash inesperado; reinstale o cs2-clipei")
	}
	dir := filepath.Join(toolsDir(), "skin")
	path := filepath.Join(dir, "cs2clipei-skins.exe")
	if b, err := os.ReadFile(path); err == nil && sha256Hex(b) == skinSidecarSHA256 {
		return path, nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(path, skinSidecarExe, 0o755); err != nil {
		return "", err
	}
	return path, nil
}

// skinSlotKey identifica um slot para deduplicação: faca e luva
// são únicas; arma é uma por defindex (AK + M4 + AWP + Deagle...).
func skinSlotKey(sl SkinSlot) string {
	if sl.Slot == "arma" && sl.DefIndex > 0 {
		return "arma:" + strconv.Itoa(sl.DefIndex)
	}
	return sl.Slot
}

// hasDecoration diz se o slot de arma tem sticker ou charm
// escolhido (v0.41.0) — vale mesmo sem troca de paint.
func hasDecoration(sl SkinSlot) bool {
	if sl.Slot != "arma" {
		return false
	}
	if sl.Charm.ID > 0 {
		return true
	}
	for _, st := range sl.Stickers {
		if st.ID > 0 {
			return true
		}
	}
	return false
}

// activeSkinSlots devolve os slots preenchidos (paint > 0 ou
// stickers/charm): todas as armas escolhidas (uma por defindex),
// depois faca e luva.
func activeSkinSlots(s Settings) []SkinSlot {
	seen := map[string]bool{}
	var armas, resto []SkinSlot
	for _, sl := range s.SkinSlots {
		if sl.DefIndex <= 0 || (sl.Paint <= 0 && !hasDecoration(sl)) || seen[skinSlotKey(sl)] {
			continue
		}
		seen[skinSlotKey(sl)] = true
		if sl.Slot == "arma" {
			armas = append(armas, sl)
		} else {
			resto = append(resto, sl)
		}
	}
	sort.Slice(armas, func(i, j int) bool { return armas[i].DefIndex < armas[j].DefIndex })
	sort.Slice(resto, func(i, j int) bool { return resto[i].Slot < resto[j].Slot })
	return append(armas, resto...)
}

// weaponDefsUsedInClips devolve os defindexes das armas com que
// o jogador matou dentro das janelas dos clipes selecionados
// dele. É o cruzamento loadout × clipes (v0.45.1): arma que não
// aparece nos clipes não é tentada — antes o loadout inteiro era
// tentado em cada jogador e cada arma ausente virava um
// "Troca de skin falhou" no log. Sem nenhuma arma conhecida
// (summary antigo/sem nome), devolve vazio e o chamador não filtra.
func weaponDefsUsedInClips(entry LibraryEntry, clips []ClipSelection, playerSteamID string) map[int]bool {
	used := map[int]bool{}
	for _, k := range entry.Summary.Kills {
		if k.AttackerSteamID != playerSteamID {
			continue
		}
		inClip := false
		for _, c := range clips {
			if c.PlayerSteamID == playerSteamID &&
				k.Tick >= c.Sequence.StartTick && k.Tick <= c.Sequence.EndTick {
				inClip = true
				break
			}
		}
		if !inClip {
			continue
		}
		name := k.Weapon
		if alias, ok := weaponIconAliases[name]; ok {
			name = alias
		}
		if def, ok := weaponDefByName[name]; ok {
			used[def] = true
		}
	}
	return used
}

// filterSkinSlotsForClips separa os slots relevantes p/ os clipes
// do jogador: arma só entra se ele a usa nos clipes; faca e luva
// sempre entram (faca troca de modelo; luva de outro modelo é
// classificada como ignorada, não falha). used vazio = sem
// informação, não filtra nada. Devolve (relevantes, ignoradas),
// contando paint e decoração como trocas separadas.
func filterSkinSlotsForClips(slots []SkinSlot, used map[int]bool) ([]SkinSlot, int) {
	if len(used) == 0 {
		return slots, 0
	}
	var relevant []SkinSlot
	skipped := 0
	for _, sl := range slots {
		if sl.Slot == "arma" && !used[sl.DefIndex] {
			if sl.Paint > 0 {
				skipped++
			}
			if hasDecoration(sl) {
				skipped++
			}
			continue
		}
		relevant = append(relevant, sl)
	}
	return relevant, skipped
}

// isSkinSkip diz se o aviso do sidecar é só "item não está nesta
// demo" (arma ausente ou luva de outro modelo): isso não é
// falha, é troca ignorada — entra no resumo, não no spam de erro.
func isSkinSkip(warning string) bool {
	return strings.Contains(warning, "não encontrada nesta demo")
}

// rewriteDemoSkins aplica todas as trocas em cadeia sobre cópias
// temporárias (demo-skin-1.dem, demo-skin-2.dem...): por arma,
// primeiro o finish (se escolhido), depois stickers/charm (se
// escolhidos). Falha numa troca não derruba as outras: segue com
// a última cópia boa e registra o aviso. Item ausente na demo
// conta como ignorada, não aviso. Devolve (caminho final ou "",
// detalhes, avisos, ignoradas).
func rewriteDemoSkins(ctx context.Context, demoPath, playerSteamID, dir string, slots []SkinSlot) (string, []string, []string, int) {
	cur := demoPath
	step := 0
	skipped := 0
	var details, warnings []string
	next := func() string {
		step++
		return filepath.Join(dir, fmt.Sprintf("demo-skin-%d.dem", step))
	}
	for _, sl := range slots {
		if sl.Paint > 0 {
			outPath := next()
			detail, err := rewriteDemoSkin(ctx, cur, playerSteamID, outPath, sl)
			if err != nil {
				if isSkinSkip(err.Error()) {
					skipped++
				} else {
					warnings = append(warnings, fmt.Sprintf("%s: %v", skinSlotSummary(sl), err))
				}
			} else {
				details = append(details, skinSlotSummary(sl)+" ("+detail+")")
				cur = outPath
			}
		}
		if hasDecoration(sl) {
			outPath := next()
			detail, warn, err := rewriteDemoDecor(ctx, cur, playerSteamID, outPath, sl)
			if err != nil {
				if isSkinSkip(err.Error()) {
					skipped++
				} else {
					warnings = append(warnings, fmt.Sprintf("%s: %v", decorSummary(sl), err))
				}
			} else {
				details = append(details, decorSummary(sl)+" ("+detail+")")
				cur = outPath
				if warn != "" {
					warnings = append(warnings, warn)
				}
			}
		}
	}
	if cur == demoPath {
		return "", details, warnings, skipped
	}
	return cur, details, warnings, skipped
}

// charmDefaultPos: posição padrão p/ ADICIONAR charm numa arma
// que não tem um na demo, colhida de exemplos reais por defindex
// (scan da demo de referência, v0.41.0). Arma fora da tabela não
// tem posição conhecida: o charm só entra se a arma já tiver um
// na demo (troca mantendo a posição dela); senão é pulado com
// aviso no log — nunca inventar posição.
var charmDefaultPos = map[int][3]float64{
	4:  {5.928234, 0.4693784, 2.5481195},   // Glock-18
	7:  {24.765503, 0.22683391, 1.8393131}, // AK-47
	9:  {40.331223, 0.502287, 8.546623},    // AWP
	16: {15.829429, 0.6759739, 14.857732},  // M4A4
	60: {32.501526, 0.68744254, 4.3132124}, // M4A1-S
	61: {19.213531, 0.757686, 4.301},       // USP-S
}

// decorSpec monta a spec do sidecar ("113=i75,114=f0,299=i7,..."):
// sticker slot i -> id 113+4i (bits-int) + wear 114+4i (float);
// charm -> 299 (bits-int) + pattern 306 (bits-int) e, quando há
// posição padrão conhecida p/ a arma, 300/301/302 (o sidecar só
// usa a posição ao adicionar; na troca mantém a da demo).
func decorSpec(sl SkinSlot) string {
	var parts []string
	for i, st := range sl.Stickers {
		if i > 4 || st.ID <= 0 {
			continue
		}
		parts = append(parts,
			fmt.Sprintf("%d=i%d", 113+4*i, st.ID),
			fmt.Sprintf("%d=f%s", 114+4*i, strconv.FormatFloat(st.Wear, 'f', -1, 64)))
	}
	if sl.Charm.ID > 0 {
		parts = append(parts,
			fmt.Sprintf("299=i%d", sl.Charm.ID),
			fmt.Sprintf("306=i%d", sl.Charm.Pattern))
		if pos, ok := charmDefaultPos[sl.DefIndex]; ok {
			for j, v := range pos {
				parts = append(parts, fmt.Sprintf("%d=f%s", 300+j,
					strconv.FormatFloat(v, 'f', -1, 64)))
			}
		}
	}
	return strings.Join(parts, ",")
}

// rewriteDemoDecor gera a cópia temporária da demo com os
// stickers/charm do slot aplicados. Devolve (detalhe, aviso, erro):
// aviso = charm pulado por falta de posição conhecida (stickers
// aplicados mesmo assim).
func rewriteDemoDecor(ctx context.Context, demoPath, playerSteamID, outPath string, sl SkinSlot) (string, string, error) {
	account := accountID(playerSteamID)
	if account == "" {
		return "", "", fmt.Errorf("SteamID do jogador inválido para aplicar stickers/charm")
	}
	exe, err := ensureSkinSidecar()
	if err != nil {
		return "", "", err
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return "", "", err
	}
	cmd := exec.CommandContext(ctx, exe, "decorate", demoPath, outPath,
		strconv.Itoa(sl.DefIndex), account, decorSpec(sl))
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", "", fmt.Errorf("sidecar de skins: %v: %s", err, strings.TrimSpace(string(out)))
	}
	if fi, err := os.Stat(outPath); err != nil || fi.Size() == 0 {
		return "", "", fmt.Errorf("sidecar de skins não gerou a cópia da demo")
	}
	detail := strings.TrimSpace(string(out))
	warn := ""
	if sl.Charm.ID > 0 && !strings.Contains(detail, "charm_skipped_updates=0") {
		warn = fmt.Sprintf("charm da %s pulado: a arma não tem charm nesta demo e não há posição padrão conhecida p/ ela (stickers aplicados normalmente)",
			weaponLabel(sl))
	}
	return detail, warn, nil
}

func weaponLabel(sl SkinSlot) string {
	if sl.WeaponName != "" {
		return sl.WeaponName
	}
	return fmt.Sprintf("arma def %d", sl.DefIndex)
}

func decorSummary(sl SkinSlot) string {
	var bits []string
	n := 0
	for _, st := range sl.Stickers {
		if st.ID > 0 {
			n++
		}
	}
	if n > 0 {
		bits = append(bits, fmt.Sprintf("%d sticker(s)", n))
	}
	if sl.Charm.ID > 0 {
		name := sl.Charm.Name
		if name == "" {
			name = fmt.Sprintf("charm %d", sl.Charm.ID)
		}
		bits = append(bits, name)
	}
	return weaponLabel(sl) + ": " + strings.Join(bits, " + ")
}

// rewriteDemoSkin gera a cópia temporária da demo com o finish de
// um slot trocado. Devolve o detalhe do sidecar; o chamador apaga
// a cópia depois.
func rewriteDemoSkin(ctx context.Context, demoPath, playerSteamID, outPath string, sl SkinSlot) (string, error) {
	account := accountID(playerSteamID)
	if account == "" {
		return "", fmt.Errorf("SteamID do jogador inválido para trocar a skin")
	}
	exe, err := ensureSkinSidecar()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return "", err
	}
	var args []string
	if sl.Slot == "faca" {
		// Troca de modelo+finish (v0.8.0): o sidecar identifica as
		// instâncias da faca do jogador e troca def/modelo/subclass.
		args = []string{"rewrite-knife", demoPath, outPath, playerSteamID,
			strconv.Itoa(sl.DefIndex), strconv.Itoa(sl.Paint),
			strconv.Itoa(sl.Seed), strconv.FormatFloat(sl.Wear, 'f', -1, 64)}
	} else {
		args = []string{"rewrite", demoPath, outPath,
			strconv.Itoa(sl.DefIndex), account,
			strconv.Itoa(sl.Paint), strconv.Itoa(sl.Seed),
			strconv.FormatFloat(sl.Wear, 'f', -1, 64)}
	}
	cmd := exec.CommandContext(ctx, exe, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("sidecar de skins: %v: %s", err, strings.TrimSpace(string(out)))
	}
	if fi, err := os.Stat(outPath); err != nil || fi.Size() == 0 {
		return "", fmt.Errorf("sidecar de skins não gerou a cópia da demo")
	}
	return strings.TrimSpace(string(out)), nil
}

func skinSlotSummary(sl SkinSlot) string {
	name := sl.Name
	if name == "" {
		name = fmt.Sprintf("def %d paint %d", sl.DefIndex, sl.Paint)
	}
	return fmt.Sprintf("%s (seed %d, wear %.3f)", name, sl.Seed, sl.Wear)
}
