package main

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func makeOperationDOCX(t *testing.T) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "api.docx")
	fd, e := os.Create(file)
	if e != nil {
		t.Fatal(e)
	}
	z := zip.NewWriter(fd)
	p, e := z.Create("word/document.xml")
	if e != nil {
		t.Fatal(e)
	}
	mkP := func(text, style string) string {
		tag := ""
		if style != "" {
			tag = `<w:pPr><w:pStyle w:val="` + style + `"/></w:pPr>`
		}
		return `<w:p>` + tag + `<w:r><w:t>` + text + `</w:t></w:r></w:p>`
	}
	cell := func(text string) string { return `<w:tc>` + mkP(text, "") + `</w:tc>` }
	row := func(method, path, auth string) string {
		return `<w:tbl><w:tr>` + cell(method) + cell(path) + cell(auth) + `</w:tr></w:tbl>`
	}
	xml := `<?xml version="1.0"?><w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>` +
		mkP("۲.۱ دریافت سرویس", "Heading2") + row("GET", "/api/v1/test/{id}", "Bearer Token") +
		mkP("GET /api/v1/test/123", "") +
		mkP("۲.۲ حذف سرویس", "Heading2") + row("DELETE", "/api/v1/test/{id}", "Bearer Token") +
		mkP("DELETE /api/v1/test/123", "") + `</w:body></w:document>`
	if _, e = p.Write([]byte(xml)); e != nil {
		t.Fatal(e)
	}
	if e = z.Close(); e != nil {
		t.Fatal(e)
	}
	fd.Close()
	return file
}
func TestV198DOCXCountsOnlyAuthoritativeOperationRows(t *testing.T) {
	path := makeOperationDOCX(t)
	svc, e := previewSourceServices(path)
	if e != nil {
		t.Fatal(e)
	}
	if len(svc) != 2 {
		t.Fatalf("expected only 2 main operations, got %d", len(svc))
	}
	if svc[0].BusinessName != "دریافت سرویس" || svc[1].BusinessName != "حذف سرویس" {
		t.Fatalf("wrong localized titles: %+v", svc)
	}
	if strings.Contains(svc[0].Path, "123") || strings.Contains(svc[1].Path, "123") {
		t.Fatalf("sample route promoted to service")
	}
}
func TestV198ExistingAnalysisCanonicalizedByOperation(t *testing.T) {
	docs := []Endpoint{{Method: "GET", Path: "/api/v1/test/{id}", BusinessName: "دریافت سرویس"}, {Method: "DELETE", Path: "/api/v1/test/{id}", BusinessName: "حذف سرویس"}}
	entries := []any{}
	for i, k := range []string{"GET /api/v1/test/{id}", "GET /api/v1/test/123", "DELETE /api/v1/test/{id}", "DELETE /api/v1/test/123", "GET /api/v1/test/{id}"} {
		p := strings.SplitN(k, " ", 2)
		entries = append(entries, map[string]any{"serviceId": string(rune('A' + i)), "sourceMethod": p[0], "sourceEndpoint": p[1], "businessName": k, "effectiveContract": map[string]any{"method": p[0], "endpoint": p[1]}, "requestFields": []any{}, "responseFields": []any{}})
	}
	a := map[string]any{"services": entries, "analysisSummary": map[string]any{"servicesDetected": 5}}
	if !canonicalizeServiceModel(a, docs) {
		t.Fatal("expected modification")
	}
	items := asSlice(a["services"])
	if len(items) != 2 {
		t.Fatalf("expected 2 canonical services got %d", len(items))
	}
	if pstr(anyMap(items[0]), "businessName") != "دریافت سرویس" {
		t.Fatalf("not localized: %#v", items[0])
	}
	if asInt(anyMap(a["analysisSummary"])["servicesDetected"]) != 2 {
		t.Fatal("incorrect summary")
	}
	if bytes.Contains([]byte(pstr(anyMap(items[0]), "sourceEndpoint")), []byte("123")) {
		t.Fatal("sample URL selected")
	}
}
func TestV198PersianEvidenceDescriptions(t *testing.T) {
	for field, expect := range map[string]string{"Date": "تاریخ و زمان", "ResultData.chunks[].chunkNumber": "شماره ترتیبی", "IsSuccess": "موفقیت", "ErrorList[].code": "کد اختصاصی"} {
		desc := persianFieldExplanation(field, "Date when response was generated")
		if !strings.Contains(desc, expect) || !isPersianText(desc) {
			t.Fatalf("field %s: %q", field, desc)
		}
	}
}
