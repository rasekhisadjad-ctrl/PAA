package main

import (
	"bytes"
	"mime/multipart"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSwaggerCompareMixed(t *testing.T) {
	st, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	old := `{"openapi":"3.0.3","paths":{"/base":{"get":{"responses":{"200":{"description":"OK"}}}}}}`
	next := `{"swagger":"2.0","paths":{"/next":{"get":{"responses":{"200":{"description":"OK"}}}}}}`
	path := filepath.Join(st.DataDir(), "comparison.json")
	if err := os.WriteFile(path, []byte(old), 0600); err != nil {
		t.Fatal(err)
	}
	st.state.Teams = append(st.state.Teams, Team{ID: 91, Name: "Test"})
	st.state.Swagger = append(st.state.Swagger, SwaggerVersion{ID: 92, TeamID: 91, VersionNo: 1, Path: path, Filename: "old.json"})
	app := &App{store: st}
	request := func(query, filename string, user *User) *httptest.ResponseRecorder {
		t.Helper()
		var body bytes.Buffer
		form := multipart.NewWriter(&body)
		_ = form.WriteField("baseVersion", "92")
		part, err := form.CreateFormFile("nextFile", filename)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = part.Write([]byte(next))
		_ = form.Close()
		r := httptest.NewRequest("POST", "/api/swagger-compare"+query, &body)
		r.Header.Set("Content-Type", form.FormDataContentType())
		w := httptest.NewRecorder()
		app.handleSwaggerCompare(w, r, user)
		return w
	}
	user := &User{ID: 1, Role: "ADMIN"}
	for _, trial := range []struct {
		query, filename string
		user            *User
		code            int
		fragment        string
	}{
		{"", "next.json", user, 200, `"type":"progress"`},
		{"?format=html&exportStyle=dotin", "next.json", user, 200, "#006839"},
		{"?format=summary", "next.json", user, 400, "فرمت خروجی"},
		{"", "next.txt", user, 400, "JSON"},
		{"", "next.json", &User{ID: 1, Role: "ADMIN", WorkspaceMode: "team", WorkspaceTeamID: 93}, 400, "تیم"},
	} {
		w := request(trial.query, trial.filename, trial.user)
		if w.Code != trial.code || !strings.Contains(w.Body.String(), trial.fragment) {
			t.Fatalf("%s %d: %.300s", trial.filename, w.Code, w.Body.String())
		}
	}
	stream := request("", "next.json", user).Body.String()
	if !strings.Contains(stream, `"type":"result"`) || !strings.Contains(stream, `"changeCount":2`) ||
		strings.Contains(stream, `"kindLabel"`) || strings.Contains(stream, `"unmatchedBase"`) {
		t.Fatalf("comparison stream must contain progress and counts only: %s", stream)
	}
}

func TestSwaggerCompareReleaseDocuments(t *testing.T) {
	model := map[string]any{"conflicts": []any{
		map[string]any{"category": "SWAGGER_RESPONSE_EXAMPLE_ONLY", "conflictId": "obsolete"},
		map[string]any{"category": "FIELD_TYPE", "conflictId": "actual"},
	}}
	if len(visibleAnalysisConflicts(model)) != 1 || !hiddenExampleReview(ReviewDecision{DecisionKey: "obsolete"}, hiddenExampleConflictIDs(model)) {
		t.Fatal("wrong visibility")
	}
	if got := fieldNoteLines("بدون اعتبارسنجی؛ مقدار بدنه اثر ندارد؛ مقدار باید مثبت باشد."); len(got) != 1 || got[0] != "مقدار باید مثبت باشد." {
		t.Fatalf("field notes %v", got)
	}
	if got := styleConfluenceService("<html><head></head><body></body></html>", swaggerTargets{}, "system"); !strings.Contains(got, "paa-system-service") {
		t.Fatal("system theme missing")
	}
	if got := imageEvidenceOwner("ویرایش حساب مشتری", []any{map[string]any{"serviceId": "A", "businessName": "ویرایش حساب مشتری"}, map[string]any{"serviceId": "B", "businessName": "ثبت حساب مشتری"}}); got != "A" {
		t.Fatalf("owner %q", got)
	}
}

func TestSwaggerCompareV2BodyAndManualMapping(t *testing.T) {
	const old = `{"swagger":"2.0","paths":{"/old":{"post":{"parameters":[{"in":"body","name":"data","required":true,"schema":{"type":"object","properties":{"amount":{"type":"string"}}}}],"responses":{"200":{"description":"ok","schema":{"type":"object"}}}}}}}`
	const next = `{"openapi":"3.0.3","paths":{"/new":{"post":{"requestBody":{"required":true,"content":{"application/json":{"schema":{"type":"object","properties":{"amount":{"type":"integer"}}}}}},"responses":{"200":{"description":"ok","content":{"application/json":{"schema":{"type":"object"}}}}}}}}}`
	base, err := decodeCompareSwagger(strings.NewReader(old))
	if err != nil {
		t.Fatal(err)
	}
	after, err := decodeCompareSwagger(strings.NewReader(next))
	if err != nil {
		t.Fatal(err)
	}
	oldOps, newOps := swaggerOperationMap(base.doc), swaggerOperationMap(after.doc)
	pairs, err := swaggerComparisonPairs(oldOps, newOps, []swaggerManualMapping{{Base: "POST /old", Next: "POST /new"}})
	if err != nil || len(pairs) != 1 {
		t.Fatalf("%v %v", pairs, err)
	}
	rows, _ := compareSwaggerRows(base, after, pairs[0], oldOps[pairs[0].base], newOps[pairs[0].next])
	for _, row := range rows {
		if row.FieldName == "amount" && row.Kind == "FIELD_CHANGED" && strings.Contains(row.Before, "string") && strings.Contains(row.After, "integer") {
			return
		}
	}
	t.Fatalf("no field-level comparison: %v", rows)
}
