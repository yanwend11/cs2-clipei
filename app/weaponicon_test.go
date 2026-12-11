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
