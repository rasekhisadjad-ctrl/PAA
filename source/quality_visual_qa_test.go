package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestQualityVisualQA(t *testing.T) {
	dir := os.Getenv("PAA_QA_DIR")
	if dir == "" {
		t.Skip("visual QA output optional")
	}
	path := "/mnt/data/اصلاحیه-مستند درخواست المثنی(3).DOCX"
	if _, e := os.Stat(path); e != nil {
		t.Skip("fixture missing")
	}
	_ = os.MkdirAll(dir, 0755)
	svc := map[string]any{"serviceId": "SRV-001", "businessName": "سرویس درخواست کارت المثنی نقدی", "technicalName": "requestSecondaryCard", "effectiveContract": map[string]any{"method": "POST", "endpoint": "/card/requests/secondary/cards", "operationId": "requestSecondaryCard"}, "requestFields": []any{map[string]any{"technicalName": "cardPAN", "businessLabel": "شماره کارت", "effectiveContract": map[string]any{"dataType": "string", "required": true}}, map[string]any{"technicalName": "customerNumber", "businessLabel": "شماره مشتری", "effectiveContract": map[string]any{"dataType": "string", "required": true}}, map[string]any{"technicalName": "requestCause", "businessLabel": "علت درخواست", "effectiveContract": map[string]any{"dataType": "integer", "required": true}}}, "responseFields": []any{map[string]any{"technicalName": "requestState", "businessLabel": "وضعیت درخواست", "effectiveContract": map[string]any{"dataType": "integer"}}}}
	a := map[string]any{"services": []any{svc}, "scenarios": []any{map[string]any{"name": "ثبت درخواست کارت المثنی", "description": "پس از انتخاب کارت، کاربر علت درخواست را ثبت می‌کند.", "serviceRefs": []any{"SRV-001"}}}, "uiFields": []any{}, "businessRules": []any{}, "fieldMappings": []any{}, "dependencies": []any{}, "conflicts": []any{}}
	txt, _ := extractAPIDocText(path)
	annotateOutputEvidence(a, txt, path)
	applySourceTableRules(a, path)
	a["uiEvidenceImages"] = sourceImageEvidence(path, nil, dir)
	html := filepath.Join(dir, "01-service.html")
	_ = os.WriteFile(html, []byte(servicePageHTMLQuality(a, svc, dir)), 0644)
	if e := writeDOCXService(filepath.Join(dir, "01-service.docx"), a, svc, dir); e != nil {
		t.Fatal(e)
	}
	if os.Getenv("PAA_SKIP_BROWSER_PDF") != "1" {
		if e := renderPDFWithBrowser(html, filepath.Join(dir, "01-service.pdf")); e != nil {
			t.Log("PDF render unavailable:", e)
		}
	}
}
