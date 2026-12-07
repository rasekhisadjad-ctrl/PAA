package main

import (
	"archive/zip"
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const backupMagic = "PAABACKUP1"

func decryptBackup(key, ciphertext []byte) ([]byte, error) {
	b, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	g, err := cipher.NewGCM(b)
	if err != nil {
		return nil, err
	}
	prefix := len(backupMagic)
	if len(ciphertext) < prefix+g.NonceSize()+g.Overhead() || string(ciphertext[:prefix]) != backupMagic {
		return nil, errors.New("backup signature invalid")
	}
	return g.Open(nil, ciphertext[prefix:prefix+g.NonceSize()], ciphertext[prefix+g.NonceSize():], []byte("ProductAnalysisAgent-v1"))
}
func inspectBackupArchive(dataDir string, b []byte) (*zip.Reader, error) {
	key, err := ensureBackupKey(dataDir)
	if err != nil {
		return nil, err
	}
	var plain []byte
	if bytes.HasPrefix(b, []byte(backupStreamMagic)) {
		var result bytes.Buffer
		err = readBackupStream(&result, bytes.NewReader(b[len(backupStreamMagic):]), key)
		plain = result.Bytes()
	} else {
		plain, err = decryptBackup(key, b)
	}
	if err != nil {
		return nil, err
	}
	zr, err := zip.NewReader(bytes.NewReader(plain), int64(len(plain)))
	if err != nil {
		return nil, err
	}
	if err = validateBackupArchive(zr, maxBackupExpanded); err != nil {
		return nil, err
	}
	return zr, nil
}
func validateBackupArchive(zr *zip.Reader, limit uint64) error {
	seen := map[string]bool{}
	var total uint64
	for _, f := range zr.File {
		name := f.Name
		if !filepath.IsLocal(name) || strings.ContainsAny(name, "\\:") || filepath.ToSlash(filepath.Clean(name)) != name || !f.Mode().IsRegular() || seen[strings.ToLower(name)] {
			return errors.New("unsafe or duplicate backup path")
		}
		seen[strings.ToLower(name)] = true
		if f.UncompressedSize64 > limit-total {
			return errors.New("backup exceeds safety limit")
		}
		total += f.UncompressedSize64
	}
	if !seen["database/paa.db"] {
		return errors.New("backup contains no SQLite database")
	}
	if seen["paa.db"] || seen["backup-key.bin"] || seen["backup-settings.json"] {
		return errors.New("reserved backup path")
	}
	return nil
}

func restoreBackupOffline(dataDir string, encrypted []byte) error {
	zr, err := inspectBackupArchive(dataDir, encrypted)
	if err != nil {
		return err
	}
	return restoreBackupZip(dataDir, zr)
}
func restoreBackupZip(dataDir string, zr *zip.Reader) error {
	stage := dataDir + ".restore-stage"
	if _, err := os.Stat(stage); err == nil {
		return errors.New("restore staging directory already exists")
	}
	if err := os.MkdirAll(stage, 0700); err != nil {
		return err
	}
	keepStage := false
	defer func() {
		if !keepStage {
			_ = os.RemoveAll(stage)
		}
	}()
	for _, f := range zr.File {
		dstRel := f.Name
		if dstRel == "database/paa.db" {
			dstRel = "paa.db"
		}
		p := filepath.Join(stage, filepath.FromSlash(dstRel))
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(p, 0700); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			return err
		}
		r, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			r.Close()
			return err
		}
		_, err = io.Copy(out, r)
		closeErr := out.Close()
		r.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
	}
	// Reuse the local encryption key and retain backups; those are deliberately not in archive.
	for _, name := range []string{"backup-key.bin", "backup-settings.json"} {
		src := filepath.Join(dataDir, name)
		if _, err := os.Stat(src); err == nil {
			if err := copySimpleFile(src, filepath.Join(stage, name)); err != nil {
				return err
			}
		}
	}
	srcBackup := filepath.Join(dataDir, "backups")
	dstBackup := filepath.Join(stage, "backups")
	if err := os.MkdirAll(dstBackup, 0700); err != nil {
		return err
	}
	if entries, err := os.ReadDir(srcBackup); err == nil {
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".paabackup") {
				continue
			}
			if err := copySimpleFile(filepath.Join(srcBackup, e.Name()), filepath.Join(dstBackup, e.Name())); err != nil {
				return err
			}
		}
	}
	before := dataDir + ".pre-restore-" + time.Now().UTC().Format("20060102-150405")
	if err := os.Rename(dataDir, before); err != nil {
		return fmt.Errorf("backup old workspace: %w", err)
	}
	if err := os.Rename(stage, dataDir); err != nil {
		_ = os.Rename(before, dataDir)
		return err
	}
	keepStage = true
	return nil
}
func copySimpleFile(src, dst string) error {
	r, err := os.Open(src)
	if err != nil {
		return err
	}
	defer r.Close()
	w, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = io.Copy(w, r)
	if ce := w.Close(); err == nil {
		err = ce
	}
	return err
}
func (a *App) handleBackupRestoreUpload(w http.ResponseWriter, r *http.Request, u *User) {
	if u.Role != "ADMIN" {
		jsonError(w, 403, "مدیر لازم است")
		return
	}
	if !a.store.backupMu.TryLock() {
		jsonError(w, 409, "عملیات پشتیبان‌گیری دیگری در جریان است")
		return
	}
	defer a.store.backupMu.Unlock()
	r.Body = http.MaxBytesReader(w, r.Body, maxBackupUpload+(1<<20))
	reader, err := r.MultipartReader()
	if err != nil {
		jsonError(w, 400, "فایل پشتیبان انتخاب نشده است")
		return
	}
	part, err := reader.NextPart()
	if err != nil || part.FormName() != "file" {
		jsonError(w, 400, "فایل پشتیبان انتخاب نشده است")
		return
	}
	defer part.Close()
	upload, err := os.CreateTemp(a.store.dataDir, ".restore-upload-")
	if err != nil {
		jsonError(w, 500, "ذخیرهٔ موقت ممکن نیست")
		return
	}
	defer os.Remove(upload.Name())
	size, err := io.Copy(upload, io.LimitReader(part, maxBackupUpload+1))
	if closeErr := upload.Close(); err == nil {
		err = closeErr
	}
	if err != nil || size > maxBackupUpload {
		jsonError(w, 413, "فایل پشتیبان خوانده نشد یا از سقف حجم عبور کرده است")
		return
	}
	_, cleanup, err := openBackupArchive(a.store.dataDir, upload.Name())
	cleanup()
	if err != nil {
		jsonError(w, 422, "فایل پشتیبان یا کلید این نصب معتبر نیست: "+err.Error())
		return
	}
	pending := filepath.Join(a.store.dataDir, ".pending-restore.paabackup")
	if err = os.Rename(upload.Name(), pending); err != nil {
		jsonError(w, 500, "ثبت فایل بازیابی ممکن نیست")
		return
	}
	jsonWrite(w, 200, map[string]any{"staged": true, "requiresRestart": true, "notice": "پس از توقف و اجرای مجدد PAA، بازیابی اعمال می‌شود و نسخه پیشین در پوشه جدا نگهداری خواهد شد"})
}
