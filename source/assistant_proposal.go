package main

import (
	"net/http"
	"time"
)

type assistantProposalIssue struct {
	Code       string `json:"code"`
	Detail     string `json:"detail"`
	RevisionAt string `json:"revisionAt,omitempty"`
	CreatedAt  string `json:"createdAt,omitempty"`
	Cause      string `json:"cause,omitempty"`
	Status     int    `json:"-"`
}

func (e *assistantProposalIssue) Error() string { return e.Detail }

func proposalIssue(status int, code, detail string) *assistantProposalIssue {
	return &assistantProposalIssue{Status: status, Code: code, Detail: detail}
}

func (j *assistantJob) addProposal(p assistantProposal) {
	p.MessageID = j.replyID
	p.CreatedAt = time.Now().UTC().Format(time.RFC3339Nano)
	j.mu.Lock()
	j.convo.Proposals = append(j.convo.Proposals, p)
	j.mu.Unlock()
	j.event("proposal", map[string]any{"id": p.ID, "runId": p.RunID, "summary": p.Summary, "messageId": p.MessageID})
}

// The caller holds the store lock. These checks are repeated before
// publishing the staged artifacts, so an out-of-date proposal cannot win.
func (a *App) assistantProposalRunIssue(u *User, run *AnalysisRun, p *assistantProposal) *assistantProposalIssue {
	if run == nil || run.Archived || !a.workspaceRunAllowed(u, *run) || !a.store.hasTeamAccessLocked(u.ID, u.Role, run.TeamID) {
		return proposalIssue(http.StatusForbidden, "PROPOSAL_ACCESS", "تحلیل دیگر در فضای کاری فعلی در دسترس نیست یا مجوز ویرایش آن تغییر کرده است.")
	}
	if run.Status == "RUNNING" || run.Status == "QUEUED" {
		return proposalIssue(http.StatusConflict, "PROPOSAL_ANALYSIS_ACTIVE", "تحلیل هنوز در صف یا در حال اجراست. بعد از پایان اجرا، پیشنهاد را دوباره بررسی کنید.")
	}
	if assistantFingerprint(run.Analysis) != p.Base {
		return staleAssistantProposal(run, p)
	}
	return nil
}

func staleAssistantProposal(run *AnalysisRun, p *assistantProposal) *assistantProposalIssue {
	issue := proposalIssue(http.StatusConflict, "PROPOSAL_STALE", "نسخهٔ فعلی تحلیل با نسخهٔ مبنای این پیشنهاد فرق دارد. تحلیل را باز کنید و درخواست اصلاح را دوباره بفرستید.")
	issue.CreatedAt = p.CreatedAt
	issue.RevisionAt, issue.Cause = run.AnalysisRevisionAt, run.AnalysisRevisionCause
	if issue.RevisionAt == "" {
		created, createdErr := time.Parse(time.RFC3339Nano, p.CreatedAt)
		completed, completedErr := time.Parse(time.RFC3339Nano, run.CompletedAt)
		if createdErr == nil && completedErr == nil && completed.After(created) {
			issue.RevisionAt, issue.Cause = run.CompletedAt, "تکمیل اجرای تحلیل"
		}
	}
	return issue
}

func recordAnalysisRevision(run *AnalysisRun, cause string) {
	run.AnalysisRevisionAt = time.Now().UTC().Format(time.RFC3339Nano)
	run.AnalysisRevisionCause = cause
}
