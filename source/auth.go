package main

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
)

const pbkdf2Iterations = 120000

func pbkdf2SHA256(password string, salt []byte, iter, keyLen int) []byte {
	hLen := 32
	blocks := (keyLen + hLen - 1) / hLen
	out := make([]byte, 0, blocks*hLen)
	for i := 1; i <= blocks; i++ {
		buf := make([]byte, len(salt)+4)
		copy(buf, salt)
		buf[len(salt)] = byte(i >> 24)
		buf[len(salt)+1] = byte(i >> 16)
		buf[len(salt)+2] = byte(i >> 8)
		buf[len(salt)+3] = byte(i)
		m := hmac.New(sha256.New, []byte(password))
		_, _ = m.Write(buf)
		u := m.Sum(nil)
		t := append([]byte(nil), u...)
		for j := 1; j < iter; j++ {
			m = hmac.New(sha256.New, []byte(password))
			_, _ = m.Write(u)
			u = m.Sum(nil)
			for k := range t {
				t[k] ^= u[k]
			}
		}
		out = append(out, t...)
	}
	return out[:keyLen]
}

func hashPasswordV4(password string) (string, string) {
	salt := make([]byte, 16)
	_, _ = rand.Read(salt)
	dk := pbkdf2SHA256(password, salt, pbkdf2Iterations, 32)
	return fmt.Sprintf("pbkdf2$%d$%s$%s", pbkdf2Iterations, base64.RawURLEncoding.EncodeToString(salt), base64.RawURLEncoding.EncodeToString(dk)), base64.RawURLEncoding.EncodeToString(salt)
}

func verifyPasswordV4(password, encoded string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 4 || parts[0] != "pbkdf2" {
		return false
	}
	iter, err := strconv.Atoi(parts[1])
	if err != nil || iter < 1000 {
		return false
	}
	salt, err1 := base64.RawURLEncoding.DecodeString(parts[2])
	expected, err2 := base64.RawURLEncoding.DecodeString(parts[3])
	if err1 != nil || err2 != nil {
		return false
	}
	actual := pbkdf2SHA256(password, salt, iter, len(expected))
	return subtle.ConstantTimeCompare(actual, expected) == 1
}

func salsa20Core8(b []uint32) {
	x := make([]uint32, 16)
	copy(x, b)
	rot := func(v uint32, n uint) uint32 { return v<<n | v>>(32-n) }
	for i := 0; i < 8; i += 2 {
		x[4] ^= rot(x[0]+x[12], 7)
		x[8] ^= rot(x[4]+x[0], 9)
		x[12] ^= rot(x[8]+x[4], 13)
		x[0] ^= rot(x[12]+x[8], 18)
		x[9] ^= rot(x[5]+x[1], 7)
		x[13] ^= rot(x[9]+x[5], 9)
		x[1] ^= rot(x[13]+x[9], 13)
		x[5] ^= rot(x[1]+x[13], 18)
		x[14] ^= rot(x[10]+x[6], 7)
		x[2] ^= rot(x[14]+x[10], 9)
		x[6] ^= rot(x[2]+x[14], 13)
		x[10] ^= rot(x[6]+x[2], 18)
		x[3] ^= rot(x[15]+x[11], 7)
		x[7] ^= rot(x[3]+x[15], 9)
		x[11] ^= rot(x[7]+x[3], 13)
		x[15] ^= rot(x[11]+x[7], 18)
		x[1] ^= rot(x[0]+x[3], 7)
		x[2] ^= rot(x[1]+x[0], 9)
		x[3] ^= rot(x[2]+x[1], 13)
		x[0] ^= rot(x[3]+x[2], 18)
		x[6] ^= rot(x[5]+x[4], 7)
		x[7] ^= rot(x[6]+x[5], 9)
		x[4] ^= rot(x[7]+x[6], 13)
		x[5] ^= rot(x[4]+x[7], 18)
		x[11] ^= rot(x[10]+x[9], 7)
		x[8] ^= rot(x[11]+x[10], 9)
		x[9] ^= rot(x[8]+x[11], 13)
		x[10] ^= rot(x[9]+x[8], 18)
		x[12] ^= rot(x[15]+x[14], 7)
		x[13] ^= rot(x[12]+x[15], 9)
		x[14] ^= rot(x[13]+x[12], 13)
		x[15] ^= rot(x[14]+x[13], 18)
	}
	for i := 0; i < 16; i++ {
		b[i] += x[i]
	}
}
func blockMixSalsa8(b, y []uint32, r int) {
	x := make([]uint32, 16)
	copy(x, b[(2*r-1)*16:2*r*16])
	for i := 0; i < 2*r; i++ {
		for j := 0; j < 16; j++ {
			x[j] ^= b[i*16+j]
		}
		salsa20Core8(x)
		copy(y[i*16:(i+1)*16], x)
	}
	for i := 0; i < r; i++ {
		copy(b[i*16:(i+1)*16], y[(2*i)*16:(2*i+1)*16])
	}
	for i := 0; i < r; i++ {
		copy(b[(i+r)*16:(i+r+1)*16], y[(2*i+1)*16:(2*i+2)*16])
	}
}
func smixScrypt(b []byte, r, n int) {
	bw := 32 * r
	x := make([]uint32, bw)
	y := make([]uint32, bw)
	v := make([]uint32, n*bw)
	for i := 0; i < bw; i++ {
		j := i * 4
		x[i] = uint32(b[j]) | uint32(b[j+1])<<8 | uint32(b[j+2])<<16 | uint32(b[j+3])<<24
	}
	for i := 0; i < n; i++ {
		copy(v[i*bw:(i+1)*bw], x)
		blockMixSalsa8(x, y, r)
	}
	for i := 0; i < n; i++ {
		k := (2*r - 1) * 16
		j := int((uint64(x[k]) | uint64(x[k+1])<<32) & uint64(n-1))
		base := j * bw
		for q := 0; q < bw; q++ {
			x[q] ^= v[base+q]
		}
		blockMixSalsa8(x, y, r)
	}
	for i := 0; i < bw; i++ {
		j := i * 4
		b[j] = byte(x[i])
		b[j+1] = byte(x[i] >> 8)
		b[j+2] = byte(x[i] >> 16)
		b[j+3] = byte(x[i] >> 24)
	}
}
func scryptKeyCompat(password, salt []byte, n, r, p, keyLen int) []byte {
	b := pbkdf2SHA256(string(password), salt, 1, p*128*r)
	for i := 0; i < p; i++ {
		smixScrypt(b[i*128*r:(i+1)*128*r], r, n)
	}
	return pbkdf2SHA256(string(password), b, 1, keyLen)
}
func decodeURLBase64Compat(s string) ([]byte, error) {
	if b, err := base64.URLEncoding.DecodeString(s); err == nil {
		return b, nil
	}
	return base64.RawURLEncoding.DecodeString(strings.TrimRight(s, "="))
}
func verifyPasswordScryptV1(password, encoded string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 3 || parts[0] != "scrypt" {
		return false
	}
	salt, e1 := decodeURLBase64Compat(parts[1])
	expected, e2 := decodeURLBase64Compat(parts[2])
	if e1 != nil || e2 != nil || len(salt) == 0 || len(expected) == 0 {
		return false
	}
	actual := scryptKeyCompat([]byte(password), salt, 1<<14, 8, 1, len(expected))
	return subtle.ConstantTimeCompare(actual, expected) == 1
}

