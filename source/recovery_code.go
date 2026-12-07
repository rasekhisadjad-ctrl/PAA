package main

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"net/http"
	"strings"
)

func makeRecoveryCode() (string, string, error) {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", "", err
	}
	code := hex.EncodeToString(raw[:])
	return code, recoveryCodeDigest(code), nil
}

func recoveryCodeDigest(code string) string {
	digest := sha256.Sum256([]byte("paa-offline-recovery:" + code))
	return hex.EncodeToString(digest[:])
}

func disabledEmailRecovery(w http.ResponseWriter, _ *http.Request) {
	jsonError(w, http.StatusGone, "بازیابی با کد آفلاین از صفحهٔ ورود در دسترس است")
}

func (a *App) handleOfflineRecovery(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	var in struct {
		Email       string `json:"email"`
		Code        string `json:"code"`
		NewPassword string `json:"new_password"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	if decodeJSON(r, &in) != nil || len(in.NewPassword) < 8 || len(in.NewPassword) > 256 {
		jsonError(w, 400, "رمز جدید باید بین ۸ و ۲۵۶ کاراکتر باشد")
		return
	}
	code := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(in.Code), "-", ""))
	digest := recoveryCodeDigest(code)
	email := strings.ToLower(strings.TrimSpace(in.Email))
	a.store.mu.RLock()
	u := a.store.userByEmailLocked(email)
	valid := recoveryCodeMatches(u, digest)
	a.store.mu.RUnlock()
	if !valid {
		jsonError(w, 401, "ایمیل یا کد بازیابی معتبر نیست")
		return
	}
	hash, salt := hashPasswordV4(in.NewPassword)
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	u = a.store.userByEmailLocked(email)
	if !recoveryCodeMatches(u, digest) {
		jsonError(w, 401, "ایمیل یا کد بازیابی معتبر نیست")
		return
	}
	previous := *u
	sessions := a.store.state.Sessions
	kept := make([]Session, 0, len(sessions))
	for _, session := range sessions {
		if session.UserID != u.ID {
			kept = append(kept, session)
		}
	}
	u.PasswordHash, u.Salt, u.PasswordScheme = hash, salt, "PBKDF2"
	u.NeedsPasswordReset, u.RecoveryCodeDigest = false, ""
	a.store.state.Sessions = kept
	if err := a.store.saveLocked(); err != nil {
		*u = previous
		a.store.state.Sessions = sessions
		jsonError(w, 500, "رمز جدید ذخیره نشد")
		return
	}
	jsonWrite(w, 200, map[string]bool{"ok": true})
}

func recoveryCodeMatches(u *User, digest string) bool {
	stored := strings.Repeat("0", 64)
	if u != nil && u.Active && len(u.RecoveryCodeDigest) == 64 {
		stored = u.RecoveryCodeDigest
	}
	return subtle.ConstantTimeCompare([]byte(stored), []byte(digest)) == 1 && u != nil && u.Active
}
