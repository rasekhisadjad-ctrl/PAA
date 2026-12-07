package main

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAssistantPinnedSwaggerAndEnumRepair(t *testing.T) {
	path := os.Getenv("PAA_ENUM_VERIFY_DOCX")
	if path == "" {
		t.Skip("original input verified separately")
	}
	s, a, token := v190Fixture(t)
	u, _ := s.authenticateWorkspaceToken(token, false)
	sw := filepath.Join(t.TempDir(), "swagger.json")
	src := `{"openapi":"3.0.3","info":{"title":"Fixture","version":"1"},"paths":{"/api/v1/attorney-deposit-plan/banker/create":{"post":{"requestBody":{"content":{"application/json":{"schema":{"type":"object","properties":{"noticeType":{"type":"integer","enum":[1,2]}}}}}},"responses":{"200":{"description":"OK"}}}}}}`
	if err := os.WriteFile(sw, []byte(src), 0600); err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	run := &s.state.Runs[0]
	run.BusinessID, run.APIDocSourceID, run.SwaggerVersionID = 5, 6, 7
	run.DocumentationDir = t.TempDir()
	run.Analysis["services"] = []any{map[string]any{"serviceId": "SRV-001", "businessName": "ثبت طرح جدید", "effectiveContract": map[string]any{"method": "POST", "endpoint": "/api/v1/attorney-deposit-plan/banker/create"}}}
	s.state.Sources = []BusinessSource{{ID: 6, BusinessID: 5, Path: path, SourceType: "API_DOC"}}
	s.state.Swagger = []SwaggerVersion{{ID: 7, TeamID: 10, Path: sw}, {ID: 8, TeamID: 10, IsCurrent: true}}
	s.mu.Unlock()
	if got := a.assistantPinnedSwagger(u, "11"); !strings.Contains(got, "noticeType: [1 2]") {
		t.Fatal(got)
	}
	if got := a.assistantPinnedSwagger(u, "12"); got != "" {
		t.Fatal("leaked across workspace", got)
	}
	h, err := a.assistantHub()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(h.db.close)
	c := &assistantConversation{ID: assistantID(), Owner: u.ID, Mode: u.WorkspaceMode}
	j := &assistantJob{convo: c, user: *u, token: token}
	answer, err := a.assistantEnumRepair(j, "11")
	if err != nil || len(c.Proposals) != 1 || !strings.Contains(answer, "8 Enum") {
		t.Fatalf("%s %v", answer, err)
	}
	if len(asSlice(run.Analysis["enums"])) != 0 {
		t.Fatal("applied before approval")
	}
	if _, err := a.assistantReadResource(u, "analysis", "11"); err != nil {
		t.Fatal(err)
	}
	if assistantFingerprint(run.Analysis) != c.Proposals[0].Base {
		t.Fatal("reading the analysis after proposing a change modified the proposal base")
	}
	if err = h.saveConversation(c); err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest("POST", "/api/assistant/conversations/"+c.ID+"/apply", strings.NewReader(`{"id":"`+c.Proposals[0].ID+`"}`))
	request.Header.Set("Authorization", "Bearer "+token)
	response := httptest.NewRecorder()
	a.routes().ServeHTTP(response, request)
	if response.Code != 200 || len(asSlice(run.Analysis["enums"])) != 8 {
		t.Fatalf("%d: %s", response.Code, response.Body.String())
	}
	if stats, err := os.ReadDir(run.DocumentationDir); err != nil || len(stats) == 0 {
		t.Fatal("missing rebuilt documents", err)
	}
}
