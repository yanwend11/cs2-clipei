package main

import "testing"

func TestParseBaseWeapons(t *testing.T) {
	b := []byte(`[
		{"name":"AK-47","image":"https://example.invalid/ak.png"},
		{"name":"Glock-18","image":"https://example.invalid/glock.png"},
		{"name":"C4 Explosive","image":"https://example.invalid/c4.png"},
		{"name":"Knife","image":"https://example.invalid/knife.png"},
		{"name":"","image":"https://example.invalid/x.png"},
		{"name":"Sem imagem","image":""}
	]`)
	icons, err := parseBaseWeapons(b)
	if err != nil {
		t.Fatal(err)
	}
	if weaponIconFor(icons, "AK-47") == "" || weaponIconFor(icons, "Glock-18") == "" {
		t.Fatalf("ícones básicos faltando: %v", icons)
	}
	if weaponIconFor(icons, "C4") == "" {
		t.Fatal("alias C4 não resolveu")
	}
	if weaponIconFor(icons, "Butterfly Knife") == "" {
		t.Fatal("faca com modelo deveria cair no ícone genérico")
	}
	if weaponIconFor(icons, "Arma Inexistente") != "" {
		t.Fatal("arma desconhecida deveria ficar sem ícone (fallback texto)")
	}
	if _, err := parseBaseWeapons([]byte("{oops")); err == nil {
		t.Fatal("JSON inválido deveria falhar")
	}
}

// Todos os nomes que o demoinfocs pode devolver em Kill.Weapon
// (eqElementToName do v6) contra os nomes reais do catálogo
// base_weapons: cada arma/utilidade de kill tem ícone; só
// World/equipamento sem killfeed fica no fallback.
func TestWeaponIconsAllDemoNames(t *testing.T) {
	catalog := []string{
		"Desert Eagle", "Dual Berettas", "Five-SeveN", "Glock-18", "AK-47",
		"AUG", "AWP", "FAMAS", "G3SG1", "Galil AR", "M249", "M4A4", "MAC-10",
		"P90", "MP5-SD", "UMP-45", "XM1014", "PP-Bizon", "MAG-7", "Negev",
		"Sawed-Off", "Tec-9", "Zeus x27", "P2000", "MP7", "MP9", "Nova",
		"P250", "SCAR-20", "SG 553", "SSG 08", "Knife", "Flashbang",
		"High Explosive Grenade", "Smoke Grenade", "Molotov", "Decoy Grenade",
		"Incendiary Grenade", "C4 Explosive", "M4A1-S", "USP-S", "CZ75-Auto",
		"R8 Revolver", "Butterfly Knife", "Karambit",
	}
	b := []byte("[")
	for i, n := range catalog {
		if i > 0 {
			b = append(b, ',')
		}
		b = append(b, []byte(`{"name":"`+n+`","image":"https://example.invalid/`+n+`.png"}`)...)
	}
	b = append(b, ']')
	icons, err := parseBaseWeapons(b)
	if err != nil {
		t.Fatal(err)
	}
	demoNames := []string{
		"AK-47", "AUG", "AWP", "PP-Bizon", "C4", "Desert Eagle", "Decoy Grenade",
		"Dual Berettas", "FAMAS", "Five-SeveN", "Flashbang", "G3SG1", "Galil AR",
		"Glock-18", "HE Grenade", "P2000", "Incendiary Grenade", "M249", "M4A4",
		"MAC-10", "MAG-7", "Molotov", "MP7", "MP5-SD", "MP9", "Negev", "Nova",
		"P250", "P90", "Sawed-Off", "SCAR-20", "SG 553", "Smoke Grenade",
		"SSG 08", "Zeus x27", "Tec-9", "UMP-45", "XM1014", "M4A1", "CZ75 Auto",
		"USP-S", "R8 Revolver", "Knife", "Butterfly Knife", "Karambit",
	}
	for _, n := range demoNames {
		if weaponIconFor(icons, n) == "" {
			t.Errorf("sem ícone para %q", n)
		}
	}
	for _, n := range []string{"World", "Kevlar Vest", "Kevlar + Helmet", "Defuse Kit", "UNKNOWN"} {
		if weaponIconFor(icons, n) != "" {
			t.Errorf("%q não devia ter ícone (fallback visual)", n)
		}
	}
}
