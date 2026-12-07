package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConfluenceReferenceTemplateColumnsAndOrder(t *testing.T) {
	svc := map[string]any{"serviceId": "SRV-101", "businessName": "جست‌وجوی پرونده تسهیلاتی", "effectiveContract": map[string]any{"method": "GET", "endpoint": "/CMS/rest/facilityAccount"}, "requestFields": []any{map[string]any{"technicalName": "payState", "businessLabel": "وضعیت پرونده", "documentContract": map[string]any{"dataType": "integer", "requiredKnown": true, "required": false}}}, "responseFields": []any{map[string]any{"technicalName": "accountNumber", "businessLabel": "شماره پرونده تسهیلاتی"}}}
	a := map[string]any{"services": []any{svc}, "uiFields": []any{map[string]any{"serviceRef": "SRV-101", "technicalName": "payState", "businessLabel": "وضعیت پرداخت", "evidence": "UI_IMAGE"}}, "enums": []any{map[string]any{"name": "facilityAccountPayState", "fieldRefs": []any{"payState"}, "values": []any{map[string]any{"value": "NotPaid(1)", "description": "تسویه نشده"}}}}}
	if got := docUIName(a, svc, anyMap(asSlice(svc["requestFields"])[0])); got != "وضعیت پرداخت" {
		t.Fatalf("UI label must win: %q", got)
	}
	r := docInputRows(a, svc)
	if len(r) != 1 || len(r[0]) != 7 || !strings.Contains(r[0][4], "facilityAccountPayState") {
		t.Fatalf("incorrect input table: %#v", r)
	}
	if len(docOutputRows(a, svc)[0]) != 5 {
		t.Fatal("output must have five columns")
	}
	ht := stripFixtureInlineStyles(confluenceServiceHTML(a, svc, ""))
	idx := -1
	for _, sec := range confluenceSectionOrder {
		p := strings.Index(ht, "<h2>"+sec+"</h2>")
		if p < 0 || p <= idx {
			t.Fatalf("missing or disordered section: %s", sec)
		}
		idx = p
	}
	if strings.Contains(strings.ToLower(ht), "unknown") || strings.Contains(ht, "SRV-001") {
		t.Fatal("phantom description or service ID")
	}
	if strings.Count(ht, "<h2>") != len(confluenceSectionOrder) {
		t.Errorf("unexpected added/omitted section")
	}
	if !strings.Contains(ht, "وضعیت پرداخت") {
		t.Fatal("persian form label omitted")
	}
}
func TestConfluenceUnknownUIEvidenceCannotOverride(t *testing.T) {
	s := map[string]any{"serviceId": "SRV-1"}
	f := map[string]any{"technicalName": "customerNumber", "businessLabel": "شماره مشتری"}
	a := map[string]any{"uiFields": []any{map[string]any{"technicalName": "customerNumber", "businessLabel": "عدد مشتری"}}}
	if got := docUIName(a, s, f); got != "شماره مشتری" {
		t.Fatalf("unproven label must not override: %s", got)
	}
}
func TestConfluenceSourceDOCXSample(t *testing.T) {
	dir := os.Getenv("PAA_CONFLUENCE_SAMPLE_DIR")
	if dir == "" {
		t.Skip("sample rendering is opt-in")
	}
	src := "/mnt/data/CCMS-ManageFacilityAccounts.14050726 (1).docx"
	services, _, err := inspectSourceDOCX(src)
	if err != nil {
		t.Fatal(err)
	}
	if len(services) < 10 {
		t.Fatalf("Word source service detection regressed: %d", len(services))
	}
	var candidate *sourceService
	for i := range services {
		if strings.Contains(services[i].Path, "facilityAccount") && !strings.Contains(services[i].Path, "{") && services[i].Method == "GET" {
			candidate = &services[i]
			break
		}
	}
	if candidate == nil {
		t.Fatal("search service was not extracted")
	}
	srcFields := func(fs []sourceField) []any {
		a := []any{}
		for _, x := range fs {
			a = append(a, map[string]any{"technicalName": x.Name, "businessLabel": x.Label, "documentContract": map[string]any{"sourceType": x.Type, "description": x.Description, "requiredKnown": x.RequiredKnown, "required": x.Required}})
		}
		return a
	}
	svc := map[string]any{"businessName": candidate.Name, "serviceId": "SOURCE-PREVIEW", "purpose": "درخواست جست‌وجوی پرونده تسهیلاتی طبق متن مستند مبدأ", "effectiveContract": map[string]any{"method": candidate.Method, "endpoint": "/CMS/rest/" + candidate.Path}, "requestFields": srcFields(candidate.Input), "responseFields": srcFields(candidate.Output)}
	a := map[string]any{"services": []any{svc}, "documentTitle": "مدیریت پرونده تسهیلاتی"}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "confluence_sample.html"), []byte(confluenceServiceHTML(a, svc, dir)), 0644); err != nil {
		t.Fatal(err)
	}
	if err := writeDOCXService(filepath.Join(dir, "confluence_sample.docx"), a, svc, dir); err != nil {
		t.Fatal(err)
	}
	if err := writeConfluenceQualityReport(a, dir); err != nil {
		t.Fatal(err)
	}
	t.Logf("sample contains %d request and %d response fields", len(candidate.Input), len(candidate.Output))
}
