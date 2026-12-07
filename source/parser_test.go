package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSwaggerPDFSample(t *testing.T) {
	p := filepath.Clean("/mnt/data/v10src/product_analysis_agent/sample-data/SWAGGER/api-docs-swagger.pdf")
	if _, err := os.Stat(p); os.IsNotExist(err) {
		t.Skip("optional fixture not bundled")
	}
	s, err := parseSwaggerPDF(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Endpoints) < 5 {
		t.Fatalf("expected >=5 endpoints, got %d", len(s.Endpoints))
	}
}

func TestDocxSample(t *testing.T) {
	p := filepath.Clean("/mnt/data/v10src/product_analysis_agent/sample-data/API_DOC/#U0627#U0639#U0644#U0627#U0645 #U062a#U062d#U0648#U06cc#U0644 #U06a9#U0627#U0631#U062a.DOCX")
	if _, err := os.Stat(p); os.IsNotExist(err) {
		t.Skip("optional fixture not bundled")
	}
	text, err := extractDOCXText(p)
	if err != nil {
		t.Fatal(err)
	}
	eps := detectDocServices(text)
	if len(eps) < 5 {
		t.Fatalf("expected >=5 doc services, got %d", len(eps))
	}
}
