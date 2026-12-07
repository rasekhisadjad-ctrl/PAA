package main

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
)

// Load only the user's existing local Vazirmatn archive; the release contains no font binary.
// The copied font is stored in this computer's private PAA assets folder.
func ensureLocalVazirmatnFont(dataDir, root string) {
	target := filepath.Join(dataDir, "assets", "Vazirmatn-VariableFont_wght.ttf")
	if goodLocalFont(target) {
		return
	}
	candidates := []string{
		filepath.Join(root, "font-farsi-vazirmatn-ufont.ir_.zip"),
		filepath.Join(root, "Vazirmatn.zip"),
		filepath.Join(root, "Vazirmatn-VariableFont_wght.ttf"),
	}
	if home, err := os.UserHomeDir(); err == nil {
		candidates = append(candidates,
			filepath.Join(home, "Downloads", "font-farsi-vazirmatn-ufont.ir_.zip"),
			filepath.Join(home, "Downloads", "Vazirmatn.zip"),
			filepath.Join(home, "Downloads", "Vazirmatn-VariableFont_wght.ttf"))
	}
	for _, candidate := range candidates {
		data, err := readLocalFontCandidate(candidate)
		if err != nil || len(data) < 1024 || len(data) > 4<<20 || !validFontSignature(data) {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
			continue
		}
		tmp := target + ".tmp"
		if err := os.WriteFile(tmp, data, 0600); err != nil {
			continue
		}
		if err := os.Rename(tmp, target); err != nil {
			_ = os.Remove(tmp)
			continue
		}
		log.Printf("Persian font loaded from user-provided local asset (%d bytes)", len(data))
		return
	}
	// Missing font is not a system error; do not block UI or show intrusive banners.
}
func validFontSignature(data []byte) bool {
	return len(data) >= 4 && (bytes.Equal(data[:4], []byte{0, 1, 0, 0}) || bytes.Equal(data[:4], []byte("OTTO")))
}
func goodLocalFont(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	s, err := f.Stat()
	if err != nil || s.Size() < 1024 || s.Size() > 4<<20 {
		return false
	}
	header := make([]byte, 4)
	_, err = io.ReadFull(f, header)
	return err == nil && validFontSignature(header)
}
func readLocalFontCandidate(path string) ([]byte, error) {
	if strings.EqualFold(filepath.Ext(path), ".ttf") {
		return os.ReadFile(path)
	}
	zr, err := zip.OpenReader(path)
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	for _, entry := range zr.File {
		if filepath.Base(entry.Name) != "Vazirmatn-VariableFont_wght.ttf" {
			continue
		}
		if entry.FileInfo().IsDir() || entry.UncompressedSize64 > 4<<20 {
			continue
		}
		in, err := entry.Open()
		if err != nil {
			return nil, err
		}
		result, err := io.ReadAll(io.LimitReader(in, (4<<20)+1))
		_ = in.Close()
		return result, err
	}
	return nil, fmt.Errorf("variable font not found in archive")
}
