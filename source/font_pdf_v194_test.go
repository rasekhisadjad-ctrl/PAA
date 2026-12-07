package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestV194ExplicitPDFMethodPathDoesNotInventFields(t *testing.T) {
	text := "Service list\nGET /rest/v1/customers\nPOST /rest/v1/customer/orders\nUnrelated https://example.com/search"
	snap, err := parseExplicitPDFRoutes(text)
	if err != nil || len(snap.Endpoints) != 2 {
		t.Fatalf("bad PDF route extraction %+v %v", snap, err)
	}
	if snap.Endpoints[0].Method != "GET" || snap.Endpoints[0].Path != "/rest/v1/customers" {
		t.Fatalf("unexpected route %+v", snap.Endpoints[0])
	}
	for _, e := range snap.Endpoints {
		if len(e.Request) != 0 || len(e.Response) != 0 {
			t.Fatal("PDF route extractor fabricated schema")
		}
	}
	if !strings.Contains(swaggerPDFWarning(snap, false), "Schema") {
		t.Fatal("missing partial-contract warning")
	}
}
func TestV194FontRouteNeverFallsBackToHTML(t *testing.T) {
	a := testApp(t, false)
	a.store.mu.Lock()
	dir := a.store.DataDir()
	a.store.mu.Unlock()
	font := filepath.Join(dir, "assets", "Vazirmatn-VariableFont_wght.ttf")
	_ = os.Remove(font)
	req := httptest.NewRequest(http.MethodGet, "/fonts/Vazirmatn-VariableFont_wght.ttf", nil)
	rec := httptest.NewRecorder()
	a.routes().ServeHTTP(rec, req)
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "font/ttf" || rec.Body.Len() < 20000 || bytes.HasPrefix(rec.Body.Bytes(), []byte("<html")) {
		t.Fatalf("unexpected bundled font response %d", rec.Code)
	}
	css, err := os.ReadFile("web/font_core_v194.css")
	if err != nil || !strings.Contains(string(css), "PAA Vazirmatn") {
		t.Fatal("final font CSS not provided")
	}
	index, err := os.ReadFile("web/index.html")
	if err != nil || !strings.Contains(string(index), "font_core_v194.css") {
		t.Fatal("font override not loaded")
	}
}

func TestV194SwaggerPDFFromStandardPrinter(t *testing.T) {
	p := filepath.Join("testdata", "swagger-routes-generated.pdf")
	snap, err := parseSwaggerFile(p)
	if err != nil {
		t.Fatalf("print to PDF should parse explicit routes: %v", err)
	}
	if len(snap.Endpoints) != 3 {
		t.Fatalf("wrong route count: %+v", snap.Endpoints)
	}
	expected := map[string]bool{"GET /rest/v1/customers": true, "POST /rest/v1/customer/orders": true, "DELETE /rest/v1/customer/orders/{id}": true}
	for _, e := range snap.Endpoints {
		if !expected[e.Method+" "+e.Path] {
			t.Fatalf("untrusted endpoint %+v", e)
		}
	}
	doc, err := extractAPIDocText(p)
	if err != nil || !strings.Contains(doc, "/rest/v1/customers") {
		t.Fatalf("PDF API doc extraction failed: %v - %s", err, doc)
	}
}
