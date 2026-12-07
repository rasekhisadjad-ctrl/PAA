package main

import (
	"encoding/csv"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSwaggerFieldPresentation(t *testing.T) {
	row := presentSwaggerChange(SwaggerMonitorFieldChange{Operation: "GET /items", Kind: "FIELD_CHANGED", Field: "response/200/*/*.ErrorList[].details[].accountTitle", Before: `{"type":"integer","format":"int32"}`, After: `{"type":"integer","format":"int64"}`})
	if row.Name != "accountTitle" || row.Side != "خروجی" || !strings.Contains(row.Current, "integer") || strings.Contains(row.Current, `{"type"`) {
		t.Fatalf("wrong display: %+v", row)
	}
}

func TestSwaggerTimeoutMessage(t *testing.T) {
	got := swaggerUserError(`Get "https://private.example/v3": http2: timeout awaiting response headers`, 0)
	if !strings.Contains(got, "مهلت") || strings.Contains(got, "private.example") {
		t.Fatal(got)
	}
}

func TestInvalidAggregateDoesNotMutateCandidate(t *testing.T) {
	candidate := map[string]any{"aggregateId": "AGG-1", "status": "CANDIDATE", "serviceRefs": []any{"SRV-1", "SRV-1"}}
	analysis := map[string]any{"services": []any{map[string]any{"serviceId": "SRV-1"}}, "aggregateCandidates": []any{candidate}}
	if applyAggregateApproval(analysis, 0, nil) == nil || pstr(candidate, "status") != "CANDIDATE" {
		t.Fatal("invalid approval changed candidate")
	}
}

func TestSwaggerFilteredExportsMatchPage(t *testing.T) {
	store, app, token := v190Fixture(t)
	store.state.SwaggerMonitorEvents = []SwaggerMonitorEvent{{ID: 150, TeamID: 10, Changes: []SwaggerMonitorFieldChange{
		{Operation: "GET /one", Kind: "FIELD_ADDED", Field: "request/query/accountTitle", FieldTitleFa: "عنوان حساب", After: `{"type":"string","required":true}`},
		{Operation: "GET /two", Kind: "FIELD_REMOVED", Field: "response/result"},
	}}}
	request := func(path string) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest("GET", path, nil)
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		app.routes().ServeHTTP(w, r)
		if w.Code != 200 {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body.String())
		}
		return w
	}
	base := "/api/swagger-monitor/events/150"
	filter := "operation=GET%20%2Fone"
	page := request(base + "/changes?" + filter)
	var response struct {
		Columns []map[string]string
		Rows    []swaggerDisplayRow
		Total   int
	}
	if err := json.Unmarshal(page.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.Total != 1 || len(response.Rows) != 1 || response.Rows[0].Name != "accountTitle" || len(response.Columns) != len(swaggerReportColumns) {
		t.Fatalf("%+v", response)
	}
	for _, format := range []string{"json", "csv", "md", "html"} {
		body := request(base + "/download?" + filter + "&format=" + format).Body.String()
		if strings.Contains(body, "GET /two") || !strings.Contains(body, "GET /one") || !strings.Contains(body, "عنوان حساب") {
			t.Fatalf("wrong %s export: %.1000s", format, body)
		}
		if format == "csv" {
			rows, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(body, "\ufeff"))).ReadAll()
			if err != nil || len(rows) != 2 || rows[0][3] != "نام فنی فیلد" || rows[1][3] != "accountTitle" || rows[0][7] != "بعد" || !strings.Contains(rows[1][7], "string\nالزامی") {
				t.Fatalf("misaligned CSV %v %v", rows, err)
			}
		}
	}
}

func TestSwaggerSignatureKeepsExactTypeAndRequirementOnOwnLine(t *testing.T) {
	for _, tc := range []struct{ raw, want string }{
		{`{"type":"string","format":"date-time","required":false}`, "نوع: string\nاختیاری\nقالب: date-time"},
		{`{"type":"integer","required":true}`, "نوع: integer\nالزامی"},
		{`{"type":"boolean"}`, "نوع: boolean"},
	} {
		if got := swaggerSignatureText(tc.raw); got != tc.want {
			t.Errorf("got %q, want %q", got, tc.want)
		}
	}
}

func TestSwaggerExportsUseReadableColumns(t *testing.T) {
	evt := SwaggerMonitorEvent{Changes: []SwaggerMonitorFieldChange{{
		Operation: "GET /api/v1/batch/batch-items", Field: "request/query/endDate",
		Kind: "FIELD_CHANGED", After: `{"type":"string","required":false}`,
	}}}
	html := string(swaggerReportHTML(evt))
	for _, want := range []string{`class="paa-sw-readable"`, "word-break: normal", "white-space: nowrap", "GET /api/v1/batch/batch-items"} {
		if !strings.Contains(html, want) {
			t.Errorf("HTML missing %q", want)
		}
	}
	md := string(swaggerReportMarkdown(evt))
	if !strings.Contains(md, "<code>GET /api/v1/batch/batch-items</code>") || !strings.Contains(md, "نوع: string<br>اختیاری") {
		t.Fatalf("Markdown changed endpoint or lost row breaks: %s", md)
	}
}
