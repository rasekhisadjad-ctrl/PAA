package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
)

// Usage is recorded only when a provider returns usage metadata. We never
// present an estimate as a billed or measured token count.
type AIUsage struct {
	InputTokens        int `json:"inputTokens"`
	OutputTokens       int `json:"outputTokens"`
	TotalTokens        int `json:"totalTokens"`
	MeasuredRequests   int `json:"measuredRequests"`
	UnreportedRequests int `json:"unreportedRequests"`
}
type TokenUsageOperation struct {
	Stage        string `json:"stage"`
	InputTokens  int    `json:"inputTokens"`
	OutputTokens int    `json:"outputTokens"`
	TotalTokens  int    `json:"totalTokens"`
	Measured     bool   `json:"measured"`
}
type UsageMeter struct {
	app     *App
	runID   int
	ctx     context.Context
	capture func(AIUsage, bool)
}

func usageFromPayload(payload any) (AIUsage, bool) {
	u := anyMap(payload)
	if len(u) == 0 {
		return AIUsage{}, false
	}
	_, inp := u["input_tokens"]
	_, out := u["output_tokens"]
	if !inp && !out {
		_, inp = u["prompt_tokens"]
		_, out = u["completion_tokens"]
	}
	if !inp && !out {
		return AIUsage{}, false
	}
	x := AIUsage{InputTokens: asInt(u["input_tokens"]), OutputTokens: asInt(u["output_tokens"]), TotalTokens: asInt(u["total_tokens"])}
	if x.InputTokens == 0 {
		x.InputTokens = asInt(u["prompt_tokens"])
	}
	if x.OutputTokens == 0 {
		x.OutputTokens = asInt(u["completion_tokens"])
	}
	if x.TotalTokens == 0 {
		x.TotalTokens = x.InputTokens + x.OutputTokens
	}
	return x, true
}
func (m *UsageMeter) Record(usage AIUsage, measured bool) {
	if m == nil {
		return
	}
	if m.capture != nil {
		m.capture(usage, measured)
	}
	if m.app == nil {
		return
	}
	m.app.updateRun(m.runID, func(r *AnalysisRun) {
		stage := strings.TrimSpace(r.Stage)
		if stage == "" {
			stage = "درخواست هوش مصنوعی"
		}
		r.AIUsageOperations = append(r.AIUsageOperations, TokenUsageOperation{Stage: stage, InputTokens: usage.InputTokens, OutputTokens: usage.OutputTokens, TotalTokens: usage.TotalTokens, Measured: measured})
		if measured {
			r.AIUsage.InputTokens += usage.InputTokens
			r.AIUsage.OutputTokens += usage.OutputTokens
			r.AIUsage.TotalTokens += usage.TotalTokens
			r.AIUsage.MeasuredRequests++
		} else {
			r.AIUsage.UnreportedRequests++
		}
	})
}
func pickMeter(ms []*UsageMeter) *UsageMeter {
	if len(ms) > 0 {
		return ms[0]
	}
	return nil
}

func endpointKey(ep Endpoint) string {
	return strings.ToUpper(strings.TrimSpace(ep.Method)) + " " + normalizeEndpoint(ep.Path)
}

// Compare only technical contract properties; examples/description edits aren't
// automatically treated as breaking schema changes.
func normalizedEndpointShape(ep Endpoint) string {
	type field struct{ Name, Type, Format, Location, Required, Path string }
	extract := func(rows []map[string]any) []field {
		result := make([]field, 0, len(rows))
		for _, r := range rows {
			e := anyMap(r["effectiveContract"])
			f := field{Name: pstr(r, "technicalName"), Type: pstr(r, "dataType"), Format: pstr(r, "format"), Location: pstr(r, "location"), Required: fmt.Sprint(r["required"]), Path: pstr(r, "path")}
			if f.Name == "" {
				f.Name = pstr(r, "name")
			}
			if f.Name == "" {
				f.Name = pstr(r, "fieldRef")
			}
			if f.Type == "" {
				f.Type = pstr(e, "dataType")
			}
			if f.Type == "" {
				f.Type = pstr(r, "type")
			}
			if f.Format == "" {
				f.Format = pstr(e, "format")
			}
			if x, ok := e["required"]; ok {
				f.Required = fmt.Sprint(x)
			}
			if x, ok := r["in"]; ok && f.Location == "" {
				f.Location = fmt.Sprint(x)
			}
			result = append(result, f)
		}
		sort.Slice(result, func(i, j int) bool {
			a, _ := json.Marshal(result[i])
			b, _ := json.Marshal(result[j])
			return string(a) < string(b)
		})
		return result
	}
	value := struct {
		Operation         string
		Request, Response []field
	}{ep.OperationID, extract(ep.Request), extract(ep.Response)}
	b, _ := json.Marshal(value)
	return string(b)
}