func legacyCandidates(password, salt string) [][]byte {
	var out [][]byte
	add := func(b []byte) { c := make([]byte, len(b)); copy(c, b); out = append(out, c) }
	h := sha256.Sum256([]byte(password))
	add(h[:])
	for _, s := range []string{salt + password, password + salt, salt + ":" + password, password + ":" + salt, salt + "$" + password, password + "$" + salt} {
		h := sha256.Sum256([]byte(s))
		add(h[:])
	}
	m := hmac.New(sha256.New, []byte(salt))
	_, _ = m.Write([]byte(password))
	add(m.Sum(nil))
	m = hmac.New(sha256.New, []byte(password))
	_, _ = m.Write([]byte(salt))
	add(m.Sum(nil))
	return out
}

func decodeMaybeHash(s string) []byte {
	s = strings.TrimSpace(s)
	if b, err := hex.DecodeString(s); err == nil && len(b) > 0 {
		return b
	}
	if b, err := base64.StdEncoding.DecodeString(s); err == nil && len(b) > 0 {
		return b
	}
	if b, err := base64.RawURLEncoding.DecodeString(s); err == nil && len(b) > 0 {
		return b
	}
	if b, err := base64.URLEncoding.DecodeString(s); err == nil && len(b) > 0 {
		return b
	}
	return []byte(s)
}

func verifyLegacyPassword(password string, u *User) bool {
	if u == nil || u.PasswordHash == "" {
		return false
	}
	expected := decodeMaybeHash(u.PasswordHash)
	for _, c := range legacyCandidates(password, u.Salt) {
		if len(expected) == len(c) && subtle.ConstantTimeCompare(expected, c) == 1 {
			return true
		}
	}
	return false
}

func (s *Store) createSessionLocked(userID int) string {
	t := randomToken(32)
	s.state.Sessions = append(s.state.Sessions, Session{Token: t, UserID: userID, FirstSwaggerEventID: max(1, s.state.NextID), CreatedAt: nowISO(), ExpiresAt: "", LastActivityAt: nowISO(), WorkspaceMode: "personal"})
	return t
}

func (s *Store) authenticateToken(token string) (*User, bool) {
	return s.authenticateWorkspaceToken(token, false)
}

func bearerToken(r *http.Request) string {
	a := strings.TrimSpace(r.Header.Get("Authorization"))
	if len(a) > 7 && strings.EqualFold(a[:7], "Bearer ") {
		return strings.TrimSpace(a[7:])
	}
	return ""
}

func loopbackRequest(r *http.Request) bool {
	h, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		h = r.RemoteAddr
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

func (a *App) requireUser(w http.ResponseWriter, r *http.Request) (*User, bool) {
	t := bearerToken(r)
	if t == "" {
		jsonError(w, 401, "نشست معتبر نیست")
		return nil, false
	}
	u, ok := a.store.authenticateWorkspaceToken(t, r.Header.Get("X-PAA-Interactive") == "1")
	if !ok {
		jsonError(w, 401, "نشست منقضی شده است")
		return nil, false
	}
	if !a.enforceWorkspaceRequest(w, r, u) {
		return nil, false
	}
	return u, true
}
