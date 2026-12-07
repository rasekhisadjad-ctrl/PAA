package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

func assistantTestRequest(t *testing.T, a *App, token, method, path string, body any) (int, map[string]any) {
	t.Helper()
	b, _ := json.Marshal(body)
	r := httptest.NewRequest(method, path, bytes.NewReader(b))
	r.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	assistantFixtureHTTP(t, a, w, r)
	var out map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}
func TestAssistantIsolationPersistenceAndQueryBudget(t *testing.T) {
	s, a, token := v190Fixture(t)
	u, _ := s.authenticateWorkspaceToken(token, false)
	code, out := assistantTestRequest(t, a, token, "POST", "/api/assistant/conversations", map[string]any{"title": "گفتگوی تست"})
	if code != 200 {
		t.Fatalf("create %d %v", code, out)
	}
	id := out["id"].(string)
	h, _ := a.assistantHub()
	t.Cleanup(h.db.close)
	if _, e := a.assistantConversation(&User{ID: 2, WorkspaceMode: "personal"}, id); e == nil {
		t.Fatal("cross-user conversation")
	}
	other := *u
	other.WorkspaceMode = "team"
	other.WorkspaceTeamID = 10
	if _, e := a.assistantConversation(&other, id); e == nil {
		t.Fatal("cross-workspace conversation")
	}
	var c assistantConversation
	if e := h.load(assistantKey(u.ID, id), &c); e != nil || c.Title != "گفتگوی تست" {
		t.Fatalf("persist %v", e)
	}
	for _, sql := range []string{"DELETE FROM analysis_runs", "SELECT * FROM paa_state", "SELECT randomblob(100000000)"} {
		if _, e := a.queryUserReport(u, sql, u.WorkspaceMode, 0); e == nil {
			t.Fatalf("unsafe query: %s", sql)
		}
	}
	for _, r := range a.assistantResources(u, "analysis", "") {
		if r.ID != "11" {
			t.Fatalf("resource leak %#v", r)
		}
	}
	if _, e := a.assistantReadResource(u, "analysis", "12"); e == nil {
		t.Fatal("read leak")
	}
	if _, e := a.assistantDispatch(token, "GET", "/api/analysis/12", nil); e == nil {
		t.Fatal("dispatch leak")
	}
}
func TestAssistantEditConflictAndArtifacts(t *testing.T) {
	s, a, token := v190Fixture(t)
	u, _ := s.authenticateWorkspaceToken(token, false)
	h, _ := a.assistantHub()
	t.Cleanup(h.db.close)
	s.mu.Lock()
	s.state.Runs[0].Analysis["services"] = []any{map[string]any{"serviceId": "S1", "name": "جستجو", "requestFields": []any{map[string]any{"technicalName": "status", "businessLabel": "وضعیت", "effectiveContract": map[string]any{"dataType": "string", "required": false}}}}}
	s.mu.Unlock()
	c := &assistantConversation{ID: assistantID(), Owner: u.ID, Mode: u.WorkspaceMode, Team: u.WorkspaceTeamID}
	j := &assistantJob{convo: c, user: *u, token: token}
	_, e := a.assistantProposeEdit(j, 11, assistantFingerprint(s.state.Runs[0].Analysis), "/services/0/requestFields/0/effectiveContract/required", true, "اجباری کردن وضعیت")
	if e != nil {
		t.Fatal(e)
	}
	p := c.Proposals[0]
	if s.state.Runs[0].Analysis["services"].([]any)[0].(map[string]any)["requestFields"].([]any)[0].(map[string]any)["effectiveContract"].(map[string]any)["required"] != false {
		t.Fatal("proposal changed live model")
	}
	s.mu.Lock()
	s.state.Runs[0].Status = "RUNNING"
	s.mu.Unlock()
	if _, e = a.assistantApply(u, c, p.ID, token); e == nil {
		t.Fatal("applied while analysis active")
	}
	s.mu.Lock()
	s.state.Runs[0].Status = "COMPLETED"
	s.mu.Unlock()
	if _, e = a.assistantApply(u, c, p.ID, token); e != nil {
		t.Fatal(e)
	}
	if !c.Proposals[0].Applied || s.state.Runs[0].DocumentationDir == "" {
		t.Fatal("revision incomplete")
	}
	files, _ := os.ReadDir(s.state.Runs[0].DocumentationDir)
	if len(files) == 0 {
		t.Fatal("artifacts missing")
	}
	if !asBool(anyMap(anyMap(asSlice(anyMap(asSlice(s.state.Runs[0].Analysis["services"])[0])["requestFields"])[0])["effectiveContract"])["required"]) {
		t.Fatal("effective contract was not updated")
	}
	found := false
	for _, f := range files {
		if strings.HasSuffix(f.Name(), ".html") {
			b, _ := os.ReadFile(filepath.Join(s.state.Runs[0].DocumentationDir, f.Name()))
			if strings.Contains(string(b), "status") {
				found = true
			}
		}
	}
	if !found {
		t.Fatal("edited field not present in rendered HTML")
	}

	if _, e = a.assistantApply(u, c, p.ID, token); e == nil {
		t.Fatal("applied twice")
	}
	if _, e = a.assistantProposeEdit(j, 11, p.Base, "/services/0/requestFields/0/effectiveContract/required", false, "stale"); e == nil {
		t.Fatal("stale accepted")
	}
	if e = assistantSetPointer(map[string]any{}, "/credentials/token", "secret"); e == nil {
		t.Fatal("metadata accepted")
	}
}
func TestAssistantUnrelatedRequests(t *testing.T) {
	_, a, token := v190Fixture(t)
	h, _ := a.assistantHub()
	t.Cleanup(h.db.close)
	h.mu.Lock()
	h.active[1] = &assistantJob{convo: &assistantConversation{ID: assistantID()}}
	h.mu.Unlock()
	var group sync.WaitGroup
	start := time.Now()
	for i := 0; i < 30; i++ {
		group.Add(1)
		go func() {
			defer group.Done()
			code, _ := assistantTestRequest(t, a, token, "GET", "/api/assistant/status", nil)
			if code != 200 {
				t.Errorf("status %d", code)
			}
		}()
	}
	group.Wait()
	if time.Since(start) > 3*time.Second {
		t.Fatal("unrelated requests blocked")
	}
}
func TestAssistantRealRuntimeHandshake(t *testing.T) {
	if os.Getenv("PAA_TEST_CODEX") == "" {
		t.Skip("set PAA_TEST_CODEX for real runtime checks")
	}
	_, a, token := v190Fixture(t)
	u, _ := a.store.authenticateWorkspaceToken(token, false)
	t.Setenv("PAA_CODEX_PATH", os.Getenv("PAA_TEST_CODEX"))
	c, e := a.assistantClient(u)
	if e != nil {
		t.Fatal(e)
	}
	defer c.cmd.Process.Kill()
	h, _ := a.assistantHub()
	t.Cleanup(h.db.close)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	out, e := c.call(ctx, "account/read", map[string]any{})
	if e != nil {
		t.Fatal(e)
	}
	if strings.Contains(string(out), "CONFIDENTIAL") {
		t.Fatal("credential leak")
	}
	var account map[string]any
	if json.Unmarshal(out, &account) != nil || account["account"] != nil {
		t.Fatalf("profile not isolated: %s", out)
	}
	raw, err := c.call(ctx, "thread/start", map[string]any{"cwd": t.TempDir(), "sandbox": "read-only", "approvalPolicy": "on-request", "dynamicTools": assistantTools()})
	if err != nil {
		if strings.Contains(err.Error(), "bwrap:") {
			t.Log("Thread creation could not be verified: host blocks sandbox networking")
			return
		}
		t.Fatalf("real thread and dynamic tool contract: %v", err)
	}
	var thread map[string]any
	if json.Unmarshal(raw, &thread) != nil || thread["thread"] == nil {
		t.Fatal("thread response missing")
	}

}

