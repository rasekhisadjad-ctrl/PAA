package main

import (
	"archive/zip"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

type backupSettings struct {
	Enabled       bool   `json:"enabled"`
	IntervalHours int    `json:"intervalHours"`
	Retain        int    `json:"retain"`
	LastSuccess   string `json:"lastSuccess"`
}

func (s *Store) getBackupSettings() backupSettings {
	x := backupSettings{Enabled: true, IntervalHours: 24, Retain: 14}
	b, err := os.ReadFile(filepath.Join(s.dataDir, "backup-settings.json"))
	if err == nil {
		_ = json.Unmarshal(b, &x)
	}
	if x.IntervalHours != 1 && x.IntervalHours != 24 && x.IntervalHours != 168 {
		x.IntervalHours = 24
	}
	if x.Retain < 1 || x.Retain > 90 {
		x.Retain = 14
	}
	return x
}
func (s *Store) writeBackupSettings(x backupSettings) error {
	if x.IntervalHours != 1 && x.IntervalHours != 24 && x.IntervalHours != 168 {
		return errors.New("invalid backup interval")
	}
	if x.Retain < 1 || x.Retain > 90 {
		return errors.New("invalid retention")
	}
	b, _ := json.MarshalIndent(x, "", "  ")
	p := filepath.Join(s.dataDir, "backup-settings.json")
	if err := os.WriteFile(p+".tmp", b, 0600); err != nil {
		return err
	}
	return os.Rename(p+".tmp", p)
}
func ensureBackupKey(dataDir string) ([]byte, error) {
	p := filepath.Join(dataDir, "backup-key.bin")
	b, err := os.ReadFile(p)
	if err == nil {
		if len(b) != 32 {
			return nil, errors.New("backup key invalid")
		}
		return b, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return nil, err
	}
	_, err = f.Write(key)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	return key, err
}
func encryptBackup(key, plain []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	out := append([]byte("PAABACKUP1"), nonce...)
	return gcm.Seal(out, nonce, plain, []byte("ProductAnalysisAgent-v1")), nil
}
func (s *Store) createBackup() (string, error) {
	if s.sqlite == nil {
		return "", errors.New("SQLite not enabled")
	}
	if !s.backupMu.TryLock() {
		return "", errors.New("پشتیبان‌گیری دیگری در حال اجراست")
	}
	defer s.backupMu.Unlock()
	s.mu.RLock()
	for _, r := range s.state.Runs {
		if r.Status == "RUNNING" || r.Status == "QUEUED" {
			s.mu.RUnlock()
			return "", errors.New("تحلیل فعال است؛ پس از پایان دوباره تلاش کنید")
		}
	}
	s.mu.RUnlock()
	backups := filepath.Join(s.dataDir, "backups")
	if err := os.MkdirAll(backups, 0700); err != nil {
		return "", err
	}
	tmpDB := filepath.Join(backups, ".snapshot-"+strconv.FormatInt(time.Now().UnixNano(), 10)+".db")
	defer os.Remove(tmpDB)
	snapshot, err := sqliteOpen(filepath.Join(s.dataDir, "paa.db"))
	if err != nil {
		return "", err
	}
	err = snapshot.exec("PRAGMA busy_timeout=3000; VACUUM INTO " + sqlQuote(tmpDB))
	snapshot.close()
	if err != nil {
		return "", fmt.Errorf("SQLite snapshot: %w", err)
	}
	rawFile, err := os.CreateTemp(backups, ".zip-working-")
	if err != nil {
		return "", err
	}
	tmpZip := rawFile.Name()
	defer os.Remove(tmpZip)
	defer rawFile.Close()
	zw := zip.NewWriter(rawFile)
	var total uint64
	addFile := func(path, archiveName string) error {
		src, err := os.Open(path)
		if err != nil {
			return err
		}
		defer src.Close()
		info, err := src.Stat()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return errors.New("non-regular asset")
		}
		total += uint64(info.Size())
		if total > maxBackupExpanded {
			return errors.New("حجم کل داده از سقف پشتیبان‌گیری عبور کرده است")
		}
		h := &zip.FileHeader{Name: filepath.ToSlash(archiveName), Method: zip.Deflate}
		h.SetMode(0600)
		writer, err := zw.CreateHeader(h)
		if err != nil {
			return err
		}
		_, err = io.Copy(writer, src)
		return err
	}
	if err = addFile(tmpDB, "database/paa.db"); err != nil {
		zw.Close()
		rawFile.Close()
		return "", err
	}
	// Conversations have their own WAL database. Capture a SQLite snapshot,
	// never copy a database file and its WAL at unrelated instants.
	assistantPath := filepath.Join(s.dataDir, "assistant.db")
	if _, statErr := os.Stat(assistantPath); statErr == nil {
		db, e := sqliteOpen(assistantPath)
		if e != nil {
			return "", e
		}
		assistantSnapshot := tmpDB + ".assistant"
		defer os.Remove(assistantSnapshot)
		e = db.exec("PRAGMA busy_timeout=2000; VACUUM INTO " + sqlQuote(assistantSnapshot))
		db.close()
		if e != nil {
			return "", e
		}
		if e = addFile(assistantSnapshot, "assistant.db"); e != nil {
			return "", e
		}
	}
	for _, folder := range []string{"storage", "devstudio", "ai-reviews"} {
		base := filepath.Join(s.dataDir, folder)
		if _, err := os.Stat(base); os.IsNotExist(err) {
			continue
		}
		err = filepath.Walk(base, func(path string, info os.FileInfo, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if info.IsDir() {
				return nil
			}
			if !info.Mode().IsRegular() {
				return errors.New("symlink / special asset prohibited")
			}
			rel, e := filepath.Rel(s.dataDir, path)
			if e != nil {
				return e
			}
			return addFile(path, rel)
		})
		if err != nil {
			zw.Close()
			rawFile.Close()
			return "", err
		}
	}
	for _, name := range []string{"app-secret.bin", "mail-settings.json"} {
		path := filepath.Join(s.dataDir, name)
		if _, err = os.Stat(path); err == nil {
			if err = addFile(path, name); err != nil {
				return "", err
			}
		}
	}
	err = zw.Close()
	if closeErr := rawFile.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return "", err
	}
	src, err := os.Open(tmpZip)
	if err != nil {
		return "", err
	}
	defer src.Close()
	info, err := src.Stat()
	if err != nil {
		return "", err
	}
	if info.Size() > maxBackupUpload-(4<<20) {
		return "", errors.New("حجم فایل فشرده از سقف بازیابی عبور کرده است")
	}
	key, err := ensureBackupKey(s.dataDir)
	if err != nil {
		return "", err
	}
	name := "PAA-" + time.Now().UTC().Format("20060102-150405.000000000") + ".paabackup"
	out := filepath.Join(backups, name)
	encrypted, err := os.OpenFile(out+".tmp", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return "", err
	}
	defer os.Remove(out + ".tmp")
	err = writeBackupStream(encrypted, src, key)
	if err == nil {
		err = encrypted.Sync()
	}
	if closeErr := encrypted.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return "", err
	}
	if err = os.Rename(out+".tmp", out); err != nil {
		return "", err
	}
	x := s.getBackupSettings()
	x.LastSuccess = time.Now().UTC().Format(time.RFC3339)
	_ = s.writeBackupSettings(x)
	_ = pruneBackups(backups, x.Retain)
	return name, nil
}
func pruneBackups(dir string, retain int) error {
	list, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	names := []string{}
	for _, f := range list {
		if !f.IsDir() && strings.HasPrefix(f.Name(), "PAA-") && strings.HasSuffix(f.Name(), ".paabackup") {
			names = append(names, f.Name())
		}
	}
	sort.Strings(names)
	if len(names) > retain {
		for _, name := range names[:len(names)-retain] {
			_ = os.Remove(filepath.Join(dir, name))
		}
	}
	return nil
}
func (a *App) handleBackups(w http.ResponseWriter, r *http.Request, u *User) {
	if u.Role != "ADMIN" {
		jsonError(w, 403, "دسترسی مدیریت نسخه پشتیبان فقط برای مدیر مجاز است")
		return
	}
	x := a.store.getBackupSettings()
	dir := filepath.Join(a.store.dataDir, "backups")
	entries, _ := os.ReadDir(dir)
	list := []map[string]any{}
	for _, f := range entries {
		if f.IsDir() || !strings.HasSuffix(f.Name(), ".paabackup") {
			continue
		}
		info, e := f.Info()
		if e != nil {
			continue
		}
		list = append(list, map[string]any{"name": f.Name(), "sizeBytes": info.Size(), "createdAt": info.ModTime().UTC().Format(time.RFC3339)})
	}
	jsonWrite(w, 200, map[string]any{"settings": x, "backups": list, "encrypted": true, "portableRestore": "requires original backup-key.bin; key is deliberately not included in backups"})
}
func (a *App) handleBackupSettings(w http.ResponseWriter, r *http.Request, u *User) {
	if u.Role != "ADMIN" {
		jsonError(w, 403, "مدیر لازم است")
		return
	}
	var in backupSettings
	if decodeJSON(r, &in) != nil {
		jsonError(w, 400, "invalid settings")
		return
	}
	current := a.store.getBackupSettings()
	in.LastSuccess = current.LastSuccess
	if err := a.store.writeBackupSettings(in); err != nil {
		jsonError(w, 422, err.Error())
		return
	}
	jsonWrite(w, 200, map[string]any{"settings": in})
}
func (a *App) handleBackupCreate(w http.ResponseWriter, r *http.Request, u *User) {
	if u.Role != "ADMIN" {
		jsonError(w, 403, "مدیر لازم است")
		return
	}
	name, err := a.store.createBackup()
	if err != nil {
		jsonError(w, 409, err.Error())
		return
	}
	jsonWrite(w, 200, map[string]any{"created": name})
}

