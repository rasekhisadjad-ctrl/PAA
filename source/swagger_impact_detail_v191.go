package main

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"sort"
)

// Only the services referenced by this analysis are flattened. A team can have
// thousands of unrelated endpoints; field-level impact must not expand them.
func (a *App) swaggerImpactFieldsForRunV191(run AnalysisRun, active SwaggerVersion, coverageLimited ...*bool) []SwaggerMonitorFieldChange {
	a.store.mu.RLock()
	baseline := a.store.swaggerByIDLocked(run.SwaggerVersionID)
	var old SwaggerVersion
	if baseline != nil {
		old = *baseline
	}
	a.store.mu.RUnlock()
	markLimited := func() {
		if len(coverageLimited) > 0 {
			*coverageLimited[0] = true
		}
	}
	if baseline == nil || old.Path == "" || active.Path == "" {
		markLimited()
		return []SwaggerMonitorFieldChange{}
	}
	if old.Checksum != "" && old.Checksum == active.Checksum {
		return []SwaggerMonitorFieldChange{}
	}
	oldBytes, err1 := os.ReadFile(old.Path)
	newBytes, err2 := os.ReadFile(active.Path)
	if err1 != nil || err2 != nil {
		markLimited()
		return []SwaggerMonitorFieldChange{}
	}
	var previous, current map[string]any
	if json.Unmarshal(oldBytes, &previous) != nil || json.Unmarshal(newBytes, &current) != nil {
		markLimited()
		return []SwaggerMonitorFieldChange{}
	}
	beforeOps, afterOps := swaggerOperationMap(previous), swaggerOperationMap(current)
	referenced := relevantServiceKeys(run.Analysis)
	keys := make([]string, 0, len(referenced))
	for key := range referenced {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	changes := make([]SwaggerMonitorFieldChange, 0)
	for _, op := range keys {
		older, oldOK := beforeOps[op]
		newer, newOK := afterOps[op]
		if !oldOK && !newOK {
			continue
		}
		if !oldOK {
			changes = append(changes, SwaggerMonitorFieldChange{Operation: op, Kind: "OPERATION_ADDED"})
			continue
		}
		if !newOK {
			changes = append(changes, SwaggerMonitorFieldChange{Operation: op, Kind: "OPERATION_REMOVED", Breaking: true})
			continue
		}
		rows, incomplete := diffSwaggerOperation(previous, current, op, older, newer)
		if incomplete {
			markLimited()
		}
		changes = append(changes, rows...)
	}
	return changes
}

// Shared CSV writer for the analyses affected by a Swagger release.
func writeSwaggerImpactCSVV191(w http.ResponseWriter, reports []map[string]any, filename string) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename))
	_, _ = w.Write([]byte{0xef, 0xbb, 0xbf})
	c := csv.NewWriter(w)
	_ = c.Write([]string{"Document title", "Analysis ID", "Service method + path", "Change type", "Field", "Before", "After", "Breaking"})
	for _, rep := range reports {
		title, _ := rep["title"].(string)
		id := fmt.Sprint(rep["runId"])
		fields, _ := rep["fieldChanges"].([]SwaggerMonitorFieldChange)
		if rep["fieldComparisonLimited"] == true || rep["error"] != nil {
			_ = c.Write([]string{swaggerReportCSVCell(title), id, "", "FIELD_COMPARISON_LIMITED", "", "", "", ""})
		} else if len(fields) == 0 {
			_ = c.Write([]string{swaggerReportCSVCell(title), id, "", "NO_FIELD_DIFF", "", "", "", ""})
		}
		for _, ch := range fields {
			breaking := "No"
			if ch.Breaking {
				breaking = "Yes"
			}
			_ = c.Write([]string{swaggerReportCSVCell(title), id, swaggerReportCSVCell(ch.Operation), ch.Kind, swaggerReportCSVCell(ch.Field), swaggerReportCSVCell(ch.Before), swaggerReportCSVCell(ch.After), breaking})
		}
	}
	c.Flush()
}