func TestAssistantTurnToolsPersistenceAndIdempotency(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Python process fixture runs on Linux")
	}
	s, a, token := v190Fixture(t)
	u, _ := s.authenticateWorkspaceToken(token, false)
	h, _ := a.assistantHub()
	t.Cleanup(h.db.close)
	script := `#!/usr/bin/env python3
import sys,json,time

def send(x):
 print(json.dumps(x),flush=True)
for line in sys.stdin:
 m=json.loads(line);method=m.get('method');id=m.get('id')
 if method=='initialize':send({'id':id,'result':{'userAgent':'test'}})
 elif method=='account/read':send({'id':id,'result':{'account':None}})
 elif method=='model/list':send({'id':id,'result':{'data':[{'model':'model-test','isDefault':True,'defaultReasoningEffort':'medium','supportedReasoningEfforts':[{'reasoningEffort':'medium'}]}]}})
 elif method=='thread/start':send({'id':id,'result':{'thread':{'id':'thread-fixture'}}})
 elif method=='thread/resume':send({'id':id,'result':{'thread':{'id':'thread-fixture'}}})
 elif method=='turn/start':
  send({'id':id,'result':{'turn':{'id':'turn-fixture'}}})
  send({'id':900,'method':'item/tool/call','params':{'threadId':'thread-fixture','turnId':'turn-fixture','callId':'call-1','tool':'paa_sql','arguments':{'sql':'SELECT id, status FROM analysis_runs'}}})
 elif id==900:
  assert m['result']['success'],m
  text=m['result']['contentItems'][0]['text']
  assert '11' in text and '13' not in text,text
  send({'method':'item/agentMessage/delta','params':{'threadId':'thread-fixture','delta':'گزارش آماده است'}})
  send({'method':'turn/completed','params':{'threadId':'thread-fixture','turn':{'id':'turn-fixture','status':'completed'}}})
`
	path := filepath.Join(t.TempDir(), "codex-fixture")
	if e := os.WriteFile(path, []byte(script), 0700); e != nil {
		t.Fatal(e)
	}
	t.Setenv("PAA_CODEX_PATH", path)
	c := assistantConversation{ID: assistantID(), Owner: u.ID, Mode: u.WorkspaceMode, Title: "test", Messages: []assistantMessage{}, Proposals: []assistantProposal{}}
	if e := h.saveConversation(&c); e != nil {
		t.Fatal(e)
	}
	code, out := assistantTestRequest(t, a, token, "POST", "/api/assistant/conversations/"+c.ID+"/send", map[string]any{"text": "گزارش تحلیل‌ها", "clientId": "request-unique"})
	if code != 202 {
		t.Fatalf("send %d %v", code, out)
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		h.mu.Lock()
		active := h.active[u.ID]
		h.mu.Unlock()
		if active == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("turn did not finish")
		}
		time.Sleep(10 * time.Millisecond)
	}
	loaded, e := a.assistantConversation(u, c.ID)
	if e != nil {
		t.Fatal(e)
	}
	if len(loaded.Messages) != 2 || loaded.Messages[1].Text != "گزارش آماده است" {
		t.Fatalf("history %#v", loaded.Messages)
	}
	code, out = assistantTestRequest(t, a, token, "POST", "/api/assistant/conversations/"+c.ID+"/send", map[string]any{"text": "گزارش تحلیل‌ها", "clientId": "request-unique"})
	if code != 200 || out["duplicate"] != true {
		t.Fatalf("duplicate %d %v", code, out)
	}
	h.mu.Lock()
	client := h.clients[u.ID]
	h.mu.Unlock()
	if client != nil {
		_ = client.cmd.Process.Kill()
		<-client.done
	}
}

