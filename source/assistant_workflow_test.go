package main

import (
	"fmt"
	"strings"
	"testing"
)

func assistantWorkflowFixture(t *testing.T) (*Store, *App, string, *assistantJob) {
	t.Helper()
	s, a, token := v190Fixture(t)
	u, ok := s.authenticateWorkspaceToken(token, false)
	if !ok {
		t.Fatal("fixture has no session")
	}
	s.state.Runs[0].Analysis = map[string]any{
		"documentTitle":                 "عملیات گروهی",
		"authoritativeSourceOperations": []any{map[string]any{"method": "GET", "path": "/batch/items", "title": "جستجوی آیتم‌های دسته‌ای"}},
		"services":                      []any{map[string]any{"businessName": "جستجوی آیتم‌های دسته‌ای", "serviceId": "SRV-001", "effectiveContract": map[string]any{"method": "GET", "endpoint": "/batch/items"}, "requestFields": []any{map[string]any{"technicalName": "identifier", "businessLabel": "شناسه", "effectiveContract": map[string]any{"dataType": "string", "required": true}}}}},
	}
	return s, a, token, &assistantJob{user: *u, token: token, replyID: "result", convo: &assistantConversation{Owner: u.ID, ID: assistantID(), Mode: "personal"}}
}

func TestAssistantWorkflowRoundTrip(t *testing.T) {
	s, a, _, job := assistantWorkflowFixture(t)
	rev := assistantFingerprint(s.state.Runs[0].Analysis)
	responses := []string{
		"دسترسی من فقط خواندنی است.",
		`{"paa_find":{"kind":"service","search":"آیتم های دسته ای","teamId":10}}`,
		`{"paa_inspect":{"runId":11,"serviceId":"SRV-001"}}`,
		fmt.Sprintf(`{"paa_edit":{"runId":11,"revision":%q,"operations":[{"operation":"add","group":"requestFields","serviceId":"SRV-001","separateParameter":true,"value":{"technicalName":"ID","businessLabel":"شناسه آیتم","dataType":"integer","location":"query","required":false}}]}}`, rev),
	}
	var base strings.Builder
	round := 0
	answer, err := a.assistantWorkflow(job, "فیلد ID را جدا از identifier، عددی، اختیاری و از نوع query اضافه کن", &base, func(instructions string) (string, error) {
		if !strings.Contains(instructions, "you can stage") {
			t.Fatal("editing capability omitted")
		}
		switch round {
		case 2:
			if !strings.Contains(base.String(), "SRV-001") {
				t.Fatal("service lookup failed")
			}
		case 3:
			if !strings.Contains(base.String(), "identifier") || !strings.Contains(base.String(), rev) {
				t.Fatal("field evidence or revision missing")
			}
		}
		i := round
		round++
		return responses[i], nil
	})
	if err != nil || len(job.convo.Proposals) != 1 || !strings.Contains(answer, "تأیید") {
		t.Fatal(answer, err, job.convo.Proposals)
	}
	if assistantFingerprint(s.state.Runs[0].Analysis) != rev {
		t.Fatal("mutation without approval")
	}
	h, err := a.assistantHub()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(h.db.close)
	if err = h.saveConversation(job.convo); err != nil {
		t.Fatal(err)
	}
	path := "/api/assistant/conversations/" + job.convo.ID + "/apply"
	code, out := assistantTestRequest(t, a, job.token, "POST", path, map[string]any{"id": job.convo.Proposals[0].ID, "action": "apply"})
	if code != 200 || out["updated"] != true {
		t.Fatal(code, out)
	}
	analysis := s.state.Runs[0].Analysis
	fields := asSlice(anyMap(asSlice(analysis["services"])[0])["requestFields"])
	if len(fields) != 2 || pstr(anyMap(fields[1]), "technicalName") != "ID" || s.state.Runs[0].DocumentationDir == "" {
		t.Fatal("revision or generated outputs missing", fields)
	}
}

