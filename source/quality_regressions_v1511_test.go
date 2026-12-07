package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestQualityNestedJSONExamples(t *testing.T) {
	fields := []any{
		map[string]any{"technicalName": "customerNumber", "effectiveContract": map[string]any{"dataType": "string"}},
		map[string]any{"technicalName": "beneficiary.name", "effectiveContract": map[string]any{"dataType": "string"}},
		map[string]any{"technicalName": "items[].amount", "effectiveContract": map[string]any{"dataType": "number"}},
	}
	var v map[string]any
	if err := json.Unmarshal([]byte(mockJSONString(fields)), &v); err != nil {
		t.Fatal(err)
	}
	if v["customerNumber"] != "12345678" {
		t.Error("mock customer number must be a synthetic string")
	}
	if _, exists := v["beneficiary.name"]; exists {
		t.Fatal("dotted key incorrectly emitted")
	}
	if _, ok := v["beneficiary"].(map[string]any); !ok {
		t.Fatal("nested object missing")
	}
	if len(v["items"].([]any)) != 1 {
		t.Fatal("nested array missing")
	}
}

func TestStandaloneHTMLEmbedsSourceScreenshot(t *testing.T) {
	p := "/mnt/data/اصلاحیه-مستند درخواست المثنی(3).DOCX"
	if _, err := os.Stat(p); err != nil {
		t.Skip("Word fixture not present")
	}
	dir := t.TempDir()
	images := sourceImageEvidence(p, nil, dir)
	if len(images) == 0 {
		t.Fatal("No screenshot evidence found")
	}
	services, _, err := inspectSourceDOCX(p)
	if err != nil || len(services) == 0 {
		t.Fatal("Source services not found", err)
	}
	catalog := []any{}
	for i, op := range services {
		catalog = append(catalog, map[string]any{"serviceId": fmt.Sprintf("S-%d", i), "businessName": op.Name, "effectiveContract": map[string]any{"method": op.Method, "endpoint": op.Path}})
	}
	a := map[string]any{"services": catalog}
	a["uiEvidenceImages"] = assignDOCXImageOwners(p, images, a)
	var chosen map[string]any
	for _, raw := range catalog {
		candidate := anyMap(raw)
		if len(selectedServiceImages(a, candidate)) > 0 {
			chosen = candidate
			break
		}
	}
	if chosen == nil {
		t.Skip("No image-bearing service in this source")
	}
	html := servicePageHTMLQuality(a, chosen, dir)
	if !strings.Contains(html, "data:image/") {
		t.Fatal("standalone HTML references protected external media")
	}
	if _, err := os.Stat(filepath.Join(dir, "media", "evidence-01.png")); err != nil {
		t.Fatal(err)
	}
}