func TestAssistantSQLExecutionBudgetAndBackup(t *testing.T) {
	s, a, token := v190Fixture(t)
	u, _ := s.authenticateWorkspaceToken(token, false)
	h, _ := a.assistantHub()
	t.Cleanup(h.db.close)
	s.mu.Lock()
	for i := 0; i < 200; i++ {
		s.state.Runs = append(s.state.Runs, AnalysisRun{ID: 100 + i, TeamID: 10, UserID: 1, WorkspaceMode: "personal", Status: "COMPLETED"})
	}
	s.mu.Unlock()
	start := time.Now()
	if _, e := a.queryUserReport(u, "SELECT count(*) FROM analysis_runs a CROSS JOIN analysis_runs b CROSS JOIN analysis_runs c", u.WorkspaceMode, 0); e == nil {
		t.Fatal("unbounded SQL query completed")
	}
	if time.Since(start) > 2*time.Second {
		t.Fatal("query budget took too long")
	}
	c := assistantConversation{ID: assistantID(), Owner: u.ID, Mode: u.WorkspaceMode, Title: "backup-test"}
	if e := h.saveConversation(&c); e != nil {
		t.Fatal(e)
	}
	file, e := s.createBackup()
	if e != nil {
		t.Fatal(e)
	}
	raw, e := os.ReadFile(filepath.Join(s.DataDir(), "backups", file))
	if e != nil {
		t.Fatal(e)
	}
	archive, e := inspectBackupArchive(s.DataDir(), raw)
	if e != nil {
		t.Fatal(e)
	}
	found := false
	for _, file := range archive.File {
		if file.Name == "assistant.db" {
			found = true
		}
	}
	if !found {
		t.Fatal("conversation snapshot missing from backup")
	}
}

