package main

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"image"
	"image/jpeg"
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
	var jpegBytes bytes.Buffer
	jpeg.Encode(&jpegBytes, image.NewRGBA(image.Rect(0, 0, 50, 100)), nil)
	var pdf bytes.Buffer
	pdf.WriteString("%PDF-1.4\n")
	objects := []string{"<< /Type /Catalog /Pages 2 0 R >>", "<< /Type /Pages /Kids [3 0 R] /Count 1 >>", "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 200 200] /Resources << /XObject << /Im1 4 0 R >> >> /Contents 5 0 R >>", fmt.Sprintf("<< /Type /XObject /Subtype /Image /Width 50 /Height 100 /ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter /DCTDecode /Length %d >>\nstream\n%s\nendstream", jpegBytes.Len(), jpegBytes.String()), "<< /Length 30 >>\nstream\nq 50 0 0 100 0 0 cm /Im1 Do Q\nendstream"}
	offsets := []int{0}
	for i, obj := range objects {
		offsets = append(offsets, pdf.Len())
		fmt.Fprintf(&pdf, "%d 0 obj\n%s\nendobj\n", i+1, obj)
	}
	xref := pdf.Len()
	fmt.Fprintf(&pdf, "xref\n0 6\n0000000000 65535 f \n")
	for _, offset := range offsets[1:] {
		fmt.Fprintf(&pdf, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(&pdf, "trailer\n<< /Size 6 /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", xref)
	path := filepath.Join(t.TempDir(), "synthetic.pdf")
	os.WriteFile(path, pdf.Bytes(), 0600)
	visuals := extractDocumentVisuals(context.Background(), path, t.TempDir())
	if len(visuals) != 1 || pstr(anyMap(visuals[0]), "status") != "PENDING" || !strings.Contains(pstr(anyMap(visuals[0]), "source"), "page 1") {
		t.Fatalf("portable PDF images unavailable: %v", visuals)
	}
	if text, err := extractAPIDocText(path); err != nil || strings.TrimSpace(text) != "" {
		t.Fatalf("image-only intake: %q %v", text, err)
	}
}
func TestVisualEvidenceCompleteness(t *testing.T) {
	images := []any{map[string]any{"id": "VIS-1", "status": "REVIEWED", "text": "fixture observation"}, map[string]any{"id": "VIS-2", "status": "UNREADABLE"}}
	text, issues := visualEvidenceText(images, false)
	if !strings.Contains(text, "VIS-1") || !strings.Contains(text, "fixture observation") || len(issues) != 1 {
		t.Fatal("coverage not explicit")
	}
	for _, language := range []string{"fa", "en"} {
		a := map[string]any{"documentVisuals": images, "documentLanguage": language, "analysisWarnings": issues}
		caption := visualCoverageCaption(a)
		if caption == "" || !strings.Contains(buildFullReportHTML(a), caption) || !strings.Contains(buildDOCXXML(a), caption) {
			t.Fatalf("coverage absent from %s exports", language)
		}
	}
}
func TestVisualDiagnosticsPrivacy(t *testing.T) {
	counts := visualCoverage([]any{map[string]any{"status": "REVIEWED", "text": "private document", "path": "private/path"}, map[string]any{"status": "FAILED"}})
	if counts["reviewed"] != 1 || counts["incomplete"] != 1 || len(counts) != 3 {
		t.Fatalf("not safe numeric coverage: %v", counts)
	}
}
