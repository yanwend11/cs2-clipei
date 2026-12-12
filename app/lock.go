package main

// Senha de abertura (v0.36.0), a pedido do Yan: uma tela simples
// ao abrir o programa, com senha fixa definida por ele para
// passar aos amigos que vão testar o beta.
//
// A senha em si NÃO está no código nem no repo — só o hash
// PBKDF2-HMAC-SHA256 com salt abaixo, comparado em tempo
// constante. Trocar a senha = gerar outro hash e lançar versão
// nova. É uma trava LOCAL de acesso casual: quem tem o executável
// consegue contornar (e o hash pode ser atacado offline), então
// não é segurança forte e a UI/README dizem isso com todas as
// letras. Sem dica da senha na tela.

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"strings"
)

// LockStatus é o que a tela inicial precisa saber.
type LockStatus struct {
	HasPassword bool `json:"hasPassword"`
	Unlocked    bool `json:"unlocked"`
}

const lockIterations = 210_000

// Hash da senha de abertura definida pelo Yan (salt + PBKDF2).
// Nunca escrever a senha aqui, no CHANGELOG ou no README.
const (
	lockSaltB64 = "E2T2TulEweF05+aEmgAQtw=="
	lockHashB64 = "8mO5XzDunLOfzSsZdWpQoWFp7xP/iW7GInA8CBxSqQg="
)

func lockMatches(password string) bool {
	salt, err1 := base64.StdEncoding.DecodeString(lockSaltB64)
	want, err2 := base64.StdEncoding.DecodeString(lockHashB64)
	if err1 != nil || err2 != nil || len(want) == 0 {
		return false
	}
	got := pbkdf2SHA256([]byte(password), salt, lockIterations, len(want))
	return subtle.ConstantTimeCompare(got, want) == 1
}

// pbkdf2SHA256 é PBKDF2 (RFC 8018) com HMAC-SHA256, só com a
// stdlib — sem dependência nova para uma trava simples.
func pbkdf2SHA256(password, salt []byte, iter, keyLen int) []byte {
	hLen := sha256.Size
	numBlocks := (keyLen + hLen - 1) / hLen
	var dk []byte
	for block := 1; block <= numBlocks; block++ {
		mac := hmac.New(sha256.New, password)
		mac.Write(salt)
		var buf [4]byte
		binary.BigEndian.PutUint32(buf[:], uint32(block))
		mac.Write(buf[:])
		u := mac.Sum(nil)
		t := make([]byte, len(u))
		copy(t, u)
		for i := 1; i < iter; i++ {
			mac = hmac.New(sha256.New, password)
			mac.Write(u)
			u = mac.Sum(nil)
			for j := range t {
				t[j] ^= u[j]
			}
		}
		dk = append(dk, t...)
	}
	return dk[:keyLen]
}

// --- Métodos expostos ao frontend (Wails) ---

// LockStatus diz à tela inicial se já desbloqueou nesta sessão.
func (a *App) LockStatus() LockStatus {
	a.lockMu.Lock()
	defer a.lockMu.Unlock()
	return LockStatus{HasPassword: true, Unlocked: a.unlocked}
}

// isUnlocked protege o GetState: com a trava fechada, biblioteca
// e settings não vão para a tela.
func (a *App) isUnlocked() bool {
	a.lockMu.Lock()
	defer a.lockMu.Unlock()
	return a.unlocked
}

// UnlockApp confere a senha e abre o programa.
func (a *App) UnlockApp(password string) (LockStatus, error) {
	a.lockMu.Lock()
	defer a.lockMu.Unlock()
	if !lockMatches(strings.TrimSpace(password)) {
		return LockStatus{HasPassword: true}, fmt.Errorf("senha incorreta")
	}
	a.unlocked = true
	return LockStatus{HasPassword: true, Unlocked: true}, nil
}

// LockAppNow volta para a tela de senha sem fechar o programa.
func (a *App) LockAppNow() LockStatus {
	a.lockMu.Lock()
	defer a.lockMu.Unlock()
	a.unlocked = false
	return LockStatus{HasPassword: true}
}
