package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSDDChatPublishesMatchingRevision(t *testing.T) {
	s, a, token := v190Fixture(t)
	u, _ := s.authenticateWorkspaceToken(token, false)
	h, _ := a.assistantHub()
	t.Cleanup(h.db.close)
	s.mu.Lock()
	r := s.runByIDLocked(11)
	r.Status = "COMPLETED"
	r.Analysis["services"] = []any{map[string]any{"serviceId": "S1", "effectiveContract": map[string]any{"method": "GET", "endpoint": "/items"}, "requestFields": []any{map[string]any{"technicalName": "status", "effectiveContract": map[string]any{"dataType": "string", "required": false}}}}}
	base := assistantFingerprint(r.Analysis)
	s.mu.Unlock()
	c := &assistantConversation{ID: assistantID(), Owner: u.ID, Mode: u.WorkspaceMode, Team: u.WorkspaceTeamID}
	j := &assistantJob{convo: c, user: *u, token: token}
	if _, e := a.assistantProposeEdit(j, 11, base, "/services/0/requestFields/0/effectiveContract/required", true, "required change"); e != nil {
		t.Fatal(e)
	}
	if _, e := a.assistantApply(u, c, c.Proposals[0].ID, token); e != nil {
		t.Fatal(e)
	}
	s.mu.RLock()
	current := *s.runByIDLocked(11)
	s.mu.RUnlock()
	raw, e := os.ReadFile(filepath.Join(current.DocumentationDir, "sdd", "specs", sddFeature(current), "contracts", "source-contracts.json"))
	if e != nil || !bytes.Contains(raw, []byte(`"required": true`)) {
		t.Fatalf("chat SDD stale: %s %v", raw, e)
	}
	s.mu.RLock()
	open := a.sddOpenReviewsLocked(11)
	s.mu.RUnlock()
	published, e := sddReadBundle(filepath.Join(current.DocumentationDir, "sdd"))
	if e != nil || !sddBundleCurrent(published, current, open) {
		t.Fatal("published SDD fingerprint differs from final normalized model", e)
	}
	code, raw := dsReq(t, a, "GET", "/api/analysis/11/sdd", token, "")
	if code != 200 {
		t.Fatalf("manifest %d %s", code, raw)
	}
	if _, e = sddReadBundle(filepath.Join(current.DocumentationDir, "sdd")); e != nil {
		t.Fatal(e)
	}
	// Failed candidate construction must not change the committed pointer/model.
	oldDir, oldHash := current.DocumentationDir, assistantFingerprint(current.Analysis)
	bad := &assistantConversation{ID: assistantID(), Owner: u.ID, Mode: u.WorkspaceMode, Team: u.WorkspaceTeamID, Proposals: []assistantProposal{{ID: "invalid", RunID: 11, Base: oldHash, Candidate: nil}}}
	if _, e = a.assistantApply(u, bad, "invalid", token); e == nil {
		t.Fatal("invalid candidate accepted")
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if r = s.runByIDLocked(11); r.DocumentationDir != oldDir || assistantFingerprint(r.Analysis) != oldHash {
		t.Fatal("failed publication changed live revision")
	}
}

func TestSDDRefreshesCurrentDirectoryAndReview(t *testing.T) {
	s, a, token := v190Fixture(t)
	s.mu.Lock()
	r := s.runByIDLocked(11)
	r.DocumentationDir = filepath.Join(s.DataDir(), "custom-revision")
	r.Analysis["services"] = []any{map[string]any{"serviceId": "S1"}}
	snapshot := *r
	s.mu.Unlock()
	code, b := dsReq(t, a, "GET", "/api/analysis/11/sdd", token, "")
	if code != 200 {
		t.Fatalf("%d %s", code, b)
	}
	root := filepath.Join(snapshot.DocumentationDir, "sdd")
	files, e := sddReadBundle(root)
	if e != nil {
		t.Fatal(e)
	}
	initial := string(files["revision-input.json"])
	// Model mutation, open review and a tampered member must all invalidate cache.
	s.mu.Lock()
	r = s.runByIDLocked(11)
	r.Analysis["businessRules"] = []any{map[string]any{"statement": "current-rule"}}
	s.state.Reviews = append(s.state.Reviews, ReviewDecision{RunID: 11, Status: "OPEN"})
	s.mu.Unlock()
	if e = os.WriteFile(filepath.Join(root, "specs", sddFeature(snapshot), "spec.md"), []byte("TAMPER"), 0600); e != nil {
		t.Fatal(e)
	}
	code, b = dsReq(t, a, "GET", "/api/analysis/11/sdd/download", token, "")
	if code != 200 {
		t.Fatalf("refresh %d %s", code, b)
	}
	files, e = sddReadBundle(root)
	if e != nil {
		t.Fatal(e)
	}
	if string(files["revision-input.json"]) == initial || !bytes.Contains(files["sdd-manifest.json"], []byte("NEEDS_REVIEW")) || !bytes.Contains(files["specs/"+sddFeature(snapshot)+"/spec.md"], []byte("current-rule")) {
		t.Fatal("stale revision exported")
	}
	if e = s.selectWorkspace(token, "team", 10); e != nil {
		t.Fatal(e)
	}
	code, _ = dsReq(t, a, "GET", "/api/analysis/11/sdd", token, "")
	if code != 404 {
		t.Fatal("workspace disclosure", code)
	}
}

func TestSDDBundleExactIntegrity(t *testing.T) {
	_, _, run, _ := dsFixture(t)
	files, _, e := sddScopedFiles(run, 0)
	if e != nil {
		t.Fatal(e)
	}
	dev, _, e := sddCreateDevelopment(run, files, map[string][]byte{"src/page.tsx": []byte("export const A=1")}, nil, 0)
	if e != nil {
		t.Fatal(e)
	}
	var m struct {
		Files map[string]string `json:"filesSha256"`
	}
	if e = json.Unmarshal(dev["sdd-manifest.json"], &m); e != nil {
		t.Fatal(e)
	}
	if _, ok := m.Files["sdd-manifest.json"]; ok {
		t.Fatal("manifest contains stale self hash")
	}
	root := t.TempDir()
	if e = sddWriteAnalysis(root, dev); e != nil {
		t.Fatal(e)
	}
	bundle := filepath.Join(root, "sdd")
	if _, e = sddReadBundle(bundle); e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(filepath.Join(bundle, "extra.txt"), []byte("untracked"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e = sddReadBundle(bundle); e == nil {
		t.Fatal("extra member accepted")
	}
	_ = os.Remove(filepath.Join(bundle, "extra.txt"))
	// Symlink directory must never be traversed by the exporter.
	if e = os.Symlink(t.TempDir(), filepath.Join(bundle, "link")); e == nil {
		if _, e = sddReadBundle(bundle); e == nil {
			t.Fatal("symlink accepted")
		}
	}
	for _, p := range []string{"C:/Windows/a", "a:b", "../a", "a/../b", "/root/x", "a\\b"} {
		if sddSafePath(p) {
			t.Fatal("unsafe portable path", p)
		}
	}
}

func TestSDDStudioRefreshAfterEdit(t *testing.T) {
	a, _, run, token := dsFixture(t)
	code, b := dsReq(t, a, "POST", "/api/studio/v2/jobs", token, `{"analysisId":`+itoa(run.ID)+`}`)
	if code != 202 {
		t.Fatalf("%d %s", code, b)
	}
	var response struct {
		Job DSJob `json:"job"`
	}
	_ = json.Unmarshal(b, &response)
	job := waitSDDJob(t, a, response.Job.ID)
	var path string
	for _, p := range job.Generated {
		if strings.HasPrefix(p, "src/") && strings.HasSuffix(p, ".tsx") {
			path = p
			break
		}
	}
	if path == "" {
		t.Fatal("source missing")
	}
	old, e := dsReadFileChecked(a, job, path)
	if e != nil {
		t.Fatal(e)
	}
	next := string(old) + "\n// accepted edit\n"
	body, _ := json.Marshal(map[string]any{"path": path, "content": next, "expectedHash": studioDigest(old)})
	code, b = dsReq(t, a, "PATCH", "/api/studio/v2/jobs/"+job.ID+"/files", token, string(body))
	if code != 200 {
		t.Fatalf("edit %d %s", code, b)
	}
	code, b = dsReq(t, a, "GET", "/api/studio/v2/jobs/"+job.ID+"/sdd/download", token, "")
	if code != 200 {
		t.Fatalf("export %d %s", code, b)
	}
	files, e := sddReadBundle(filepath.Join(dsJobDir(a, job.ID), "files", "sdd"))
	if e != nil {
		t.Fatal(e)
	}
	raw := files["specs/"+sddFeature(run)+"/implementation-manifest.json"]
	if !bytes.Contains(raw, []byte(studioDigest([]byte(next)))) || !bytes.Contains(raw, []byte("REVIEW_REQUIRED")) {
		t.Fatal("implementation hash not refreshed", string(raw))
	}
	// Full themed ZIP must retain SDD integrity and describe the exact bytes.
	code, b = dsReq(t, a, "GET", "/api/studio/v2/jobs/"+job.ID+"/download?exportStyle=dotin", token, "")
	if code != 200 {
		t.Fatalf("styled job export %d %s", code, b)
	}
	zr, e := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if e != nil {
		t.Fatal(e)
	}
	exported := map[string][]byte{}
	sd := map[string][]byte{}
	for _, entry := range zr.File {
		reader, e := entry.Open()
		if e != nil {
			t.Fatal(e)
		}
		data, e := io.ReadAll(reader)
		reader.Close()
		if e != nil {
			t.Fatal(e)
		}
		exported[entry.Name] = data
		if strings.HasPrefix(entry.Name, "sdd/") {
			sd[strings.TrimPrefix(entry.Name, "sdd/")] = data
		}
	}
	if e = sddValidateMembers(sd); e != nil {
		t.Fatal("themed SDD checksum failure", e)
	}
	var implementation struct {
		Checks map[string]string `json:"generatedSourcesSha256"`
	}
	if e = json.Unmarshal(sd["specs/"+sddFeature(run)+"/implementation-manifest.json"], &implementation); e != nil {
		t.Fatal(e)
	}
	for path, hash := range implementation.Checks {
		if sddHash(exported[path]) != hash {
			t.Fatal("export representation hash drift", path)
		}
	}
	// Tampered SDD must fail the edit and restore previous source bytes.
	contractPath := filepath.Join(dsJobDir(a, job.ID), "files", "sdd", "specs", sddFeature(run), "spec.md")
	if e = os.WriteFile(contractPath, []byte("corrupt"), 0600); e != nil {
		t.Fatal(e)
	}
	body, _ = json.Marshal(map[string]any{"path": path, "content": next + "//must roll back", "expectedHash": studioDigest([]byte(next))})
	code, _ = dsReq(t, a, "PATCH", "/api/studio/v2/jobs/"+job.ID+"/files", token, string(body))
	if code != 500 {
		t.Fatal("corrupt SDD edit accepted", code)
	}
	restored, e := dsReadFileChecked(a, job, path)
	if e != nil || string(restored) != next {
		t.Fatal("source edit rollback failed", e)
	}
	body, _ = json.Marshal(map[string]any{"path": "sdd/specs/" + sddFeature(run) + "/spec.md", "content": "override"})
	code, _ = dsReq(t, a, "PATCH", "/api/studio/v2/jobs/"+job.ID+"/files", token, string(body))
	if code != 422 {
		t.Fatal("internal SDD accepted", code)
	}
	body, _ = json.Marshal(map[string]any{"path": "./sdd/specs/" + sddFeature(run) + "/spec.md", "content": "override"})
	code, _ = dsReq(t, a, "PATCH", "/api/studio/v2/jobs/"+job.ID+"/files", token, string(body))
	if code != 422 {
		t.Fatal("normalized internal SDD path accepted", code)
	}

}

func waitSDDJob(t *testing.T, a *App, id string) DSJob {
	t.Helper()
	for i := 0; i < 150; i++ {
		dsMu.Lock()
		j, e := dsLoadJob(a, id)
		dsMu.Unlock()
		if e == nil && (j.Status == "REVIEW_REQUIRED" || j.Status == "FAILED") {
			if j.Status == "FAILED" {
				t.Fatal(j.Warnings)
			}
			return j
		}
		time.Sleep(30 * time.Millisecond)
	}
	t.Fatal("job did not finish")
	return DSJob{}
}

func TestSDDAtomicFailurePreservesPrevious(t *testing.T) {
	_, _, run, _ := dsFixture(t)
	files, _, e := sddScopedFiles(run, 0)
	if e != nil {
		t.Fatal(e)
	}
	dir := t.TempDir()
	if e = sddWriteAnalysis(dir, files); e != nil {
		t.Fatal(e)
	}
	old := append([]byte(nil), files["sdd-manifest.json"]...)
	bad := map[string][]byte{}
	for path, data := range files {
		bad[path] = data
	}
	bad["untracked.txt"] = []byte("not in manifest")
	if e = sddWriteAnalysis(dir, bad); e == nil {
		t.Fatal("invalid candidate published")
	}
	current, e := sddReadBundle(filepath.Join(dir, "sdd"))
	if e != nil || !bytes.Equal(old, current["sdd-manifest.json"]) {
		t.Fatal("last valid bundle lost", e)
	}
}

func TestSDDMissingAcceptanceNeverReady(t *testing.T) {
	_, _, run, _ := dsFixture(t)
	files, status, e := sddScopedFiles(run, 0)
	if e != nil || status != "NEEDS_REVIEW" {
		t.Fatal("missing scenarios silently ready", status, e)
	}
	if !bytes.Contains(files["specs/"+sddFeature(run)+"/spec.md"], []byte("NEEDS CLARIFICATION")) {
		t.Fatal("missing acceptance evidence hidden")
	}
}

func TestSDDPublicContractsRejectUnauthenticated(t *testing.T) {
	_, a, _ := v190Fixture(t)
	raw, e := os.ReadFile("../specs/023-tour-and-private-item-actions/contracts/openapi.json")
	if e != nil {
		t.Fatal(e)
	}
	var api struct {
		Paths      map[string]map[string]json.RawMessage `json:"paths"`
		Components struct {
			Schemas map[string]struct {
				Required []string `json:"required"`
			} `json:"schemas"`
		} `json:"components"`
	}
	if e = json.Unmarshal(raw, &api); e != nil {
		t.Fatal(e)
	}
	expected := api.Components.Schemas["Error"].Required
	if len(expected) != 1 || expected[0] != "detail" {
		t.Fatal("contract must match PAA error shape")
	}
	for path, methods := range api.Paths {
		for method := range methods {
			path = strings.NewReplacer("{chat}", "unknown", "{proposal}", "unknown", "{connection}", "unknown", "{item}", "unknown", "{file}", "0").Replace(path)
			code, b := dsReq(t, a, strings.ToUpper(method), path, "invalid-token", "{}")
			var response map[string]any
			_ = json.Unmarshal(b, &response)
			if code != 401 || response[expected[0]] == nil {
				t.Fatalf("contract authorization %s %s: %d %s", method, path, code, b)
			}
		}
	}
}

func TestSDDClonePreservesContractNumberPrecision(t *testing.T) {
	model := map[string]any{"enumValue": int64(9223372036854775807), "nested": map[string]any{"format": "int64"}}
	clone := sddClone(model)
	if sddHash(sddJSON(model)) != sddHash(sddJSON(clone)) {
		t.Fatal("contract number rounded by snapshot")
	}
	anyMap(clone["nested"])["format"] = "changed"
	if pstr(anyMap(model["nested"]), "format") != "int64" {
		t.Fatal("snapshot aliases live model")
	}
}
