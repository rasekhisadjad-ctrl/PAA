package main

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSwaggerBranchChangeViews(t *testing.T) {
	const body = "request/body/application/json."
	e := SwaggerMonitorEvent{Changes: []SwaggerMonitorFieldChange{
		{Operation: "PATCH /x", Kind: "FIELD_REMOVED", Field: body + "group.items[].id"},
		{Operation: "PATCH /x", Kind: "FIELD_REMOVED", Field: body + "group"},
		{Operation: "PATCH /x", Kind: "FIELD_REMOVED", Field: body + "group.items[]"},
		{Operation: "PATCH /x", Kind: "FIELD_REMOVED", Field: body + "group"},
		{Operation: "PATCH /x", Kind: "FIELD_REMOVED", Field: body + "groupId"},
		{Operation: "PATCH /x", Kind: "FIELD_REMOVED", Field: "response/200/application/json.group.id"},
		{Operation: "GET /x", Kind: "FIELD_REMOVED", Field: body + "group.items[].id"},
		{Operation: "PATCH /x", Kind: "FIELD_CHANGED", Field: body + "group.name"},
	}}
	e.indexChangeViews()
	if e.changeCount() != 5 || len(e.changeView(true).Changes) != 7 || len(e.Changes) != 8 {
		t.Fatalf("unexpected grouped/expanded/original: %d/%d/%d", e.changeCount(), len(e.changeView(true).Changes), len(e.Changes))
	}
}
func TestSwaggerBranchReportModes(t *testing.T) {
	s, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	e := SwaggerMonitorEvent{ID: 123, TeamID: 10, ComparisonLimited: true, Changes: []SwaggerMonitorFieldChange{
		{Operation: "PATCH /x", Kind: "FIELD_REMOVED", Field: "request/body/application/json.group"},
		{Operation: "PATCH /x", Kind: "FIELD_REMOVED", Field: "request/body/application/json.group.id"},
	}}
	s.state.Teams = []Team{{ID: 10, Name: "Test"}}
	s.state.SwaggerMonitorEvents = []SwaggerMonitorEvent{e}
	a := &App{store: s}
	u := &User{ID: 1, Role: "ADMIN"}
	for _, nested := range []bool{false, true} {
		query := ""
		count := 1
		if nested {
			query = "&includeNested=1"
			count = 2
		}
		for _, target := range []string{"summary", "changes", "export"} {
			r := httptest.NewRequest("GET", "/test?format=json"+query, nil)
			r.SetPathValue("id", "123")
			w := httptest.NewRecorder()
			switch target {
			case "summary":
				a.swaggerMonitorEventSummary(w, r, u)
			case "changes":
				a.swaggerMonitorEventChanges(w, r, u)
			case "export":
				a.swaggerMonitorDownloadReportV191(w, r, u)
			}
			data := w.Body.String()
			if w.Code != 200 {
				t.Fatalf("%s: %d %s", target, w.Code, data)
			}
			if target == "summary" && (!strings.Contains(data, fmt.Sprintf("\"totalChanges\":%d", count)) || !strings.Contains(data, "\"comparisonLimited\":true")) {
				t.Fatalf("summary: %s", data)
			}
			if target == "changes" && !strings.Contains(data, fmt.Sprintf("\"total\":%d", count)) {
				t.Fatalf("changes: %s", data)
			}
			if target == "export" && strings.Contains(data, "json.group.id") != nested {
				t.Fatalf("export: %s", data)
			}
		}
	}
}

func TestSwaggerWalkLimitStable(t *testing.T) {
	fields := map[string]any{}
	for i := 0; i < 8200; i++ {
		fields[fmt.Sprintf("field%05d", i)] = map[string]any{"type": "string"}
	}
	before := makeSwagger178(fields)
	after := makeSwagger178(map[string]any{"field00002": map[string]any{"type": "integer"}})
	op := swaggerOperationMap(before)["POST /check"]
	first := flattenSwaggerFields(before, op)
	for i := 0; i < 4; i++ {
		for key := range flattenSwaggerFields(before, op) {
			if _, ok := first[key]; !ok {
				t.Fatal("unstable truncated field", key)
			}
		}
	}
	var limited bool
	changes := diffSwaggerDocuments(after, before, &limited)
	if !limited {
		t.Fatal("comparison limit not reported")
	}
	found := false
	for _, ch := range changes {
		if strings.HasSuffix(ch.Field, "field00002") && ch.Kind == "FIELD_CHANGED" {
			found = true
		}
	}
	if !found {
		t.Fatal("known change disappeared")
	}
	unsupported := makeSwagger178(map[string]any{"zzzzBeyondLimit": map[string]any{"type": "string"}})
	for _, ch := range diffSwaggerDocuments(unsupported, before) {
		if strings.HasSuffix(ch.Field, "zzzzBeyondLimit") {
			t.Fatal("truncation was reported as a removal")
		}
	}
}
