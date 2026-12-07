package main

import (
	"archive/zip"
	"encoding/xml"
	"io"
	"path/filepath"
	"strings"
	"testing"
)

func TestExportIdentityEmbedsFontAndLinks(t *testing.T) {
	target := swaggerTargets{Default: "https://example.test/swagger-ui/index.html"}
	raw := `<html><head></head><body><code>GET /api/v1/accounts/{id}</code></body></html>`
	styled := styleReportHTML(raw, "dotin", target)
	for _, v := range []string{"data:font/ttf;base64,", "#006839", "#F0851F", "https://example.test/swagger-ui/index.html", "Vazirmatn"} {
		if !strings.Contains(styled, v) {
			t.Fatal(v)
		}
	}
	if strings.Contains(styleReportHTML(raw, "system", target), "#F0851F") {
		t.Fatal("Dotin theme leaked")
	}
}

func TestExportWordHasValidFontAndLinkRelationships(t *testing.T) {
	file := filepath.Join(t.TempDir(), "report.docx")
	if err := writeDOCXReport(file, map[string]any{"services": []any{map[string]any{"effectiveContract": map[string]any{"method": "GET", "endpoint": "/api/items"}}}}); err != nil {
		t.Fatal(err)
	}
	if err := styleReportDOCX(file, "dotin", swaggerTargets{Default: "https://example.test/swagger"}); err != nil {
		t.Fatal(err)
	}
	z, err := zip.OpenReader(file)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	seen := map[string]string{}
	for _, f := range z.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(r)
		r.Close()
		if err != nil {
			t.Fatal(err)
		}
		seen[f.Name] = string(b)
		if strings.HasSuffix(f.Name, ".xml") || strings.HasSuffix(f.Name, ".rels") {
			decoder := xml.NewDecoder(strings.NewReader(string(b)))
			for {
				_, err = decoder.Token()
				if err == io.EOF {
					break
				}
				if err != nil {
					t.Fatalf("%s: %v", f.Name, err)
				}
			}
		}
	}
	if len(seen["word/fonts/vazirmatn.odttf"]) < 10000 || !strings.Contains(seen["word/document.xml"], "w:hyperlink") || !strings.Contains(seen["word/_rels/document.xml.rels"], "https://example.test/swagger") || !strings.Contains(seen["word/styles.xml"], "006839") {
		t.Fatal("missing Word styling resources")
	}
}
