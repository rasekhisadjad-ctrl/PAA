package main

import (
	"strings"
	"testing"
)

func TestAssistantProposalBelongsToReply(t *testing.T) {
	job := &assistantJob{convo: &assistantConversation{}, replyID: "answer-one"}
	job.addProposal(assistantProposal{ID: "change"})
	job.replyID = "later-answer"
	p := job.convo.Proposals[0]
	if p.MessageID != "answer-one" || p.CreatedAt == "" {
		t.Fatalf("proposal metadata: %+v", p)
	}
}

func TestAssistantProposalCancellationPersists(t *testing.T) {
	a, token, c := assistantProposalFixture(t)
	path := "/api/assistant/conversations/" + c.ID + "/apply"
	for range 2 {
		code, out := assistantTestRequest(t, a, token, "POST", path, map[string]any{"id": "edit", "action": "cancel"})
		if code != 200 || out["outcome"] != "cancelled" {
			t.Fatalf("cancel: %d %v", code, out)
		}
	}
	code, out := assistantTestRequest(t, a, token, "POST", path, map[string]any{"id": "edit"})
	if code != 409 || out["code"] != "PROPOSAL_CANCELLED" {
		t.Fatalf("apply after cancel: %d %v", code, out)
	}
	if a.store.state.Runs[0].Analysis["marker"] != "new" {
		t.Fatal("cancel changed analysis")
	}
}

func TestAssistantProposalConflictReportsRecordedTime(t *testing.T) {
	a, token, c := assistantProposalFixture(t)
	path := "/api/assistant/conversations/" + c.ID + "/apply"
	for range 2 {
		code, out := assistantTestRequest(t, a, token, "POST", path, map[string]any{"id": "edit"})
		if code != 409 || out["code"] != "PROPOSAL_STALE" || out["revisionAt"] != "2026-11-24T07:00:00Z" || !strings.Contains(asString(out["cause"]), "بازبینی") {
			t.Fatalf("stale: %d %v", code, out)
		}
	}
	if a.store.state.Runs[0].Analysis["marker"] != "new" {
		t.Fatal("stale edit applied")
	}
}

func assistantProposalFixture(t *testing.T) (*App, string, *assistantConversation) {
	t.Helper()
	s, a, token := v190Fixture(t)
	u, _ := s.authenticateWorkspaceToken(token, false)
	h, err := a.assistantHub()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(h.db.close)
	run := &s.state.Runs[0]
	run.Status = "COMPLETED"
	run.Analysis = map[string]any{"marker": "new"}
	run.AnalysisRevisionAt = "2026-11-24T07:00:00Z"
	run.AnalysisRevisionCause = "ثبت تصمیم بازبینی تحلیل"
	c := &assistantConversation{ID: assistantID(), Owner: u.ID, Mode: u.WorkspaceMode, Team: u.WorkspaceTeamID,
		Proposals: []assistantProposal{{ID: "edit", RunID: run.ID, Base: assistantFingerprint(map[string]any{"marker": "old"}), Candidate: map[string]any{"marker": "edited"}, CreatedAt: "2026-11-24T06:00:00Z"}}}
	if err = h.saveConversation(c); err != nil {
		t.Fatal(err)
	}
	return a, token, c
}