type EndpointChange struct {
	Kind         string `json:"kind"`
	Method       string `json:"method"`
	Endpoint     string `json:"endpoint"`
	BusinessName string `json:"businessName,omitempty"`
	Explanation  string `json:"explanation"`
	Evidence     string `json:"evidence"`
}

func compareSnapshots(old, new SwaggerSnapshot) []EndpointChange {
	o := map[string]Endpoint{}
	n := map[string]Endpoint{}
	for _, x := range old.Endpoints {
		o[endpointKey(x)] = x
	}
	for _, x := range new.Endpoints {
		n[endpointKey(x)] = x
	}
	out := []EndpointChange{}
	for k, v := range o {
		other, ok := n[k]
		kind := ""
		reason := ""
		if !ok {
			kind = "REMOVED"
			reason = "این عملیات در نسخه جدید Swagger وجود ندارد."
		} else if normalizedEndpointShape(v) != normalizedEndpointShape(other) {
			kind = "CHANGED"
			reason = "تعریف ورودی/خروجی، الزامی بودن، نوع فیلد یا OperationId تغییر کرده است."
		}
		if kind != "" {
			out = append(out, EndpointChange{Kind: kind, Method: strings.ToUpper(v.Method), Endpoint: normalizeEndpoint(v.Path), BusinessName: v.BusinessName, Explanation: reason, Evidence: k})
		}
	}
	for k, v := range n {
		if _, ok := o[k]; !ok {
			out = append(out, EndpointChange{Kind: "ADDED", Method: strings.ToUpper(v.Method), Endpoint: normalizeEndpoint(v.Path), BusinessName: v.BusinessName, Explanation: "عملیات جدیدی به Swagger افزوده شده؛ ارتباط آن با این بیزنس باید جداگانه بررسی شود.", Evidence: k})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Evidence < out[j].Evidence })
	return out
}
func relevantServiceKeys(a map[string]any) map[string]string {
	seen := map[string]string{}
	for _, v := range asSlice(a["services"]) {
		s := anyMap(v)
		c := anyMap(s["effectiveContract"])
		method := pstr(c, "method")
		path := pstr(c, "endpoint")
		if method != "" && path != "" {
			seen[strings.ToUpper(method)+" "+normalizeEndpoint(path)] = pstr(s, "businessName")
		}
	}
	return seen
}
func (a *App) swaggerImpactForRun(run AnalysisRun, active SwaggerVersion, caches ...map[string]SwaggerSnapshot) (map[string]any, error) {
	a.store.mu.RLock()
	base := a.store.swaggerByIDLocked(run.SwaggerVersionID)
	var baseline SwaggerVersion
	if base != nil {
		baseline = *base
	}
	title := displayRunTitle(run, a.store.state.Businesses)
	a.store.mu.RUnlock()
	if base == nil {
		return nil, fmt.Errorf("نسخه مبنای Swagger تحلیل در تاریخچه پیدا نشد")
	}
	if _, err := os.Stat(baseline.Path); err != nil {
		return nil, fmt.Errorf("فایل نسخه مبنای Swagger دیگر موجود نیست")
	}
	if _, err := os.Stat(active.Path); err != nil {
		return nil, fmt.Errorf("فایل Swagger فعال موجود نیست")
	}
	same := baseline.Checksum != "" && baseline.Checksum == active.Checksum
	report := map[string]any{"runId": run.ID, "title": title, "businessId": run.BusinessID, "baselineVersion": baseline.VersionNo, "activeVersion": active.VersionNo, "baselineFilename": baseline.Filename, "activeFilename": active.Filename, "same": same, "affected": []EndpointChange{}, "newOperations": []EndpointChange{}, "changes": []EndpointChange{}, "missingEvidence": []string{}}
	if same {
		return report, nil
	}
	parse := parseSwaggerFile
	if len(caches) > 0 {
		cache := caches[0]
		parse = func(path string) (SwaggerSnapshot, error) {
			if snapshot, ok := cache[path]; ok {
				return snapshot, nil
			}
			snapshot, err := parseSwaggerFile(path)
			if err == nil {
				cache[path] = snapshot
			}
			return snapshot, err
		}
	}
	older, e := parse(baseline.Path)
	if e != nil {
		return nil, e
	}
	newer, e := parse(active.Path)
	if e != nil {
		return nil, e
	}
	changes := compareSnapshots(older, newer)
	used := relevantServiceKeys(run.Analysis)
	affected := []EndpointChange{}
	additions := []EndpointChange{}
	for _, ch := range changes {
		if ch.Kind == "ADDED" {
			additions = append(additions, ch)
			continue
		}
		if name, ok := used[ch.Evidence]; ok {
			ch.BusinessName = name
			affected = append(affected, ch)
		}
	}
	// New endpoints are not automatically linked to the old use case.
	report["changes"] = changes
	report["affected"] = affected
	report["newOperations"] = additions
	if len(used) == 0 {
		report["missingEvidence"] = []string{"سرویس‌های این تحلیل Endpoint قطعی ندارند؛ انتساب دقیق تغییرات ممکن نیست."}
	}
	return report, nil
}
func (a *App) handleAnalysisSwaggerImpact(w http.ResponseWriter, r *http.Request, u *User) {
	id, _ := strconv.Atoi(r.PathValue("id"))
	a.store.mu.RLock()
	p := a.store.runByIDLocked(id)
	if p == nil || !a.store.hasTeamAccessLocked(u.ID, u.Role, p.TeamID) {
		a.store.mu.RUnlock()
		jsonError(w, 404, "تحلیل پیدا نشد")
		return
	}
	run := *p
	active := a.store.currentSwaggerLocked(run.TeamID)
	var v SwaggerVersion
	if active != nil {
		v = *active
	}
	a.store.mu.RUnlock()
	if active == nil {
		jsonError(w, 409, "Swagger فعالی برای تیم وجود ندارد")
		return
	}
	result, err := a.swaggerImpactForRun(run, v)
	if err != nil {
		jsonError(w, 422, err.Error())
		return
	}
	var fieldComparisonLimited bool
	result["fieldChanges"] = a.swaggerImpactFieldsForRunV191(run, v, &fieldComparisonLimited)
	result["fieldComparisonLimited"] = fieldComparisonLimited
	result["swaggerTargets"] = a.swaggerTeamTargets(r, run.TeamID)
	if r.URL.Query().Get("format") == "csv" {
		writeSwaggerImpactCSVV191(w, []map[string]any{result}, fmt.Sprintf("analysis-swagger-impact-%d.csv", run.ID))
		return
	}
	jsonWrite(w, 200, result)
}
func (a *App) handleTeamSwaggerImpact(w http.ResponseWriter, r *http.Request, u *User) {
	id, _ := strconv.Atoi(r.PathValue("id"))
	a.store.mu.RLock()
	if !a.store.hasTeamAccessLocked(u.ID, u.Role, id) {
		a.store.mu.RUnlock()
		jsonError(w, 403, "عدم دسترسی")
		return
	}
	active := a.store.currentSwaggerLocked(id)
	var v SwaggerVersion
	if active != nil {
		v = *active
	}
	runs := []AnalysisRun{}
	for _, run := range a.store.state.Runs {
		if run.TeamID == id && !run.Archived && a.workspaceRunAllowed(u, run) && run.Status != "RUNNING" && run.Status != "QUEUED" {
			runs = append(runs, run)
		}
	}
	a.store.mu.RUnlock()
	if active == nil {
		jsonError(w, 409, "Swagger فعالی برای تیم وجود ندارد")
		return
	}
	// Keep UI response bounded; CSV export still covers the full eligible team.
	sort.Slice(runs, func(i, j int) bool { return runs[i].ID > runs[j].ID })
	totalEligible := len(runs)
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	if offset < 0 {
		offset = 0
	}
	if offset > len(runs) {
		offset = len(runs)
	}
	limit := 12
	if r.URL.Query().Get("limit") == "10" {
		limit = 10
	}
	if r.URL.Query().Get("format") != "csv" {
		end := offset + limit
		if end > len(runs) {
			end = len(runs)
		}
		runs = runs[offset:end]
	}
	result := []any{}
	links := a.swaggerTeamTargets(r, id)
	parsed := map[string]SwaggerSnapshot{}
	for _, run := range runs {
		value, err := a.swaggerImpactForRun(run, v, parsed)
		if err != nil {
			a.store.mu.RLock()
			title := displayRunTitle(run, a.store.state.Businesses)
			a.store.mu.RUnlock()
			result = append(result, map[string]any{"runId": run.ID, "title": title, "error": err.Error()})
			continue
		}
		value["swaggerTargets"] = links
		result = append(result, value)
	}
	if r.URL.Query().Get("format") == "csv" {
		fullReports := make([]map[string]any, 0, len(result))
		for _, report := range result {
			if m, ok := report.(map[string]any); ok {
				fullReports = append(fullReports, m)
			}
		}
		for i := range fullReports {
			for _, run := range runs {
				if fullReports[i]["runId"] == run.ID {
					var fieldComparisonLimited bool
					fullReports[i]["fieldChanges"] = a.swaggerImpactFieldsForRunV191(run, v, &fieldComparisonLimited)
					fullReports[i]["fieldComparisonLimited"] = fieldComparisonLimited
					break
				}
			}
		}
		writeSwaggerImpactCSVV191(w, fullReports, fmt.Sprintf("team-swagger-impact-%d.csv", id))
		return
	}
	jsonWrite(w, 200, map[string]any{"activeVersion": v.VersionNo, "analyses": result, "total": totalEligible, "offset": offset, "limit": limit, "hasMore": offset+len(result) < totalEligible})
}
