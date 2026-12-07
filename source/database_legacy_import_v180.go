package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

func legacyArchiveEntries(raw []byte) (*zip.Reader, error) {
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return nil, err
	}
	hasState := false
	var total uint64
	for _, f := range zr.File {
		rel := strings.TrimPrefix(filepath.ToSlash(f.Name), "data/")
		if f.FileInfo().IsDir() && (rel == "" || rel == "data/") {
			continue
		}
		normalized := rel
		if f.FileInfo().IsDir() {
			normalized = strings.TrimSuffix(normalized, "/")
		}
		cleaned := path.Clean(normalized)
		if cleaned != normalized || cleaned == "." || strings.HasPrefix(cleaned, "/") || strings.HasPrefix(cleaned, "../") || strings.Contains(cleaned, "\\") || strings.Contains(cleaned, ":") || f.FileInfo().Mode()&os.ModeSymlink != 0 {
			return nil, errors.New("unsafe ZIP entry")
		}
		if rel == "state.json" {
			hasState = true
		}
		total += f.UncompressedSize64
		if total > 2<<30 || f.UncompressedSize64 > 512<<20 {
			return nil, errors.New("legacy ZIP too large")
		}
	}
	if !hasState {
		return nil, errors.New("state.json was not found in the data archive")
	}
	return zr, nil
}
func (a *App) handleLegacyZIPImport(w http.ResponseWriter, r *http.Request) {
	if !loopbackRequest(r) {
		jsonError(w, 403, "legacy import is local-only")
		return
	}
	if v := r.Header.Get("Origin"); v != "" && !strings.HasPrefix(v, "http://127.0.0.1:") && !strings.HasPrefix(v, "http://localhost:") {
		jsonError(w, 403, "foreign origin")
		return
	}
	a.store.mu.RLock()
	empty := len(a.store.state.Users) == 0 && len(a.store.state.Teams) == 0 && len(a.store.state.Runs) == 0
	a.store.mu.RUnlock()
	if !empty {
		jsonError(w, 409, "در سامانه اطلاعات وجود دارد. واردکردن بسته قدیمی فقط در فضای تازه و خالی مجاز است")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 256<<20)
	if err := r.ParseMultipartForm(16 << 20); err != nil {
		jsonError(w, 413, "archive is too large")
		return
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		jsonError(w, 400, "فایل ZIP انتخاب نشده است")
		return
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, 256<<20))
	if err != nil {
		jsonError(w, 400, err.Error())
		return
	}
	zr, err := legacyArchiveEntries(raw)
	if err != nil {
		jsonError(w, 422, err.Error())
		return
	}
	for _, f := range zr.File {
		if strings.TrimPrefix(filepath.ToSlash(f.Name), "data/") != "state.json" {
			continue
		}
		reader, err := f.Open()
		if err != nil {
			jsonError(w, 422, err.Error())
			return
		}
		b, err := io.ReadAll(io.LimitReader(reader, 128<<20))
		reader.Close()
		if err != nil {
			jsonError(w, 422, err.Error())
			return
		}
		var state State
		if json.Unmarshal(b, &state) != nil || state.FormatVersion < 4 {
			jsonError(w, 422, "ساختار state.json نسخه قدیمی معتبر نیست")
			return
		}
		break
	}
	pending := filepath.Join(a.store.dataDir, ".pending-legacy.zip")
	if err := os.WriteFile(pending+".tmp", raw, 0600); err != nil {
		jsonError(w, 500, err.Error())
		return
	}
	if err := os.Rename(pending+".tmp", pending); err != nil {
		jsonError(w, 500, err.Error())
		return
	}
	jsonWrite(w, 200, map[string]any{"staged": true, "requiresRestart": true, "notice": "آرشیو معتبر است. برنامه را به‌طور کامل ببندید و دوباره اجرا کنید تا اطلاعات به SQLite منتقل شوند."})
}
func applyPendingLegacyImport(dataDir string) error {
	pending := filepath.Join(dataDir, ".pending-legacy.zip")
	raw, err := os.ReadFile(pending)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	zr, err := legacyArchiveEntries(raw)
	if err != nil {
		return err
	}
	stage := dataDir + ".legacy-stage"
	if _, err = os.Stat(stage); err == nil {
		return errors.New("legacy import staging directory already exists")
	}
	if err = os.MkdirAll(stage, 0700); err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	for _, f := range zr.File {
		rel := strings.TrimPrefix(filepath.ToSlash(f.Name), "data/")
		if f.FileInfo().IsDir() && (rel == "" || rel == "data/") {
			continue
		}
		path := filepath.Join(stage, filepath.FromSlash(rel))
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(path, 0700); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			return err
		}
		input, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			input.Close()
			return err
		}
		n, copyErr := io.Copy(out, io.LimitReader(input, 512<<20))
		closeErr := out.Close()
		input.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
		if uint64(n) != f.UncompressedSize64 {
			return fmt.Errorf("legacy import file length mismatch: %s", rel)
		}
	}
	old := dataDir + ".before-legacy-import-" + time.Now().UTC().Format("20060102-150405")
	if err := os.Rename(dataDir, old); err != nil {
		return err
	}
	if err := os.Rename(stage, dataDir); err != nil {
		_ = os.Rename(old, dataDir)
		return err
	}
	return nil
}