func TestAssistantPersistedProposalHTTP(t *testing.T) {
	s, a, token := v190Fixture(t)
	u, _ := s.authenticateWorkspaceToken(token, false)
	h, _ := a.assistantHub()
	t.Cleanup(h.db.close)
	s.mu.Lock()
	s.state.Runs[0].Analysis["services"] = []any{map[string]any{"serviceId": "S1", "businessName": "جستجو", "requestFields": []any{}}}
	s.mu.Unlock()
	c := &assistantConversation{ID: assistantID(), Owner: u.ID, Mode: u.WorkspaceMode, Title: "ویرایش"}
	job := &assistantJob{convo: c, user: *u, token: token}
	_, e := a.assistantProposeEdit(job, 11, assistantFingerprint(s.state.Runs[0].Analysis), "/services/0/requestFields", []any{map[string]any{"technicalName": "status", "businessLabel": "وضعیت", "effectiveContract": map[string]any{"dataType": "string", "required": true}}}, "افزودن وضعیت")
	if e != nil {
		t.Fatal(e)
	}
	if e = h.saveConversation(c); e != nil {
		t.Fatal(e)
	}
	loaded, e := a.assistantConversation(u, c.ID)
	if e != nil || loaded.Proposals[0].Candidate != nil {
		t.Fatal("history must load proposal metadata without large snapshots")
	}
	id := c.Proposals[0].ID
	code, out := assistantTestRequest(t, a, token, "GET", "/api/assistant/conversations/"+c.ID+"/proposals/"+id, nil)
	if code != 200 || out["candidate"] == nil {
		t.Fatalf("preview %d %v", code, out)
	}
	code, out = assistantTestRequest(t, a, token, "POST", "/api/assistant/conversations/"+c.ID+"/apply", map[string]any{"id": id})
	if code != 200 || out["updated"] != true {
		t.Fatalf("apply %d %v", code, out)
	}
	loaded, e = a.assistantConversation(u, c.ID)
	if e != nil || !loaded.Proposals[0].Applied {
		t.Fatal("applied status not persisted")
	}
}
