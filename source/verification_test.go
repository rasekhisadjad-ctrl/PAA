package main

import (
	"archive/zip"
	"bytes"
	"io"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestVerificationDocuments(t *testing.T) {
	a := map[string]any{
		"services": []any{
			map[string]any{"serviceId": "A", "businessName": "First", "effectiveContract": map[string]any{"method": "POST", "endpoint": "/one"}, "requestFields": []any{map[string]any{"technicalName": "kind", "required": true, "type": "integer"}}},
			map[string]any{"serviceId": "B", "businessName": "Second", "effectiveContract": map[string]any{"method": "GET", "endpoint": "/two"}},
		},
		"businessRules": []any{
			map[string]any{"ruleId": "R1", "statement": "Only active records", "condition": "Record is active", "outcome": "Allow update", "serviceRefs": []any{"A"}},
			map[string]any{"ruleId": "R2", "statement": "Incomplete rule", "serviceRefs": []any{"B"}},
		},
		"conflicts": []any{map[string]any{"targetRef": "A", "category": "Recorded mismatch", "apiDocValue": "old", "swaggerValue": "new"}},
	}
	for _, kind := range []string{"plan", "scenarios", "acceptance", "rtm", "impact", "decision"} {
		d := newVerificationDocument(a, []int{0}, kind, "", true)
		h := d.html("dotin", false, 0, 0)
		if !strings.Contains(h, "First") || strings.Contains(h, "Second") {
			t.Fatalf("incorrect scope for %s", kind)
		}
		if kind == "rtm" && (!strings.Contains(h, "href=\"#req-") || !strings.Contains(h, "Return to matrix")) {
			t.Fatal("missing RTM links")
		}
		if kind == "decision" && !strings.Contains(h, "Allow update") {
			t.Fatal("missing explicit result")
		}
		if kind == "impact" && !strings.Contains(h, "Recorded mismatch") {
			t.Fatal("missing explicit conflict")
		}
	}
	all := newVerificationDocument(a, []int{0, 1}, "rtm", "uncovered", true)
	if !strings.Contains(all.html("system", false, 0, 0), "Incomplete rule") {
		t.Fatal("uncovered requirement missing")
	}
}
func TestVerificationFormats(t *testing.T) {
	d := verificationDocument{title: "Trace", en: true, head: []string{"Requirement"}, rows: [][]verificationCell{{{text: "R1", link: "req-1"}}}, notes: []verificationSection{{id: "req-1", title: "R1", detail: "Evidence", back: "row-1"}}}
	if !strings.Contains(d.markdown(), "[R1](#req-1)") {
		t.Fatal("Markdown link missing")
	}
	data, err := d.word("system")
	if err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	f, err := z.Open("word/document.xml")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	xml, _ := io.ReadAll(f)
	if !strings.Contains(string(xml), `w:anchor="req_1"`) || !strings.Contains(string(xml), `w:name="req_1"`) {
		t.Fatal("Word internal target missing")
	}
}

func TestVerificationSavedAnalysisEndpoint(t *testing.T) {
	a := testApp(t, false)
	usr := &User{ID: 91, Role: "ADMIN", WorkspaceMode: "personal"}
	a.store.state.Runs = append(a.store.state.Runs, AnalysisRun{ID: 40, TeamID: 3, UserID: 91, CreatedAt: "2026-10-15", Status: "COMPLETED", Analysis: map[string]any{
		"documentTitle": "Archived input snapshot",
		"services":      []any{map[string]any{"serviceId": "A", "businessName": "Recorded service"}},
		"businessRules": []any{map[string]any{"statement": "Saved business rule", "condition": "Flag is active", "outcome": "Allow", "serviceRefs": []any{"A"}}},
	}})
	call := func(q string, u *User) *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", "/test-documents?layout=structured&kind=rtm&service=all&lang=en&"+q, nil)
		req.SetPathValue("id", "40")
		res := httptest.NewRecorder()
		a.handleTestDocuments(res, req, u)
		return res
	}
	if got := call("format=html&preview=1", usr); got.Code != 200 || !strings.Contains(got.Body.String(), "Saved business rule") || got.Header().Get("Content-Disposition") != "" {
		t.Fatalf("invalid saved analysis preview: %d", got.Code)
	}
	if got := call("format=docx", usr); got.Code != 200 || !bytes.HasPrefix(got.Body.Bytes(), []byte("PK")) {
		t.Fatal("Word download missing")
	}
	if got := call("format=html", &User{ID: 92, Role: "ADMIN", WorkspaceMode: "personal"}); got.Code != 404 {
		t.Fatal("unauthorized test artifact")
	}
}
