package main

import (
	"os"
	"strings"
	"testing"
)

func TestBillsStructuredScope(t *testing.T) {
	path := os.Getenv("PAA_BILLS_VERIFY_DOCX")
	if path == "" {
		t.Skip("sample DOCX not supplied")
	}
	ops, err := inspectLabeledDOCXOperations(path)
	if err != nil {
		t.Fatal(err)
	}
	key := documentSectionKey("مدیریت قبوض", ops)
	selected := documentSectionOperations(ops, key)
	if len(selected) != 6 || len(ops) <= len(selected) {
		t.Fatalf("section catalog %q: %d/%d %+v", key, len(selected), len(ops), ops)
	}
	eps := sourceServicesToEndpoints(selected)
	var params []map[string]any
	for _, name := range []string{"page", "size"} {
		params = append(params, map[string]any{"technicalName": name, "effectiveContract": map[string]any{"dataType": "integer", "required": false}})
	}
	sw := SwaggerSnapshot{Endpoints: []Endpoint{{Method: "GET", Path: "/v1/offline-direct-pay-bills", Request: params}, {Method: "GET", Path: "/v1/enums/offline-payment-draft-states"}}}
	services, conflicts := reconcileServices(eps, sw)
	a := map[string]any{"services": services, "conflicts": conflicts}
	attachSourceEvidence(a, selected, 1)
	annotateOutputEvidence(a, strings.Join(labeledOperationProse(selected), "\n"), path)
	applyAnalysisPagination(a)
	attachLabeledOperationDetails(a, selected)
	applyScopedEnumEvidence(a, sw)
	a["analysisSummary"] = summaryFromAnalysis(a)
	out := buildFullReportHTML(a)
	for _, required := range []string{"سرویس جست و جو", "سرویس جست و جوی شعبه", "سرویس ثبت جدید", "سرویس تایید رکورد به صورت تکی", "سرویس پرداخت مجدد", "سرویس تایید رکورد به صورت گروهی", "PageNumber", "PageSize", "شناسه شعبه", "در انتظار تایید", "خطا در پرداخت", ">عملیات<", "offline-payment-draft-states", "GET /v1/enums/offline-payment-draft-states", "فراخوانی میشود"} {
		if !strings.Contains(out, required) {
			t.Errorf("expected %q", required)
		}
	}
	for _, forbidden := range []string{"پرداخت مستقیم آفلاین", "دانلود فایل موفق", "process-types", "ویرایش شعبه", "<bdi>page</bdi>", "<bdi>size</bdi>"} {
		if strings.Contains(out, forbidden) {
			t.Errorf("unexpected %q", forbidden)
		}
	}
	for _, row := range docInputRows(a, anyMap(asSlice(a["services"])[0])) {
		if row[2] == "pageNumber" || row[2] == "pageSize" {
			if row[3] != "اجباری" || !strings.Contains(row[6], "در Swagger اختیاری است") {
				t.Errorf("sample Word required conflict: %v", row)
			}
		}
	}

	if len(asSlice(a["services"])) != 6 {
		t.Fatal("lookup endpoint leaked into business services")
	}
}
