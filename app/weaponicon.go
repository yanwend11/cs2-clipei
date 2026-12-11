package main

// Ícones das armas para a lista de kills da Biblioteca.
//
// Os ícones de killfeed do jogo são .vsvg_c compilados dentro do
// pak01 (extrair exigiria decompilador de SVG do Source 2). Em vez
// disso usamos o catálogo público ByMykel/CSGO-API (MIT, o mesmo
// das skins): base_weapons.json traz a imagem da arma base, baixada
// em runtime com cache local — nenhum asset da Valve no app/repo.
// Sem rede/cache, a UI cai para o nome da arma em texto.

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const baseWeaponsURL = "https://raw.githubusercontent.com/ByMykel/CSGO-API/main/public/api/en/base_weapons.json"

type baseWeaponEntry struct {
	Name  string `json:"name"`
	Image string `json:"image"`
}

// weaponIconAliases traduz o nome que o demoinfocs devolve em
// Kill.Weapon para o nome no catálogo, quando diferem.
var weaponIconAliases = map[string]string{
	"USP-S":              "USP-S",
	"P2000":              "P2000",
	"CZ75-Auto":          "CZ75-Auto",
	"R8 Revolver":        "R8 Revolver",
	"Desert Eagle":       "Desert Eagle",
	"Dual Berettas":      "Dual Berettas",
	"Five-SeveN":         "Five-SeveN",
	"Glock-18":           "Glock-18",
	"AK-47":              "AK-47",
	"M4A4":               "M4A4",
	"M4A1-S":             "M4A1-S",
	"SSG 08":             "SSG 08",
	"SG 553":             "SG 553",
	"SCAR-20":            "SCAR-20",
	"G3SG1":              "G3SG1",
	"Galil AR":           "Galil AR",
	"MP5-SD":             "MP5-SD",
	"UMP-45":             "UMP-45",
	"PP-Bizon":           "PP-Bizon",
	"MAG-7":              "MAG-7",
	"XM1014":             "XM1014",
	"HE Grenade":         "HE Grenade",
	"Flashbang":          "Flashbang",
	"Smoke Grenade":      "Smoke Grenade",
	"Molotov":            "Molotov",
	"Incendiary Grenade": "Incendiary Grenade",
	"Decoy Grenade":      "Decoy Grenade",
	"Knife":              "Knife",
	"Zeus x27":           "Zeus x27",
	"C4":                 "C4 Explosive",
}

func parseBaseWeapons(b []byte) (map[string]string, error) {
	var entries []baseWeaponEntry
	if err := json.Unmarshal(b, &entries); err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, e := range entries {
		if e.Name != "" && e.Image != "" {
			out[e.Name] = e.Image
		}
	}
	// Aliases do nome da demo para o nome do catálogo.
	for demo, catalog := range weaponIconAliases {
		if img, ok := out[catalog]; ok {
			out[demo] = img
		}
	}
	// Facas com modelo no nome da demo (ex.: "Butterfly Knife")
	// caem no ícone genérico de faca se o modelo não estiver no
	// catálogo de armas base.
	if img, ok := out["Knife"]; ok {
		out["__knife__"] = img
	}
	return out, nil
}

// ListWeaponIcons devolve nome-da-arma -> URL da imagem (catálogo
// público, cache de 7 dias). Erro = UI mostra só texto.
func (a *App) ListWeaponIcons() (map[string]string, error) {
	cache := filepath.Join(dataDir(), "base-weapons.json")
	if fi, err := os.Stat(cache); err == nil && time.Since(fi.ModTime()) < 7*24*time.Hour {
		if b, err := os.ReadFile(cache); err == nil {
			if out, err := parseBaseWeapons(b); err == nil && len(out) > 0 {
				return out, nil
			}
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseWeaponsURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		// Sem rede: usa cache vencido se existir.
		if b, rerr := os.ReadFile(cache); rerr == nil {
			if out, perr := parseBaseWeapons(b); perr == nil && len(out) > 0 {
				return out, nil
			}
		}
		return nil, fmt.Errorf("baixar ícones de armas: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("baixar ícones de armas: HTTP %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	out, err := parseBaseWeapons(b)
	if err != nil {
		return nil, fmt.Errorf("catálogo de armas inválido: %w", err)
	}
	_ = os.MkdirAll(dataDir(), 0o755)
	_ = os.WriteFile(cache, b, 0o644)
	return out, nil
}

// weaponIconFor resolve o ícone de um nome de arma da demo
// (usado em teste; a UI faz o mesmo com o mapa devolvido).
func weaponIconFor(icons map[string]string, weapon string) string {
	if img, ok := icons[weapon]; ok {
		return img
	}
	if strings.Contains(strings.ToLower(weapon), "knife") ||
		strings.Contains(strings.ToLower(weapon), "bayonet") ||
		strings.Contains(strings.ToLower(weapon), "karambit") ||
		strings.Contains(strings.ToLower(weapon), "daggers") {
		return icons["__knife__"]
	}
	return ""
}
