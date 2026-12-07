package main

import (
	"os"
	"strings"
	"testing"
)

func TestPersianOutputUsesConfiguredPersianFontFamily(t *testing.T) {
	if !strings.Contains(docxStyles(), `w:ascii="Vazirmatn"`) {
		t.Fatal("Word default font not configured")
	}
	full := buildFullReportHTML(map[string]any{})
	if !strings.Contains(full, `"B Nazanin"`) {
		t.Fatal("HTML report font must match Persian application UI")
	}
	p, err := os.ReadFile("web/styles.css")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(p), `html[lang="fa"]`) || (!strings.Contains(string(p), `font-family:Vazirmatn`) && !strings.Contains(string(p), `--app-fa-font`) && !strings.Contains(string(p), `font-family:var(--app-fa-font)`)) {
		t.Fatal("Persian stylesheet font missing")
	}
	p, err = os.ReadFile("web/app.js")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(p), `analysis-notices-collapse`) {
		t.Fatal("Analysis status must be a details control")
	}
	if !strings.Contains(string(p), `toggleBusinessTree(event`) {
		t.Fatal("Team tree expand and collapse control missing")
	}
}
