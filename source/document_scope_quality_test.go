package main

import (
	"archive/zip"
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
)

func TestPublishedRequestScope(t *testing.T) {
	svc := map[string]any{"serviceId": "S1", "sourceMethod": "PATCH", "sourceEndpoint": "/CMS/rest/card/{id}", "requestFields": []any{
		map[string]any{"technicalName": "address"},
		map[string]any{"technicalName": "wrapper.balance"},
		map[string]any{"technicalName": "record.id", "requestBehavior": map[string]any{"parameterLocation": "PATH"}},
		map[string]any{"technicalName": "added", "sourceValidationStatus": "USER_CONFIRMED_API_DOC"},
	}}
	a := map[string]any{"services": []any{svc}}
	reconcileDocumentRequests(a, []sourceService{{Path: "/card/{id}", Method: "PATCH", Input: []sourceField{{Name: "id"}, {Name: "address"}}}})
	out := documentedInputFields(svc)
	if len(out) != 3 || pstr(anyMap(out[0]), "technicalName") != "record.id" || pstr(anyMap(out[1]), "technicalName") != "address" || len(asSlice(svc["requestFields"])) != 4 {
		t.Fatalf("scope reconciliation failed: %+v", out)
	}
}

func TestCardAccountDocumentFixture(t *testing.T) {
	path := os.Getenv("PAA_REFERENCE_DOCX")
	if path == "" {
		t.Skip("external fixture unavailable")
	}
	ops, _, err := inspectSourceDOCX(path)
	if err != nil {
		t.Fatal(err)
	}
	var selected sourceService
	for _, op := range ops {
		if strings.Contains(op.Path, "cardAccountUpdate/advance") {
			selected = op
			break
		}
	}
	if len(selected.Input) != 10 {
		t.Fatalf("advance operation parsed %d inputs: %+v", len(selected.Input), selected)
	}
	svc := map[string]any{"serviceId": "S1", "sourceEndpoint": selected.Path, "sourceMethod": selected.Method, "businessName": selected.Name, "effectiveContract": map[string]any{"method": selected.Method, "endpoint": selected.Path}}
	a := map[string]any{"services": []any{svc}}
	attachSourceEvidence(a, []sourceService{selected}, 1)
	aSvc := anyMap(asSlice(a["services"])[0])
	aSvc["requestFields"] = append(asSlice(aSvc["requestFields"]), map[string]any{"technicalName": "appliedFeeInfo.feeDebtAmount"})
	reconcileDocumentRequests(a, []sourceService{selected})
	annotateOutputEvidence(a, "", path)
	applySourceTableRules(a, path)
	linkDOCXEnumFields(a)
	bindDocumentConfigs(a)
	if len(documentedInputFields(aSvc)) != 10 {
		t.Fatal("request scope drifted")
	}
	sourceHTML := confluenceServiceHTML(a, aSvc, "")
	md := developerServiceMarkdown(a, aSvc, 1, 1)
	for _, item := range []string{"Enums.CardAccountFeePayType", "ShowSpecialAccountOption", "مقدار 4", "SpecialAccount"} {
		if !strings.Contains(sourceHTML, item) || !strings.Contains(md, item) {
			t.Errorf("missing %q", item)
		}
	}
	_, section, _ := strings.Cut(sourceHTML, `<table class="io-input"`)
	input, _, _ := strings.Cut(section, "</table>")
	_, section, _ = strings.Cut(md, "## 3. ورودی سرویس")
	mdInput, _, _ := strings.Cut(section, "## 4. خروجی سرویس")
	if !strings.Contains(sourceHTML, `<table class="enum-report"`) || input == "" || strings.Count(input, "<tr>") != 11 || strings.Contains(input, "appliedFeeInfo") || strings.Contains(mdInput, "appliedFeeInfo") || strings.Contains(md, "Monorepo") {
		t.Fatal("unscoped request fields or developer instructions published")
	}
}

func stripFixtureInlineStyles(s string) string {
	return regexp.MustCompile(` style="[^"]*"`).ReplaceAllString(s, "")
}

func TestLargeDocumentationArchive(t *testing.T) {
	store, app, token := v190Fixture(t)
	t.Setenv("PATH", "")
	for _, root := range []string{"PROGRAMFILES(X86)", "PROGRAMFILES", "LOCALAPPDATA"} {
		t.Setenv(root, "")
	}
	run := &store.state.Runs[0]
	run.DocumentationDir = t.TempDir()
	const count = 64
	var services []any
	for i := 1; i <= count; i++ {
		services = append(services, map[string]any{"serviceId": fmt.Sprint(i), "businessName": fmt.Sprintf("Service %d", i), "effectiveContract": map[string]any{"method": "GET", "endpoint": fmt.Sprintf("/quality/service%d", i), "operationId": fmt.Sprintf("operation%d", i)}})
	}
	run.Analysis = map[string]any{"services": services}
	if err := refreshOutputDocs(run.Analysis, run.DocumentationDir, run.ID); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/api/analysis/11/documents-zip?exportStyle=dotin&token="+token, nil)
	w := httptest.NewRecorder()
	app.routes().ServeHTTP(w, req)
	if w.Code != 200 || w.Header().Get("Content-Type") != "application/zip" || w.Header().Get("Content-Length") == "" {
		t.Fatalf("download failed: %d %v", w.Code, w.Header())
	}
	z, e := zip.NewReader(bytes.NewReader(w.Body.Bytes()), int64(w.Body.Len()))
	if e != nil {
		t.Fatal(e)
	}
	names := map[string]bool{}
	for _, f := range z.File {
		names[f.Name] = true
	}
	for i := 1; i <= count; i++ {
		for _, ext := range []string{"html", "docx", "md"} {
			if !names[fmt.Sprintf("operation%d.%s", i, ext)] {
				t.Fatalf("missing service %d %s", i, ext)
			}
		}
		if !names[fmt.Sprintf("%02d-service-PDF-STATUS.txt", i)] {
			t.Fatalf("missing PDF status for %d", i)
		}
	}
}

func TestSwaggerNamedEnumEvidence(t *testing.T) {
	root := map[string]any{"components": map[string]any{"schemas": map[string]any{"PaymentType": map[string]any{"type": "integer", "enum": []any{1, 2}}}}}
	schema := map[string]any{"properties": map[string]any{"kind": map[string]any{"$ref": "#/components/schemas/PaymentType"}}}
	fields := flattenSchemaFieldsComplete(schema, root, "BODY", true)
	if len(fields) != 1 {
		t.Fatal(fields)
	}
	f := fields[0]
	svc := map[string]any{"serviceId": "S1", "requestFields": []any{f}}
	a := map[string]any{"services": []any{svc}}
	mergeSwaggerDocumentEnums(a)
	if got := docFieldValues(a, svc, f); got != "Enums.PaymentType" {
		t.Fatal(got)
	}
	if rows := docEnumRows(a, svc); len(rows) != 2 || rows[0][3] != "1" || rows[1][3] != "2" {
		t.Fatalf("incorrect values: %v", rows)
	}
}
