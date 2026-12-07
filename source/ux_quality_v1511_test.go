package main

import (
	"archive/zip"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestQualitySourceTablesAndExports(t *testing.T) {
	path := "/mnt/data/اصلاحیه-مستند درخواست المثنی(3).DOCX"
	if _, e := os.Stat(path); e != nil {
		t.Skip("fixture not present")
	}
	a := map[string]any{"services": []any{map[string]any{"serviceId": "SRV-001", "businessName": "درخواست کارت المثنی", "effectiveContract": map[string]any{"method": "POST", "endpoint": "/card/requests/secondary/cards"}, "requestFields": []any{map[string]any{"technicalName": "cardPAN", "businessLabel": "شماره کارت", "effectiveContract": map[string]any{"dataType": "string", "required": true}}}, "responseFields": []any{map[string]any{"technicalName": "requestState", "businessLabel": "وضعیت درخواست", "effectiveContract": map[string]any{"dataType": "integer"}}}}}, "scenarios": []any{}, "uiFields": []any{}, "businessRules": []any{}, "fieldMappings": []any{}, "dependencies": []any{}, "conflicts": []any{}}
	txt, e := extractAPIDocText(path)
	if e != nil {
		t.Fatal(e)
	}
	annotateOutputEvidence(a, txt, path)
	if len(asSlice(a["enums"])) < 4 {
		t.Errorf("not enough enums: %d", len(asSlice(a["enums"])))
	}
	if len(asSlice(a["configs"])) < 10 {
		t.Errorf("not enough configs: %d", len(asSlice(a["configs"])))
	}
	found := false
	for _, v := range asSlice(a["enums"]) {
		x := anyMap(v)
		if pstr(x, "name") == "FeeDiscountCauseEnum" {
			found = true
			if len(asSlice(x["values"])) < 6 {
				t.Errorf("enum values missing: %v", x["values"])
			}
		}
	}
	if !found {
		t.Error("expected enum missing")
	}
	base := t.TempDir()
	srcServices, _, scanErr := inspectSourceDOCX(path)
	if scanErr != nil || len(srcServices) == 0 {
		t.Fatal("DOCX source service sections missing", scanErr)
	}
	catalog := []any{}
	for i, op := range srcServices {
		catalog = append(catalog, map[string]any{"serviceId": fmt.Sprintf("SRC-%d", i), "businessName": op.Name, "effectiveContract": map[string]any{"endpoint": op.Path, "method": op.Method}})
	}
	a["services"] = catalog
	a["uiEvidenceImages"] = assignDOCXImageOwners(path, sourceImageEvidence(path, nil, base), a)
	if len(asSlice(a["uiEvidenceImages"])) == 0 {
		t.Error("expected embedded media")
	}
	var svc map[string]any
	for _, raw := range asSlice(a["services"]) {
		item := anyMap(raw)
		if len(selectedServiceImages(a, item)) > 0 {
			svc = item
			break
		}
	}
	if svc == nil {
		t.Skip("No image-bearing service found")
	}
	ht := servicePageHTMLQuality(a, svc)
	for _, tag := range []string{"پارامترهای خروجی", "سرویس Enum", "کانفیگ‌ها", "نمونه خروجی موفق سرویس", "رابط کاربری UI/UX"} {
		if !strings.Contains(ht, tag) {
			t.Error("missing " + tag)
		}
	}
	p := filepath.Join(base, "01-service.docx")
	if e := writeDOCXService(p, a, svc, base); e != nil {
		t.Fatal(e)
	}
	z, e := zip.OpenReader(p)
	if e != nil {
		t.Fatal(e)
	}
	defer z.Close()
	hasMedia := false
	for _, f := range z.File {
		if strings.HasPrefix(f.Name, "word/media/") {
			hasMedia = true
		}
	}
	if !hasMedia {
		t.Error("DOCX does not embed source image")
	}
	var buffer bytes.Buffer
	_ = buffer
}
func TestAggregateApprovalCreatesParentLinks(t *testing.T) {
	a := map[string]any{"services": []any{map[string]any{"serviceId": "SRV-001", "businessName": "اول"}, map[string]any{"serviceId": "SRV-002", "businessName": "دوم"}}, "aggregateCandidates": []any{map[string]any{"aggregateId": "AGG-1", "name": "تجمیع دو سرویس", "serviceRefs": []any{"SRV-001", "SRV-002"}, "request": []any{}, "response": []any{map[string]any{"technicalName": "result"}}, "status": "CANDIDATE"}}}
	if e := applyAggregateApproval(a, 0, nil); e != nil {
		t.Fatal(e)
	}
	if len(asSlice(a["services"])) != 3 {
		t.Fatal("aggregate document missing")
	}
	for _, v := range asSlice(a["services"])[:2] {
		if !containsRef(anyMap(v)["parentAggregateRefs"], "AGG-1") {
			t.Fatal("parent tag missing")
		}
	}
	if e := applyAggregateApproval(a, 0, nil); e != nil {
		t.Fatal(e)
	}
	if len(asSlice(a["services"])) != 3 {
		t.Fatal("duplicate aggregate created")
	}
}
