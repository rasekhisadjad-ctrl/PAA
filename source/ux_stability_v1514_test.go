package main

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPreflightEPFSAndGenuineDOCX(t *testing.T) {
	d := t.TempDir()
	protected := filepath.Join(d, "protected.docx")
	if err := os.WriteFile(protected, []byte("EPFS encrypted input"), 0600); err != nil {
		t.Fatal(err)
	}
	if e := validateActiveAPIDocSource(protected); e == nil || !strings.Contains(e.Error(), "EPFS") {
		t.Fatalf("Expected informative protected-file error, got %v", e)
	}
	broken := filepath.Join(d, "broken.docx")
	if err := os.WriteFile(broken, []byte("not a zip"), 0600); err != nil {
		t.Fatal(err)
	}
	if e := validateActiveAPIDocSource(broken); e == nil || !strings.Contains(e.Error(), "DOCX") {
		t.Fatalf("Expected DOCX format diagnostic, got %v", e)
	}
	good := filepath.Join(d, "valid.docx")
	f, e := os.Create(good)
	if e != nil {
		t.Fatal(e)
	}
	z := zip.NewWriter(f)
	w, e := z.Create("word/document.xml")
	if e != nil {
		t.Fatal(e)
	}
	_, _ = w.Write([]byte(`<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body><w:p><w:r><w:t>مستند نمونه</w:t></w:r></w:p></w:body></w:document>`))
	_ = z.Close()
	_ = f.Close()
	if e = validateActiveAPIDocSource(good); e != nil {
		t.Fatalf("Valid DOCX rejected: %v", e)
	}
}
func TestStructuredPersianValidationAndEscaping(t *testing.T) {
	got := htmlFieldRules("Enum: FooEnum؛ اعتبارسنجی: field>5؛ شرط: x<y")
	if strings.Count(got, `class="field-rule-line"`) != 3 {
		t.Fatalf("Expected 3 independent validation rows: %s", got)
	}
	if !strings.Contains(got, "&gt;") || !strings.Contains(got, "&lt;") {
		t.Fatalf("Unescaped values: %s", got)
	}
	if htmlFieldRules("") != "" {
		t.Fatal("A field without controls should remain blank")
	}
	word := docxCellText("Enum: Foo؛ شرط: x")
	if !strings.Contains(word, "<w:br/>") {
		t.Fatalf("Expected readable Word row breaks: %s", word)
	}
}
