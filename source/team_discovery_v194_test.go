package main

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func teamPDFTestRequest(t *testing.T, uri string) *http.Request {
	t.Helper()
	pdf, err := os.ReadFile(filepath.Join("testdata", "swagger-routes-generated.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	var data bytes.Buffer
	mw := multipart.NewWriter(&data)
	p, err := mw.CreateFormFile("files", "facility-operations.pdf")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = p.Write(pdf); err != nil {
		t.Fatal(err)
	}
	if err = mw.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("POST", uri, &data)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.SetPathValue("id", "42")
	return req
}
func TestV194TeamPDFPreviewApplyAndIdempotence(t *testing.T) {
	a := testApp(t, false)
	usr := &User{ID: 7, Role: "ADMIN", Active: true}
	a.store.mu.Lock()
	a.store.state.Teams = []Team{{ID: 42, Name: "T"}}
	a.store.state.Members = []TeamMember{{ID: 8, TeamID: 42, UserID: 7, Role: "OWNER"}}
	a.store.state.Users = []User{*usr}
	a.store.state.NextID = 100
	a.store.mu.Unlock()
	r := teamPDFTestRequest(t, "/api/teams/42/discover-businesses")
	w := httptest.NewRecorder()
	a.handleTeamAPIDocPreview(w, r, usr)
	if w.Code != 200 {
		t.Fatalf("pdf preview status %d: %s", w.Code, w.Body.String())
	}
	var preview struct {
		Nodes []map[string]any `json:"nodes"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &preview); err != nil || len(preview.Nodes) != 1 {
		t.Fatalf("bad preview: %s %v", w.Body.String(), err)
	}
	if preview.Nodes[0]["name"] != "facility-operations" {
		t.Fatalf("wrong business title: %v", preview.Nodes[0])
	}
	w = httptest.NewRecorder()
	a.handleTeamAPIDocApply(w, teamPDFTestRequest(t, "/api/teams/42/apply-discovery"), usr)
	if w.Code != 200 {
		t.Fatalf("apply status %d: %s", w.Code, w.Body.String())
	}
	a.store.mu.RLock()
	if len(a.store.state.Businesses) != 1 || len(a.store.state.Sources) != 1 {
		a.store.mu.RUnlock()
		t.Fatal("business and PDF source not registered")
	}
	src := a.store.state.Sources[0]
	a.store.mu.RUnlock()
	if src.SourceType != "API_DOC" || !src.IsCurrent {
		t.Fatalf("not active API Doc: %+v", src)
	}
	if _, err := os.Stat(src.Path); err != nil {
		t.Fatal("saved PDF missing", err)
	}
	w = httptest.NewRecorder()
	a.handleTeamAPIDocApply(w, teamPDFTestRequest(t, "/api/teams/42/apply-discovery"), usr)
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	a.store.mu.RLock()
	nB, nS := len(a.store.state.Businesses), len(a.store.state.Sources)
	a.store.mu.RUnlock()
	if nB != 1 || nS != 1 {
		t.Fatalf("duplicate entities %d/%d", nB, nS)
	}
	denied := httptest.NewRecorder()
	a.handleTeamAPIDocPreview(denied, teamPDFTestRequest(t, "/api/teams/42/discover-businesses"), &User{ID: 99, Role: "VIEWER"})
	if denied.Code != 403 {
		t.Fatalf("team access not enforced: %d", denied.Code)
	}
}
