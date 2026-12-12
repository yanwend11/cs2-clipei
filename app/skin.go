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

const skinSidecarSHA256 = "02d63e0781e5a75dbe2ec0038bdb6335d5f67dabd14cee73a4b3809f6fadba4c"

const skinCatalogURL = "https://raw.githubusercontent.com/ByMykel/CSGO-API/main/public/api/en/skins.json"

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

// ListSkinCatalog baixa (com cache de 7 dias) o catálogo público de
// skins e devolve só as trocáveis pelo subconjunto suportado.
func (a *App) ListSkinCatalog() ([]SkinOption, error) {
	cache := filepath.Join(dataDir(), "skins-catalog.json")
	if fi, err := os.Stat(cache); err == nil && time.Since(fi.ModTime()) < 7*24*time.Hour {
		if b, err := os.ReadFile(cache); err == nil {
			if out, err := parseSkinCatalog(b); err == nil && len(out) > 0 {
				return out, nil
			}
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, skinCatalogURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("baixar catálogo de skins: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("baixar catálogo de skins: HTTP %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return nil, err
	}
	out, err := parseSkinCatalog(b)
	if err != nil {
		return nil, fmt.Errorf("catálogo de skins inválido: %w", err)
	}
	_ = os.MkdirAll(dataDir(), 0o755)
	_ = os.WriteFile(cache, b, 0o644)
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

// activeSkinSlots devolve os slots preenchidos (paint > 0): todas
// as armas escolhidas (uma por defindex), depois faca e luva.
func activeSkinSlots(s Settings) []SkinSlot {
	seen := map[string]bool{}
	var armas, resto []SkinSlot
	for _, sl := range s.SkinSlots {
		if sl.DefIndex <= 0 || sl.Paint <= 0 || seen[skinSlotKey(sl)] {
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

// rewriteDemoSkins aplica todas as trocas em cadeia sobre cópias
// temporárias (demo-skin-1.dem, demo-skin-2.dem...). Falha numa
// troca não derruba as outras: segue com a última cópia boa e
// registra o aviso. Devolve (caminho final ou "", detalhes, avisos).
func rewriteDemoSkins(ctx context.Context, demoPath, playerSteamID, dir string, slots []SkinSlot) (string, []string, []string) {
	cur := demoPath
	var details, warnings []string
	for i, sl := range slots {
		outPath := filepath.Join(dir, fmt.Sprintf("demo-skin-%d.dem", i+1))
		detail, err := rewriteDemoSkin(ctx, cur, playerSteamID, outPath, sl)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("%s: %v", skinSlotSummary(sl), err))
			continue
		}
		details = append(details, skinSlotSummary(sl)+" ("+detail+")")
		cur = outPath
	}
	if cur == demoPath {
		return "", details, warnings
	}
	return cur, details, warnings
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