func TestAssistantWorkflowAnalysisEdit(t *testing.T) {
	s, a, _, job := assistantWorkflowFixture(t)
	model := s.state.Runs[0].Analysis
	rev := assistantFingerprint(model)
	op := assistantAnalysisOperation{Operation: "add", Group: "requestFields", ServiceID: "SRV-001", Value: map[string]any{"technicalName": "ID"}}
	change := assistantAnalysisChange{RunID: 11, Revision: rev, Operations: []assistantAnalysisOperation{op}}
	if _, err := a.assistantStageAnalysisChange(job, change); err == nil {
		t.Fatal("incomplete field accepted")
	}
	change.Operations[0].Value = map[string]any{"technicalName": "ID", "businessLabel": "شناسه", "dataType": "integer", "location": "query", "required": false}
	if _, err := a.assistantStageAnalysisChange(job, change); err == nil || !strings.Contains(err.Error(), "identifier") {
		t.Fatal("ambiguous alias accepted", err)
	}
	change.Operations = []assistantAnalysisOperation{
		{Operation: "delete", Group: "requestFields", ServiceID: "SRV-001", Field: "identifier"},
		{Operation: "edit", Group: "service", ServiceID: "SRV-001", Value: map[string]any{"businessName": "عنوان اصلاح‌شده"}},
		{Operation: "add", Group: "service", Value: map[string]any{"businessName": "مشاهده آیتم", "method": "GET", "endpoint": "/batch/item"}},
	}
	if _, err := a.assistantStageAnalysisChange(job, change); err != nil {
		t.Fatal(err)
	}
	p := job.convo.Proposals[0]
	if _, err := a.assistantApply(&job.user, job.convo, p.ID, job.token); err != nil {
		t.Fatal(err)
	}
	services := asSlice(s.state.Runs[0].Analysis["services"])
	if len(services) != 2 || pstr(anyMap(services[0]), "businessName") != "عنوان اصلاح‌شده" || len(asSlice(anyMap(services[0])["requestFields"])) != 0 || !asBool(anyMap(services[1])["assistantDocumentEdit"]) {
		t.Fatal("normalization undid a confirmed edit", services)
	}
	if _, err := a.assistantStageAnalysisChange(job, change); err == nil {
		t.Fatal("stale proposal accepted")
	}
	unknown := assistantMenuAction{Method: "POST", Path: "/api/database/legacy-import"}
	if _, err := a.assistantCheckAction(&job.user, unknown); err == nil {
		t.Fatal("host-related action accepted")
	}
}

func TestAssistantWorkflowActions(t *testing.T) {
	s, a, token, job := assistantWorkflowFixture(t)
	h, err := a.assistantHub()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(h.db.close)
	action := assistantMenuAction{Method: "POST", Path: "/api/teams/10/businesses", Body: map[string]any{"name": "خدمت آزمایشی", "node_type": "SERVICE"}}
	if _, err := a.assistantStageMenuAction(job, action); err != nil {
		t.Fatal(err)
	}
	if _, err := a.assistantStageMenuAction(job, assistantMenuAction{Method: "POST", Path: "/api/teams/20/businesses", Body: action.Body}); err == nil {
		t.Fatal("another workspace's team allowed")
	}
	if len(s.state.Businesses) != 0 {
		t.Fatal("action ran without approval")
	}
	p := job.convo.Proposals[0]
	if err = h.saveConversation(job.convo); err != nil {
		t.Fatal(err)
	}
	path := "/api/assistant/conversations/" + job.convo.ID + "/apply"
	for range 2 {
		code, out := assistantTestRequest(t, a, token, "POST", path, map[string]any{"id": p.ID, "action": "apply"})
		if code != 200 || out["outcome"] != "applied" || !strings.HasPrefix(pstr(out, "resultPath"), "/business/") {
			t.Fatal(code, out)
		}
	}
	if len(s.state.Businesses) != 1 || s.state.Businesses[0].Name != "خدمت آزمایشی" {
		t.Fatal("action not applied exactly once")
	}
	if _, err := a.assistantWorkflowGuide(&job.user, assistantGuideRequest{Page: "team", ID: "10", Steps: "فایل را در فرم بارگذاری انتخاب کنید."}); err != nil {
		t.Fatal(err)
	}
}
