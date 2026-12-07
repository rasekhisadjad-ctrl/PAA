package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestModelCatalogChatGPTShape(t *testing.T) {
	m := map[string]any{"models": []any{map[string]any{"slug": "gpt-6.1-sol", "display_name": "GPT-6.1 Sol", "visibility": "list"}, map[string]any{"slug": "hidden", "visibility": "hidden"}}}
	x := parseOpenAIModelCatalog(m)
	if len(x) != 1 || x[0] != "gpt-6.1-sol" {
		t.Fatalf("%#v", x)
	}
}
func TestModelCatalogAPIKeyShape(t *testing.T) {
	m := map[string]any{"data": []any{map[string]any{"id": "gpt-6-luna"}, map[string]any{"id": "text-embedding-3-small"}}}
	x := parseOpenAIModelCatalog(m)
	if len(x) != 1 || x[0] != "gpt-6-luna" {
		t.Fatalf("%#v", x)
	}
}
func TestAPIDocPlainRecovery(t *testing.T) {
	p := filepath.Join(t.TempDir(), "bad.docx")
	os.WriteFile(p, []byte("GET /CMS/rest/customer/signature"), 0644)
	txt, err := extractAPIDocText(p)
	if err != nil || len(detectDocServices(txt)) != 1 {
		t.Fatalf("%v %q", err, txt)
	}
}
func TestAPIDocRejectsOLE(t *testing.T) {
	p := filepath.Join(t.TempDir(), "old.docx")
	os.WriteFile(p, []byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}, 0644)
	if _, err := extractAPIDocText(p); err == nil {
		t.Fatal("expected legacy .doc rejection")
	}
}
