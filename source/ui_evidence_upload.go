package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"image"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

const (
	maxUIEvidenceImages = 40
	maxUIEvidenceBytes  = 4 << 20
)

func stageUIEvidence(dir string, header *multipart.FileHeader) (BusinessSource, error) {
	var source BusinessSource
	input, err := header.Open()
	if err != nil {
		return source, err
	}
	defer input.Close()

	data, err := io.ReadAll(io.LimitReader(input, maxUIEvidenceBytes+1))
	if err != nil {
		return source, err
	}
	name := filepath.Base(header.Filename)
	ext := strings.ToLower(filepath.Ext(name))
	expected := map[string]string{".png": "image/png", ".jpeg": "image/jpeg", ".jpg": "image/jpeg", ".webp": "image/webp"}
	if len(data) > maxUIEvidenceBytes || http.DetectContentType(data) != expected[ext] {
		return source, fmt.Errorf("invalid image")
	}
	if ext != ".webp" {
		if _, _, err := image.DecodeConfig(bytes.NewReader(data)); err != nil {
			return source, err
		}
	}

	out, err := os.CreateTemp(dir, "ui-*"+ext)
	if err != nil {
		return source, err
	}
	_, writeErr := out.Write(data)
	closeErr := out.Close()
	if writeErr != nil || closeErr != nil {
		_ = os.Remove(out.Name())
		if writeErr != nil {
			return source, writeErr
		}
		return source, closeErr
	}

	return BusinessSource{Filename: name, Path: out.Name(), Checksum: fmt.Sprintf("%x", sha256.Sum256(data))}, nil
}

func (a *App) saveUIEvidenceBatch(w http.ResponseWriter, u *User, bid int, dir string, files []*multipart.FileHeader) {
	if len(files) == 0 || len(files) > maxUIEvidenceImages {
		jsonError(w, 400, "بین ۱ تا ۴۰ تصویر UI/UX انتخاب کنید.")
		return
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		jsonError(w, 500, "ذخیرهٔ تصاویر UI/UX ناموفق بود.")
		return
	}
	staged := make([]BusinessSource, 0, len(files))
	kept := make(map[string]bool)
	defer func() {
		for _, source := range staged {
			if !kept[source.Path] {
				_ = os.Remove(source.Path)
			}
		}
	}()
	for _, file := range files {
		source, err := stageUIEvidence(dir, file)
		if err != nil {
			jsonError(w, 400, "هر تصویر UI/UX باید PNG، JPEG یا WebP معتبر و حداکثر ۴ مگابایت باشد.")
			return
		}
		staged = append(staged, source)
	}

	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	b := a.store.businessByIDLocked(bid)
	if b == nil || !a.store.hasTeamAccessLocked(u.ID, u.Role, b.TeamID) {
		jsonError(w, 404, "بیزنس پیدا نشد")
		return
	}
	current := make(map[string]int)
	activeCount, version, duplicateID := 0, 0, 0
	for _, source := range a.store.state.Sources {
		if source.BusinessID == bid && source.SourceType == "UI_IMAGE" {
			version = max(version, source.VersionNo)
			if source.IsCurrent {
				current[source.Checksum] = source.ID
				activeCount++
			}
		}
	}
	pending := make([]BusinessSource, 0, len(staged))
	for _, source := range staged {
		if id, duplicate := current[source.Checksum]; duplicate {
			duplicateID = id
			continue
		}
		current[source.Checksum] = 0
		pending = append(pending, source)
	}
	if activeCount+len(pending) > maxUIEvidenceImages {
		jsonError(w, 400, "هر بیزنس می‌تواند حداکثر ۴۰ تصویر فعال UI/UX داشته باشد.")
		return
	}
	if len(pending) == 0 {
		jsonWrite(w, 200, map[string]any{"status": "UNCHANGED", "sourceId": duplicateID})
		return
	}

	originalSources, originalID := a.store.state.Sources, a.store.state.NextID
	sources := make([]map[string]any, 0, len(pending))
	for i := range pending {
		source := &pending[i]
		version++
		source.ID = a.store.nextIDLocked()
		source.BusinessID = bid
		source.SourceType = "UI_IMAGE"
		source.VersionNo = version
		source.IsCurrent = true
		source.UploadedBy = u.ID
		source.CreatedAt = nowISO()
		a.store.state.Sources = append(a.store.state.Sources, *source)
		sources = append(sources, map[string]any{"id": source.ID, "sourceType": source.SourceType, "versionNo": source.VersionNo, "filename": source.Filename, "isCurrent": true})
	}
	if err := a.store.saveLocked(); err != nil {
		a.store.state.Sources, a.store.state.NextID = originalSources, originalID
		jsonError(w, 500, "ذخیرهٔ تصاویر UI/UX ناموفق بود.")
		return
	}
	for _, source := range pending {
		kept[source.Path] = true
	}
	jsonWrite(w, 200, map[string]any{"status": "CREATED", "source": sources[0], "sources": sources})
}
