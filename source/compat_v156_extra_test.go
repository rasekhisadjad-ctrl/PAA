package main

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func makeReadableDOCXNoEndpoint156(t *testing.T, path string) {
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	w, err := z.Create("word/document.xml")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?><w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body><w:p><w:r><w:t>سرویس مشاهده اطلاعات مشتری برای صفحه مدیریت کارت استفاده می‌شود. این سند عمداً URL ندارد تا مسیر AI Service Discovery فعال شود.</w:t></w:r></w:p></w:body></w:document>`))
	_ = z.Close()
	_ = f.Close()
}

func TestReadableDOCXWithoutEndpointAccepted156(t *testing.T) {
	p := filepath.Join(t.TempDir(), "api.docx")
	makeReadableDOCXNoEndpoint156(t, p)
	txt, err := extractAPIDocText(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(strings.TrimSpace(txt)) < 40 {
		t.Fatalf("text too short: %q", txt)
	}
	if len(detectDocServices(txt)) != 0 {
		t.Fatal("unexpected endpoint found")
	}
}

func TestChatGPTModelCatalogVisibility156(t *testing.T) {
	m := map[string]any{"models": []any{
		map[string]any{"slug": "gpt-6.1-sol", "display_name": "GPT-6.1 Sol", "visibility": "list"},
		map[string]any{"slug": "internal-x", "display_name": "Internal", "visibility": "hidden"},
	}}
	got := parseOpenAIModelCatalog(m)
	if len(got) != 1 || got[0] != "gpt-6.1-sol" {
		t.Fatalf("%#v", got)
	}
}
