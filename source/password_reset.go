package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"mime"
	"net"
	"net/http"
	"net/mail"
	"net/smtp"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type mailSettings struct {
	Provider          string `json:"-"`
	Host              string `json:"host"`
	Port              int    `json:"port"`
	Mode              string `json:"mode"`
	From              string `json:"from"`
	Username          string `json:"username"`
	EncryptedPassword string `json:"encryptedPassword,omitempty"`
	Password          string `json:"-"`
}
type passwordResetCode struct {
	Email, Hash string
	Expires     time.Time
	Attempts    int
	Ready, Used bool
}
type passwordResetLimit struct {
	Started, Last time.Time
	Count         int
}

func (a *App) mailSettings() (mailSettings, error) {
	if c, selected, err := managedPasswordMailSettings(); selected {
		return c, err
	}
	var c mailSettings
	raw, e := os.ReadFile(filepath.Join(a.store.DataDir(), "mail-settings.json"))
	if e == nil {
		e = json.Unmarshal(raw, &c)
	} else if os.IsNotExist(e) {
		c = mailSettings{Host: os.Getenv("PAA_SMTP_HOST"), Username: os.Getenv("PAA_SMTP_USERNAME"), Password: os.Getenv("PAA_SMTP_PASSWORD"), From: os.Getenv("PAA_SMTP_FROM"), Mode: os.Getenv("PAA_SMTP_MODE")}
		c.Port, _ = strconv.Atoi(os.Getenv("PAA_SMTP_PORT"))
		if c.Port == 0 {
			c.Port = 587
		}
		if c.Mode == "" {
			c.Mode = "starttls"
		}
		e = nil
	}
	if e != nil {
		return c, e
	}
	if c.Host == "" || c.From == "" {
		return c, errors.New("ارسال ایمیل هنوز پیکربندی نشده است؛ مدیر سامانه باید سرویس ایمیل را تنظیم کند")
	}
	if c.EncryptedPassword != "" {
		c.Password, e = a.decryptSecret(c.EncryptedPassword)
	}
	return c, e
}
func validateMailSettings(c mailSettings) error {
	if c.Host == "" || strings.ContainsAny(c.Host, "/\\\r\n@ ") || c.Port < 1 || c.Port > 65535 {
		return errors.New("نشانی و پورت سرویس ایمیل معتبر نیست")
	}
	addr, e := mail.ParseAddress(c.From)
	if e != nil || addr.Address != c.From {
		return errors.New("ایمیل فرستنده معتبر نیست")
	}
	if c.Mode != "starttls" && c.Mode != "tls" && c.Mode != "local" {
		return errors.New("روش ارتباط باید STARTTLS یا TLS باشد")
	}
	if c.Mode == "local" {
		ip := net.ParseIP(c.Host)
		if c.Host != "localhost" && (ip == nil || !ip.IsLoopback()) {
			return errors.New("ارتباط بدون TLS فقط برای رلهٔ روی همین سیستم مجاز است")
		}
	}
	if c.Mode == "local" && c.Username != "" {
		return errors.New("رمز سرویس روی ارتباط بدون TLS ارسال نمی‌شود")
	}
	return nil
}
func (a *App) saveMailSettings(c mailSettings) error {
	if e := validateMailSettings(c); e != nil {
		return e
	}
	a.assistantApplyMu.Lock()
	defer a.assistantApplyMu.Unlock()
	if c.Password != "" {
		var e error
		c.EncryptedPassword, e = a.encryptSecret(c.Password)
		if e != nil {
			return e
		}
	}
	c.Password = ""
	raw, e := json.MarshalIndent(c, "", "  ")
	if e != nil {
		return e
	}
	return studioWriteAtomic(filepath.Join(a.store.DataDir(), "mail-settings.json"), raw)
}
func (a *App) handleMailSettings(w http.ResponseWriter, r *http.Request, u *User) {
	if u.Role != "ADMIN" {
		jsonError(w, 403, "این تنظیمات فقط در دسترس مدیر سامانه است")
		return
	}
	if c, managed, e := managedPasswordMailSettings(); managed {
		if r.Method != http.MethodGet {
			jsonError(w, http.StatusConflict, "این سرویس ارسال ایمیل از تنظیمات استقرار سامانه مدیریت می‌شود")
			return
		}
		jsonWrite(w, http.StatusOK, map[string]any{"provider": c.Provider, "configured": e == nil, "from": c.From})
		return
	}
	if r.Method == "GET" {
		c, e := a.mailSettings()
		configured := e == nil
		jsonWrite(w, 200, map[string]any{"provider": "smtp", "host": c.Host, "port": c.Port, "mode": c.Mode, "from": c.From, "username": c.Username, "hasPassword": c.Password != "" || c.EncryptedPassword != "", "configured": configured})
		return
	}
	var in struct {
		mailSettings
		PasswordInput string `json:"password"`
		ClearPassword bool   `json:"clearPassword"`
	}
	if decodeJSON(r, &in) != nil {
		jsonError(w, 400, "تنظیمات ایمیل معتبر نیست")
		return
	}
	c := in.mailSettings
	c.EncryptedPassword = ""
	c.Password = in.PasswordInput
	if c.Password == "" && !in.ClearPassword {
		old, _ := a.mailSettings()
		if (old.EncryptedPassword != "" || old.Password != "") && (!strings.EqualFold(old.Host, c.Host) || old.Username != c.Username) {
			jsonError(w, 400, "برای تغییر سرور یا نام کاربری، رمز سرویس را دوباره وارد کنید")
			return
		}
		c.EncryptedPassword = old.EncryptedPassword
		if c.EncryptedPassword == "" {
			c.Password = old.Password
		}
	}
	if e := a.saveMailSettings(c); e != nil {
		jsonError(w, 400, e.Error())
		return
	}
	jsonWrite(w, 200, map[string]any{"saved": true})
}
func sendPasswordMail(ctx context.Context, c mailSettings, to, body string) error {
	if c.Provider == "resend" {
		return sendManagedPasswordMail(ctx, managedPasswordMailClient, c, to, body)
	}
	if e := validateMailSettings(c); e != nil {
		return e
	}
	address := net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
	dialer := net.Dialer{Timeout: 10 * time.Second}
	connection, e := dialer.DialContext(ctx, "tcp", address)
	if e != nil {
		return e
	}
	defer connection.Close()
	_ = connection.SetDeadline(time.Now().Add(15 * time.Second))
	tlsConfig := &tls.Config{ServerName: c.Host, MinVersion: tls.VersionTLS12}
	if c.Mode == "tls" {
		secure := tls.Client(connection, tlsConfig)
		if e = secure.HandshakeContext(ctx); e != nil {
			return e
		}
		connection = secure
	}
	client, e := smtp.NewClient(connection, c.Host)
	if e != nil {
		return e
	}
	defer client.Close()
	if c.Mode == "starttls" {
		if ok, _ := client.Extension("STARTTLS"); !ok {
			return errors.New("SMTP server does not support required TLS")
		}
		if e = client.StartTLS(tlsConfig); e != nil {
			return e
		}
	}
	if c.Username != "" {
		if e = client.Auth(smtp.PlainAuth("", c.Username, c.Password, c.Host)); e != nil {
			return e
		}
	}
	if e = client.Mail(c.From); e != nil {
		return e
	}
	if e = client.Rcpt(to); e != nil {
		return e
	}
	writer, e := client.Data()
	if e != nil {
		return e
	}
	message := "From: " + c.From + "\r\nTo: " + to + "\r\nSubject: " + mime.QEncoding.Encode("UTF-8", "کد بازیابی رمز عبور") + "\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\nContent-Transfer-Encoding: 8bit\r\n\r\n" + strings.ReplaceAll(body, "\n", "\r\n")
	if _, e = writer.Write([]byte(message)); e != nil {
		return e
	}
	if e = writer.Close(); e != nil {
		return e
	}
	return client.Quit()
}
func resetDigest(id, email, code string) string {
	sum := sha256.Sum256([]byte(id + "\x00" + email + "\x00" + code))
	return hex.EncodeToString(sum[:])
}
func (a *App) handlePasswordResetRequest(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email string `json:"email"`
	}
	if decodeJSON(r, &in) != nil {
		jsonError(w, 400, "ایمیل معتبر وارد کنید")
		return
	}
	email := strings.ToLower(strings.TrimSpace(in.Email))
	address, e := mail.ParseAddress(email)
	if e != nil || address.Address != email || len(email) > 254 {
		jsonError(w, 400, "ایمیل معتبر وارد کنید")
		return
	}
	cfg, e := a.mailSettings()
	if e != nil {
		jsonError(w, 503, "ارسال ایمیل در دسترس نیست؛ تنظیمات سرویس ایمیل را از مدیر سامانه پیگیری کنید")
		return
	}
	now := time.Now()
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	if host == "" {
		host = r.RemoteAddr
	}
	a.resetMu.Lock()
	if a.resetCodes == nil {
		a.resetCodes = map[string]passwordResetCode{}
	}
	if a.resetLimits == nil {
		a.resetLimits = map[string]passwordResetLimit{}
	}
	for id, v := range a.resetCodes {
		if now.After(v.Expires) {
			delete(a.resetCodes, id)
		}
	}
	for key, v := range a.resetLimits {
		if now.Sub(v.Started) > time.Hour {
			delete(a.resetLimits, key)
		}
	}
	emailKey := "email:" + email
	ipKey := "ip:" + host
	el := a.resetLimits[emailKey]
	ip := a.resetLimits[ipKey]
	if now.Sub(ip.Started) > 15*time.Minute {
		ip = passwordResetLimit{Started: now}
	}
	if (!el.Last.IsZero() && now.Sub(el.Last) < 60*time.Second) || ip.Count >= 20 || len(a.resetCodes) >= 1000 || len(a.resetLimits) >= 3000 {
		a.resetMu.Unlock()
		w.Header().Set("Retry-After", "60")
		jsonError(w, 429, "برای ارسال دوبارهٔ کد کمی صبر کنید")
		return
	}
	a.resetLimits[emailKey] = passwordResetLimit{Started: now, Last: now, Count: el.Count + 1}
	ip.Count++
	a.resetLimits[ipKey] = ip
	for id, v := range a.resetCodes {
		if v.Email == email {
			delete(a.resetCodes, id)
		}
	}
	number, e := rand.Int(rand.Reader, big.NewInt(1000000))
	if e != nil {
		a.resetMu.Unlock()
		jsonError(w, 500, "ساخت کد انجام نشد")
		return
	}
	code := fmt.Sprintf("%06d", number.Int64())
	id := assistantID()
	a.resetCodes[id] = passwordResetCode{Email: email, Hash: resetDigest(id, email, code), Expires: now.Add(10 * time.Minute)}
	a.resetMu.Unlock()
	a.store.mu.RLock()
	u := a.store.userByEmailLocked(email)
	exists := u != nil && u.Active
	a.store.mu.RUnlock()
	if exists {
		sender := a.resetMailSend
		if sender == nil {
			sender = sendPasswordMail
		}
		body := "کد بازیابی رمز عبور شما: " + code + "\nاین کد تا ۱۰ دقیقه معتبر است. اگر درخواست بازیابی نداده‌اید، این پیام را نادیده بگیرید."
		if e = sender(r.Context(), cfg, email, body); e != nil {
			a.resetMu.Lock()
			delete(a.resetCodes, id)
			delete(a.resetLimits, emailKey)
			a.resetMu.Unlock()
			jsonError(w, 503, "ارسال کد انجام نشد؛ سرویس ایمیل را بررسی و دوباره تلاش کنید")
			return
		}
	}
	a.resetMu.Lock()
	rec, ok := a.resetCodes[id]
	if ok {
		rec.Ready = exists
		a.resetCodes[id] = rec
	}
	a.resetMu.Unlock()
	jsonWrite(w, 200, map[string]any{"challengeId": id, "expiresIn": 600, "retryAfter": 60, "detail": "اگر حساب فعالی با این ایمیل ثبت شده باشد، کد بازیابی ارسال می‌شود"})
}
func (a *App) handlePasswordResetConfirm(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email    string `json:"email"`
		ID       string `json:"challengeId"`
		Code     string `json:"code"`
		Password string `json:"new_password"`
	}
	if decodeJSON(r, &in) != nil || len(in.Password) < 8 || len(in.Password) > 512 || len(in.Code) != 6 {
		jsonError(w, 400, "کد شش‌رقمی و رمز جدید حداقل ۸ کاراکتری لازم است")
		return
	}
	email := strings.ToLower(strings.TrimSpace(in.Email))
	a.resetMu.Lock()
	rec, ok := a.resetCodes[in.ID]
	valid := ok && rec.Email == email && rec.Ready && !rec.Used && time.Now().Before(rec.Expires) && rec.Attempts < 5
	if !valid {
		a.resetMu.Unlock()
		jsonError(w, 400, "کد نامعتبر یا منقضی شده است؛ کد تازه درخواست کنید")
		return
	}
	rec.Attempts++
	hash := resetDigest(in.ID, email, in.Code)
	if subtle.ConstantTimeCompare([]byte(hash), []byte(rec.Hash)) != 1 {
		a.resetCodes[in.ID] = rec
		a.resetMu.Unlock()
		jsonError(w, 400, "کد بازیابی درست نیست")
		return
	}
	rec.Used = true
	a.resetCodes[in.ID] = rec
	a.resetMu.Unlock()
	password, salt := hashPasswordV4(in.Password)
	a.store.mu.Lock()
	u := a.store.userByEmailLocked(email)
	if u == nil || !u.Active {
		a.store.mu.Unlock()
		jsonError(w, 400, "کد نامعتبر است")
		return
	}
	old := *u
	sessions := append([]Session(nil), a.store.state.Sessions...)
	u.PasswordHash = password
	u.Salt = salt
	u.PasswordScheme = "PBKDF2"
	u.NeedsPasswordReset = false
	kept := a.store.state.Sessions[:0]
	for _, session := range a.store.state.Sessions {
		if session.UserID != u.ID {
			kept = append(kept, session)
		}
	}
	a.store.state.Sessions = kept
	uid := u.ID
	e := a.store.saveLocked()
	if e != nil {
		*u = old
		a.store.state.Sessions = sessions
	}
	a.store.mu.Unlock()
	a.resetMu.Lock()
	delete(a.resetCodes, in.ID)
	a.resetMu.Unlock()
	if e != nil {
		jsonError(w, 500, "ثبت رمز انجام نشد؛ دوباره کد درخواست کنید")
		return
	}
	a.assistantMu.Lock()
	h := a.assistant
	a.assistantMu.Unlock()
	if h != nil {
		h.mu.Lock()
		client := h.clients[uid]
		h.mu.Unlock()
		if client != nil {
			_ = client.cmd.Process.Kill()
		}
	}
	jsonWrite(w, 200, map[string]any{"reset": true, "detail": "رمز عبور تغییر کرد؛ دوباره وارد شوید"})
}
