package main

import (
	"archive/zip"
	"bytes"
	"context"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func visualFixtureDOCX(t *testing.T) string {
	t.Helper()
	var img bytes.Buffer
	if err := png.Encode(&img, image.NewRGBA(image.Rect(0, 0, 40, 120))); err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for name, data := range map[string][]byte{"word/document.xml": []byte(`<document><p><blip embed="rId1"/><blip embed="rId2"/></p></document>`), "word/media/portrait.png": img.Bytes(), "word/media/duplicate.png": img.Bytes(), "word/media/vector.svg": []byte(`<svg/>`)} {
		f, e := w.Create(name)
		if e != nil {
			t.Fatal(e)
		}
		f.Write(data)
	}
	w.Close()
	p := filepath.Join(t.TempDir(), "fixture.docx")
	os.WriteFile(p, b.Bytes(), 0600)
	return p
}
func TestDocumentVisualExtraction(t *testing.T) {
	images := extractDocumentVisuals(context.Background(), visualFixtureDOCX(t), t.TempDir())
	pending, unsupported := 0, 0
	for _, x := range images {
		v := anyMap(x)
		if pstr(v, "status") == "PENDING" {
			pending++
			if len(asSlice(v["occurrences"])) != 2 {
				t.Error("duplicate provenance lost")
			}
		}
		if pstr(v, "status") == "UNSUPPORTED" {
			unsupported++
		}
	}
	if pending != 1 || unsupported != 1 {
		t.Fatalf("small portrait dropped or unsupported omitted: %v", images)
	}
}
func TestVisualEvidenceCompleteness(t *testing.T) {
	images := []any{map[string]any{"id": "VIS-1", "status": "REVIEWED", "text": "fixture observation"}, map[string]any{"id": "VIS-2", "status": "UNREADABLE"}}
	text, issues := visualEvidenceText(images, false)
	if !strings.Contains(text, "VIS-1") || !strings.Contains(text, "fixture observation") || len(issues) != 1 {
		t.Fatal("coverage not explicit")
	}
}
func TestVisualDiagnosticsPrivacy(t *testing.T) {
	counts := visualCoverage([]any{map[string]any{"status": "REVIEWED", "text": "private document", "path": "private/path"}, map[string]any{"status": "FAILED"}})
	if counts["reviewed"] != 1 || counts["incomplete"] != 1 || len(counts) != 3 {
		t.Fatalf("not safe numeric coverage: %v", counts)
	}
}
