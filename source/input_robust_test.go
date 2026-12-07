package main

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFixture(t *testing.T, filename string, body []byte) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), filename)
	if err := os.WriteFile(p, body, 0600); err != nil {
		t.Fatal(err)
	}
	return p
}
func TestEPFSProtectedDocIsRejected(t *testing.T) {
	p := writeFixture(t, "protected.docx", append([]byte("EPFS"), []byte("ciphertext-content")...))
	_, err := extractAPIDocText(p)
	if err == nil || !strings.Contains(err.Error(), "EPFS") {
		t.Fatalf("expected explicit EPFS rejection, got %v", err)
	}
}
func TestBinaryDoesNotPassAsPlaintext(t *testing.T) {
	p := writeFixture(t, "garbage.docx", []byte{0xff, 0x00, 0xd0, 0xf0, 0x40, 0x00})
	if _, err := extractAPIDocText(p); err == nil {
		t.Fatal("binary must not be accepted as document")
	}
}
func TestSwaggerJSONByContentEvenIfExtensionUnknown(t *testing.T) {
	b := []byte(`{"openapi":"3.0.1","paths":{"/card/request":{"post":{"operationId":"addCardRequest","requestBody":{"required":true,"content":{"application/json":{"schema":{"type":"object","required":["customerNumber"],"properties":{"customerNumber":{"type":"string"}}}}}},"responses":{"200":{"description":"OK"}}}}}}`)
	p := writeFixture(t, "api.txt", b)
	s, err := parseSwaggerFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Endpoints) != 1 || s.Endpoints[0].Method != "POST" || s.Endpoints[0].Path != "/card/request" {
		t.Fatalf("unexpected endpoint: %+v", s)
	}
	fields := s.Endpoints[0].Request
	if len(fields) != 1 || fields[0]["technicalName"] != "customerNumber" {
		t.Fatalf("request fields not extracted: %+v", fields)
	}
}
func TestSwaggerYAMLParsing(t *testing.T) {
	p := writeFixture(t, "api.yaml", []byte("openapi: 3.0.1\npaths:\n  /card/request:\n    post:\n      operationId: addCardRequest\n      responses:\n        '200':\n          description: OK\n"))
	snap, err := parseSwaggerFile(p)
	if err != nil || len(snap.Endpoints) != 1 || snap.Endpoints[0].OperationID != "addCardRequest" {
		t.Fatalf("yaml failed: %+v %v", snap, err)
	}
}
func TestWordXMLExtraction(t *testing.T) {
	p := filepath.Join(t.TempDir(), "doc.docx")
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	w, e := z.Create("word/document.xml")
	if e != nil {
		t.Fatal(e)
	}
	_, _ = w.Write([]byte(`<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body><w:p><w:r><w:t>ثبت درخواست المثنی</w:t></w:r></w:p><w:p><w:r><w:t>POST /card/update-card-request/{id}</w:t></w:r></w:p></w:body></w:document>`))
	_ = z.Close()
	_ = f.Close()
	text, err := extractAPIDocText(p)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, "ثبت درخواست المثنی") {
		t.Fatalf("text not extracted: %s", text)
	}
	ss := detectDocServices(text)
	if len(ss) != 1 || ss[0].Method != "POST" {
		t.Fatalf("did not detect POST: %+v", ss)
	}
}
func TestHTTPMethodNeverSelectedByFirstMatch(t *testing.T) {
	snap := SwaggerSnapshot{Endpoints: []Endpoint{{Path: "/card/x", Method: "GET", OperationID: "getX"}, {Path: "/card/x", Method: "POST", OperationID: "postX"}}}
	srv, _ := reconcileServices([]Endpoint{{Path: "/card/x", Method: "POST", OperationID: "postX"}}, snap)
	if len(srv) != 1 || anyMap(srv[0]["effectiveContract"])["method"] != "POST" {
		t.Fatalf("wrong method: %+v", srv)
	}
	_, con := reconcileServices([]Endpoint{{Path: "/card/x", OperationID: ""}}, snap)
	if len(con) != 1 || con[0]["resolution"] != "NEEDS_HUMAN_DECISION" {
		t.Fatalf("ambiguous method must require review: %+v", con)
	}
}
func TestUserSwaggerPDF(t *testing.T) {
	p := "/mnt/data/openapi.pdf"
	if _, err := os.Stat(p); err != nil {
		t.Skip("user PDF fixture not present")
	}
	snap, err := parseSwaggerFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Endpoints) < 200 {
		t.Fatalf("expected hundreds of actual PDF operations; found %d", len(snap.Endpoints))
	}
	method := map[string]bool{}
	for _, ep := range snap.Endpoints {
		if !isSaneOpenAPIPath(ep.Path) {
			t.Fatalf("invalid PDF endpoint %q", ep.Path)
		}
		method[ep.Method+" "+ep.Path] = true
	}
	if !method["PUT /systemjobs/update"] || !method["GET /supportDepositProfile/{id}"] {
		t.Fatalf("known PDF contracts missing")
	}
}
