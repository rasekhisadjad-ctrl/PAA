package main

// Independent review is opt-in, never transfers raw source documents or
// credentials. User must own the run/job and the selected AI connection.
import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

type independentReviewInput struct {
	Target         string `json:"target"`
	RunID          int    `json:"runId"`
	JobID          string `json:"jobId"`
	ConnectionID   int    `json:"connectionId"`
	Scope          string `json:"scope"`
	Consent        bool   `json:"consent"`
	PolicyApproved bool   `json:"policyApproved"`
}

func independentReviewConnection(a *App, owner, connID int) (AIConnection, string, error) {
	a.store.mu.RLock()
	var connection AIConnection
	for _, c := range a.store.state.AIConnections {
		if c.ID == connID && c.UserID == owner && !c.Disabled && c.Status == "CONNECTED" {
			connection = c
			break
		}
	}
	a.store.mu.RUnlock()
	if connection.ID == 0 {
		return connection, "", errors.New("اتصال AI متصل و متعلق به این حساب یافت نشد")
	}
	previousSecret := connection.EncAccess
	token, err := a.connectionTokenLocked(&connection)
	if err != nil {
		return connection, "", errors.New("اعتبار اتصال منتخب قابل بازیابی یا تمدید نیست")
	}
	if connection.EncAccess != previousSecret {
		a.store.mu.Lock()
		if live := a.store.aiByIDLocked(connection.ID); live != nil && live.UserID == owner {
			live.EncAccess = connection.EncAccess
			live.EncRefresh = connection.EncRefresh
			live.AccessExpiresAt = connection.AccessExpiresAt
			_ = a.store.saveLocked()
		}
		a.store.mu.Unlock()
	}
	if connection.Provider == enterpriseProvider {
		token, err = makeEnterpriseToken(token, connection, owner, "paa-independent-"+randomToken(10))
	} else if supportedCompatibleAI[connection.Provider] != "" {
		token = compatToken(connection.Provider, token)
	}
	return connection, token, err
}
func (a *App) handleIndependentReview(w http.ResponseWriter, r *http.Request, u *User) {
	var in independentReviewInput
	if decodeJSON(r, &in) != nil || in.ConnectionID <= 0 || !in.Consent || !in.PolicyApproved {
		jsonError(w, 400, "اتصال بازبین، تأیید صریح ارسال داده و مجوز سیاست امنیت اطلاعات الزامی است")
		return
	}
	if in.Scope == "" {
		in.Scope = "SUMMARY"
	}
	if in.Scope != "SUMMARY" && in.Scope != "CODE" {
		jsonError(w, 422, "دامنه داده بازبینی معتبر نیست")
		return
	}
	if in.Target != "ANALYSIS" && in.Target != "DEVELOPMENT" {
		jsonError(w, 422, "نوع بازبینی معتبر نیست")
		return
	}
	if in.Target == "ANALYSIS" && in.Scope == "CODE" {
		jsonError(w, 422, "بازبینی تحلیل با دامنه خلاصه انجام می‌شود؛ ارسال کل مستند به خارج در این مسیر مجاز نیست")
		return
	}
	var evidence any
	dest := ""
	if in.Target == "ANALYSIS" {
		a.store.mu.RLock()
		run := a.store.runByIDLocked(in.RunID)
		if run == nil || run.UserID != u.ID || run.Analysis == nil || run.Status == "RUNNING" || run.Status == "QUEUED" {
			a.store.mu.RUnlock()
			jsonError(w, 404, "تحلیل تکمیل‌شده متعلق به شما یافت نشد")
			return
		}
		services := []any{}
		for _, v := range asSlice(run.Analysis["services"]) {
			s := anyMap(v)
			c := anyMap(s["effectiveContract"])
			services = append(services, map[string]any{"name": pstr(s, "businessName"), "method": pstr(c, "method"), "requestFieldCount": len(asSlice(s["requestFields"])), "responseFieldCount": len(asSlice(s["responseFields"]))})
		}
		evidence = map[string]any{"title": pstr(run.Analysis, "businessName", "documentTitle"), "services": services, "conflictCount": len(asSlice(run.Analysis["conflicts"])), "ruleCount": len(asSlice(run.Analysis["businessRules"])), "scope": "summary_only_no_source_document"}
		dest = filepath.Join(a.store.DataDir(), "ai-reviews", fmt.Sprint(run.ID), "REVIEW_"+fmt.Sprint(u.ID)+"_"+randomToken(9)+".json")
		a.store.mu.RUnlock()
	} else {
		dsMu.Lock()
		j, err := dsLoadJob(a, in.JobID)
		dsMu.Unlock()
		if err != nil || j.Owner != u.ID || (j.Status != "REVIEW_REQUIRED" && j.Status != "EDITED_REVIEW_REQUIRED") {
			jsonError(w, 404, "توسعه قابل بازبینی متعلق به شما یافت نشد")
			return
		}
		candidates := []string{}
		for _, p := range j.Generated {
			if strings.HasSuffix(p, ".tsx") && len(candidates) < 3 {
				candidates = append(candidates, p)
			}
		}
		if in.Scope == "SUMMARY" {
			evidence = map[string]any{"analysisId": j.AnalysisID, "files": candidates, "changedFiles": j.AIChangedFiles, "warnings": j.Warnings, "scope": "metadata_only_no_source_code"}
		} else {
			src := map[string]string{}
			for _, p := range candidates {
				b, err := os.ReadFile(filepath.Join(dsJobDir(a, in.JobID), "files", filepath.FromSlash(p)))
				if err == nil {
					content := string(b)
					if len(content) > 10000 {
						content = content[:10000]
					}
					src[p] = content
				}
			}
			evidence = map[string]any{"analysisId": j.AnalysisID, "files": src, "warnings": j.Warnings, "scope": "bounded_code_excerpt"}
		}
		dest = filepath.Join(dsJobDir(a, in.JobID), "INDEPENDENT_REVIEW_"+fmt.Sprint(u.ID)+"_"+randomToken(9)+".json")
	}
	connection, token, err := independentReviewConnection(a, u.ID, in.ConnectionID)
	if err != nil {
		jsonError(w, 422, err.Error())
		return
	}
	model := connection.Model
	if connection.Provider == enterpriseProvider && model == "" {
		model = "assistance-model"
	}
	data, _ := json.Marshal(evidence)
	if len(data) > 45000 {
		jsonError(w, 422, "بسته شواهد بازبینی بزرگ است؛ دامنه SUMMARY را انتخاب کنید")
		return
	}
	sys := "You are an independent reviewer of banking-product analysis and React code. Give JSON with keys findings(array),risks(array),recommendations(array),limitations(array). Evidence may be summary-only; do not claim to have verified source documents, compilation or runtime. Do not hallucinate rules."
	answer, err := callBoundedAI(token, model, sys, string(data), 3500)
	if err != nil {
		jsonError(w, 502, "بازبین مستقل پاسخ معتبر نداد: "+enterpriseErrorForUI(err))
		return
	}
	report, err := dsExtractJSON(answer)
	if err != nil {
		jsonError(w, 502, "پاسخ بازبین با سوئگر JSON منطبق نیست؛ هیچ نتیجه‌ای اعمال نشد")
		return
	}
	wrapped := map[string]any{"provider": connection.Provider, "model": model, "target": in.Target, "scope": in.Scope, "createdAt": nowISO(), "advisoryOnly": true, "autoApply": false, "dataSentScope": in.Scope, "report": report}
	raw, _ := json.MarshalIndent(wrapped, "", "  ")
	if err = os.MkdirAll(filepath.Dir(dest), 0700); err != nil {
		jsonError(w, 500, "ذخیره گزارش بازبینی امکان‌پذیر نیست")
		return
	}
	if err = os.WriteFile(dest, raw, 0600); err != nil {
		jsonError(w, 500, "ذخیره گزارش بازبینی امکان‌پذیر نیست")
		return
	}
	jsonWrite(w, 200, wrapped)
}
