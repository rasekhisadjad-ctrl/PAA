package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSourceReviewDecision(t *testing.T) {
	field := map[string]any{"technicalName": "amount", "effectiveContract": map[string]any{"dataType": "number", "required": false}, "documentContract": map[string]any{"dataType": "string", "requiredKnown": true, "required": true}}
	extra := map[string]any{"technicalName": "branchId", "evidenceSource": "API_DOC_ONLY", "documentContract": map[string]any{"dataType": "integer", "requiredKnown": true, "required": false}}
	svc := map[string]any{"serviceId": "S1", "effectiveContract": map[string]any{"method": "GET", "endpoint": "/card/list"}, "requestFields": []any{field, extra}}
	c := map[string]any{"conflictId": "C1", "category": "FIELD_TYPE", "targetRef": "S1.amount", "fieldSide": "requestFields", "swaggerValue": "number", "apiDocValue": "string"}
	n := map[string]any{"conflictId": "C2", "category": "FIELDS_NOT_VERIFIED_IN_SWAGGER", "targetRef": "S1", "fieldSide": "requestFields", "swaggerValue": "NOT_SPECIFIED", "apiDocValue": "branchId"}
	model := map[string]any{"services": []any{svc}, "conflicts": []any{c, n}}
	if err := applySourceReview(model, "C1", "USE_API_DOC", ""); err != nil {
		t.Fatal(err)
	}
	if got := docFieldType(field); got != "string" {
		t.Fatal(got)
	}
	if pstr(c, "swaggerValue") != "number" {
		t.Fatal("evidence overwritten")
	}
	if err := applySourceReview(model, "C2", "USE_SWAGGER", ""); err != nil {
		t.Fatal(err)
	}
	if len(asSlice(svc["requestFields"])) != 1 {
		t.Fatal("Swagger-only selection kept undocumented field")
	}
	if err := applySourceReview(model, "missing", "USE_API_DOC", ""); err == nil {
		t.Fatal("missing conflict accepted")
	}
}

func TestReviewDocumentationPresentation(t *testing.T) {
	branch := map[string]any{"serviceId": "branch", "businessName": "سرویس فهرست شعبه‌ها", "effectiveContract": map[string]any{"method": "GET", "endpoint": "/card/branches"}}
	branchField := map[string]any{"technicalName": "branchId", "documentContract": map[string]any{"description": "نمایش در خروجی"}}
	svc := map[string]any{"serviceId": "main", "businessName": "درخواست‌های کارت", "effectiveContract": map[string]any{"method": "GET", "endpoint": "/card/change-password-request/unprocessed"}, "requestFields": []any{
		map[string]any{"technicalName": "page"}, map[string]any{"technicalName": "maxRow"}, map[string]any{"technicalName": "maxResult"}, branchField,
	}}
	model := map[string]any{"services": []any{svc, branch}, "dependencies": []any{map[string]any{"type": "LOOKUP_VALUES", "from": map[string]any{"serviceRef": "branch"}, "to": map[string]any{"serviceRef": "main", "fieldRef": "branchId"}}}}
	rendered := confluenceServiceHTML(model, svc, "")
	docx := confluenceDOCXBody(model, svc)
	if !strings.Contains(docx, "HYPERLINK") || !strings.Contains(docx, "سرویس فهرست شعبه‌ها") {
		t.Fatal("Word branch hyperlink missing")
	}
	ambiguity := renderAmbiguityReport(ambiguityReportData{swagger: "fixture.json", apiDoc: "fixture.docx", model: map[string]any{"conflicts": []any{map[string]any{
		"category": "FIELD_TYPE", "targetRef": "S1.amount", "swaggerValue": "number", "apiDocValue": "string",
	}}}}, "system", swaggerTargets{})
	if !strings.Contains(ambiguity, `<th scope="col">ردیف</th>`) || !strings.Contains(ambiguity, `<tr><td>1</td>`) {
		t.Fatal("numbered ambiguities missing")
	}

	for _, expect := range []string{"/card/change-password-request/unprocessed", "pageNumber", "pageSize", "نمایش در رابط کاربری", `href="02-service.html"`, "سرویس فهرست شعبه‌ها"} {
		if !strings.Contains(rendered, expect) {
			t.Errorf("missing %q", expect)
		}
	}
	if !strings.Contains(rendered, ">maxResult<") {
		t.Fatal("separate result limit was dropped")
	}
	if strings.Contains(rendered, "نمایش در خروجی") || strings.Contains(rendered, ">maxRow<") {
		t.Fatal("legacy request field presentation remains")
	}
}

func TestSourceReviewBulkRouteIsAtomicAndRegenerates(t *testing.T) {
	store, app, token := v190Fixture(t)
	run := &store.state.Runs[0]
	run.Status = "NEEDS_REVIEW"
	run.DocumentationDir = t.TempDir()
	run.Analysis = map[string]any{"services": []any{map[string]any{"serviceId": "S1", "businessName": "Fixture", "sourceEndpoint": "/card/original", "sourceMethod": "GET",
		"effectiveContract": map[string]any{"endpoint": "/card/original", "method": "GET"},
	}}, "conflicts": []any{
		map[string]any{"conflictId": "endpoint", "category": "ENDPOINT", "targetRef": "S1", "swaggerValue": "/card/original", "apiDocValue": "/card/final"},
		map[string]any{"conflictId": "method", "category": "HTTP_METHOD", "targetRef": "S1", "swaggerValue": "GET", "apiDocValue": "POST"},
	}}
	store.state.Reviews = []ReviewDecision{{ID: 31, RunID: run.ID, Category: "CONTRACT", DecisionKey: "endpoint", Status: "OPEN"}, {ID: 32, RunID: run.ID, Category: "CONTRACT", DecisionKey: "method", Status: "OPEN"}}
	call := func(route, payload string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, route, strings.NewReader(payload))
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		app.routes().ServeHTTP(w, req)
		return w
	}
	w := call("/api/analysis/11/review/bulk", `{"selected_option":"USE_API_DOC","review_ids":[31,99]}`)
	if w.Code != 409 || store.state.Reviews[0].Status != "OPEN" {
		t.Fatalf("partial write: %d %s", w.Code, w.Body)
	}
	w = call("/api/analysis/11/review/bulk", `{"selected_option":"USE_API_DOC","review_ids":[31,32]}`)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"documentsUpdated":true`) {
		t.Fatalf("could not apply both choices: %d %s", w.Code, w.Body)
	}
	raw, err := os.ReadFile(filepath.Join(run.DocumentationDir, "01-service.html"))
	if err != nil || !strings.Contains(string(raw), "/card/final") || !strings.Contains(string(raw), ">POST</span>") {
		t.Fatalf("published document not updated: %v", err)
	}
}
