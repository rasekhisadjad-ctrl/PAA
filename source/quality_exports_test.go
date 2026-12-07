package main

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSwaggerEnumPresentationDelta(t *testing.T) {
	before := `{"type":"integer","required":false,"enum":["unchanged-A","unchanged-B","removed"]}`
	after := `{"type":"integer","required":false,"enum":["unchanged-A","unchanged-B","added"]}`
	left, right := swaggerSignatureDelta(before, after)
	if strings.Contains(left+right, "unchanged") || !strings.Contains(left, "• removed") || !strings.Contains(right, "• added") {
		t.Fatalf("unhelpful delta: %q / %q", left, right)
	}
	row := presentSwaggerChange(SwaggerMonitorFieldChange{Before: before, After: after, Kind: "FIELD_CHANGED"})
	if row.Before != before || row.After != after {
		t.Fatal("raw diff evidence was lost")
	}
}

func TestQualityDocumentScopeAndEvidence(t *testing.T) {
	a := testApp(t, false)
	usr := &User{ID: 91, Role: "ADMIN", WorkspaceMode: "personal"}
	a.store.state.Runs = append(a.store.state.Runs, AnalysisRun{ID: 40, TeamID: 3, UserID: 91, Status: "COMPLETED", Analysis: map[string]any{
		"documentTitle": "Application",
		"services": []any{
			map[string]any{"businessName": "SERVICE-A", "serviceId": "A", "effectiveContract": map[string]any{"method": "POST", "endpoint": "/one"}, "requestFields": []any{map[string]any{"technicalName": "kind", "required": true, "type": "integer", "minimum": 1, "enumValues": []any{"ACTIVE", "INACTIVE"}}}},
			map[string]any{"businessName": "SERVICE-B", "serviceId": "B", "effectiveContract": map[string]any{"method": "GET", "endpoint": "/two"}},
		},
		"businessRules": []any{map[string]any{"name": "Eligibility", "statement": "Only active records are accepted", "serviceRefs": []any{"A"}}},
	}})
	call := func(query string, u *User) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "/test-documents?"+query, nil)
		r.SetPathValue("id", "40")
		w := httptest.NewRecorder()
		a.handleTestDocuments(w, r, u)
		return w
	}
	response := call("kind=acceptance&format=md&service=1&lang=en", usr)
	body := response.Body.String()
	if response.Code != 200 || strings.Contains(body, "SERVICE-B") {
		t.Fatalf("invalid scope %d: %s", response.Code, body)
	}
	for _, want := range []string{"Given", "When", "Then", "Missing required input", "Allowed values", "Boundary test", "Eligibility", "/one"} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %s", want)
		}
	}
	response = call("kind=plan&format=html&service=all&lang=en&exportStyle=dotin", usr)
	if response.Code != 200 || !strings.Contains(response.Body.String(), "SERVICE-B") || !strings.Contains(response.Body.String(), "Exit criteria") {
		t.Fatalf("incomplete test plan")
	}
	response = call("kind=scenarios&format=md&service=all", usr)
	if response.Code != 200 || !strings.Contains(response.Body.String(), "SERVICE-A") || !strings.Contains(response.Body.String(), "SERVICE-B") {
		t.Fatal("saved analysis did not provide test scenario output for all services")
	}
	if got := call("kind=scenarios&format=md&service=all", &User{ID: 92, Role: "ADMIN", WorkspaceMode: "personal"}).Code; got != 404 {
		t.Fatalf("unauthorized result %d", got)
	}
	if got := call("kind=scenarios&format=md&service=0", usr).Code; got != 400 {
		t.Fatalf("invalid service accepted %d", got)
	}
}