// Form navigation lets the browser stream large backups directly to disk.
func (a *App) handleBackupDownloadForm(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	if err := r.ParseForm(); err != nil {
		jsonError(w, 400, "درخواست دانلود نامعتبر است")
		return
	}
	r.Header.Set("Authorization", "Bearer "+r.PostForm.Get("session"))
	u, ok := a.requireUser(w, r)
	if ok {
		a.handleBackupDownload(w, r, u)
	}
}
func (a *App) handleBackupDownload(w http.ResponseWriter, r *http.Request, u *User) {
	if u.Role != "ADMIN" {
		jsonError(w, 403, "مدیر لازم است")
		return
	}
	name := r.PathValue("name")
	if !strings.HasPrefix(name, "PAA-") || !strings.HasSuffix(name, ".paabackup") || filepath.Base(name) != name {
		jsonError(w, 400, "invalid filename")
		return
	}
	w.Header().Set("Content-Disposition", "attachment; filename="+strconv.Quote(name))
	w.Header().Set("Content-Type", "application/octet-stream")
	http.ServeFile(w, r, filepath.Join(a.store.dataDir, "backups", name))
}
func (a *App) autoBackupLoop() {
	for {
		x := a.store.getBackupSettings()
		if x.Enabled {
			last, _ := time.Parse(time.RFC3339, x.LastSuccess)
			if time.Since(last) >= time.Duration(x.IntervalHours)*time.Hour {
				_, _ = a.store.createBackup()
			}
		}
		time.Sleep(30 * time.Minute)
	}
}
