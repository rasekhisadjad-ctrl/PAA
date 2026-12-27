package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Bootstrap existing portable installation into a stable user-profile location.
// Legacy folder is never deleted or modified. Existing destination wins.
func preparePersistentData(root string) (string, error) {
	home := defaultPersistentDataHome()
	if home == "" {
		return "", fmt.Errorf("cannot determine data home")
	}
	dest := filepath.Clean(home)
	if err := os.MkdirAll(filepath.Dir(dest), 0700); err != nil {
		return "", err
	}
	legacy := filepath.Join(root, "data")
	if _, err := os.Stat(filepath.Join(dest, "paa.db")); err == nil {
		return dest, nil
	}
	if _, err := os.Stat(filepath.Join(dest, "legacy-import.completed")); err == nil {
		return dest, nil
	}
	if _, err := os.Stat(legacy); os.IsNotExist(err) {
		return dest, os.MkdirAll(dest, 0700)
	}
	// The package is portable: if recordings/attachments are present, opening the
	// existing tree is immediate instead of copying gigabytes before the UI appears.
	// Small legacy trees still use the verified profile migration path below.
	if legacyHasLargeMedia(legacy) {
		return legacy, nil
	}
	if err := os.MkdirAll(dest, 0700); err != nil {
		return "", err
	}
	if err := migrateLegacyFiles(legacy, dest); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(dest, "legacy-import.completed"), []byte("verified import from "+legacy+"\\n"), 0600); err != nil {
		return "", err
	}
	return dest, nil
}
func legacyHasLargeMedia(root string) bool {
	entries, err := os.ReadDir(root)
	if err != nil {
		return false
	}
	mediaDirs := map[string]bool{
		"audio": true, "recordings": true, "meeting-audio": true,
		"meeting_audio": true, "media": true, "attachments": true,
	}
	for _, entry := range entries {
		name := strings.ToLower(entry.Name())
		if entry.IsDir() && mediaDirs[name] {
			return true
		}
		for _, ext := range []string{".wav", ".mp3", ".ogg", ".webm", ".mp4", ".m4a"} {
			if strings.HasSuffix(name, ext) {
				return true
			}
		}
	}
	return false
}

func migrateLegacyFiles(from, to string) error {
	return filepath.Walk(from, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("refusing symlink %s", path)
		}
		rel, err := filepath.Rel(from, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		dst := filepath.Join(to, rel)
		if info.IsDir() {
			return os.MkdirAll(dst, 0700)
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("unexpected file type: %s", path)
		}
		if strings.HasSuffix(strings.ToLower(rel), ".tmp") {
			return nil
		}
		if _, err := os.Stat(dst); err == nil {
			return nil
		}
		src, err := os.Open(path)
		if err != nil {
			return err
		}
		defer src.Close()
		tmp := dst + ".migrating"
		target, err := os.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		hash := sha256.New()
		n, err := io.Copy(io.MultiWriter(target, hash), src)
		if err1 := target.Close(); err == nil {
			err = err1
		}
		if err != nil {
			_ = os.Remove(tmp)
			return err
		}
		if n != info.Size() {
			_ = os.Remove(tmp)
			return fmt.Errorf("copy length mismatch: %s", rel)
		}
		// Re-read staged copy to verify bytes before promotion.
		check, err := os.Open(tmp)
		if err != nil {
			return err
		}
		h := sha256.New()
		_, err = io.Copy(h, check)
		_ = check.Close()
		if err != nil {
			return err
		}
		if hex.EncodeToString(h.Sum(nil)) != hex.EncodeToString(hash.Sum(nil)) {
			return fmt.Errorf("file hash mismatch: %s", rel)
		}
		return os.Rename(tmp, dst)
	})
}
