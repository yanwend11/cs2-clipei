package main

import (
	"encoding/base64"
	"encoding/hex"
	"testing"
)

// PBKDF2-HMAC-SHA256 contra vetor conhecido (RFC 7914):
// P="password", S="salt", c=1, dkLen=32.
func TestPBKDF2Vector(t *testing.T) {
	got := hex.EncodeToString(pbkdf2SHA256([]byte("password"), []byte("salt"), 1, 32))
	want := "120fb6cffcf8b32c43e7225256c4f837a86548c92ccc35480805987cb70be17b"
	if got != want {
		t.Fatalf("pbkdf2 = %s, esperado %s", got, want)
	}
}

// O hash embutido tem salt e chave nos tamanhos esperados (a
// senha em si nunca aparece no repo, nem neste teste).
func TestEmbeddedLockHashShape(t *testing.T) {
	salt, err := base64.StdEncoding.DecodeString(lockSaltB64)
	if err != nil || len(salt) != 16 {
		t.Fatalf("salt: %d bytes, err=%v", len(salt), err)
	}
	hash, err := base64.StdEncoding.DecodeString(lockHashB64)
	if err != nil || len(hash) != 32 {
		t.Fatalf("hash: %d bytes, err=%v", len(hash), err)
	}
	if lockIterations < 100_000 {
		t.Fatalf("iterações baixas demais: %d", lockIterations)
	}
}

func TestLockStartsLockedAndRejectsWrongPassword(t *testing.T) {
	a := &App{store: &store{dir: t.TempDir(), settings: defaultSettings()}}
	a.store.library = []LibraryEntry{{ID: "demo-1"}}

	if st := a.LockStatus(); !st.HasPassword || st.Unlocked {
		t.Fatalf("estado inicial = %+v", st)
	}
	if a.isUnlocked() {
		t.Fatal("deveria começar bloqueado")
	}
	// GetState não vaza biblioteca/settings com a trava fechada.
	if s := a.GetState(); len(s.Library) != 0 || s.Settings.OutputDir != "" {
		t.Fatalf("GetState vazou com trava fechada: %+v", s)
	}
	for _, wrong := range []string{"", "senha-errada", "123456"} {
		if _, err := a.UnlockApp(wrong); err == nil {
			t.Fatalf("senha %q deveria falhar", wrong)
		}
		if a.isUnlocked() {
			t.Fatal("senha errada não pode desbloquear")
		}
	}
	// Bloquear de novo mantém fechado.
	if st := a.LockAppNow(); st.Unlocked {
		t.Fatal("LockAppNow deveria manter fechado")
	}
}
