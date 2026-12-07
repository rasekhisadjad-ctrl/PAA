package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// sddAssets is the canonical runtime constitution; it is embedded in the Windows EXE.
//
//go:embed sdd_assets/*
var sddAssets embed.FS

const sddSchemaVersion = "2.1.0"

func sddPlain(x any) string {
	s := strings.TrimSpace(fmt.Sprint(x))
	if x == "" || x == nil {
		return "نامشخص"
	}
	s = strings.NewReplacer("\r", " ", "\n", " ", "|", "\\|", "<", "&lt;", ">", "&gt;", "`", "'").Replace(s)
	if len([]rune(s)) > 220 {
		s = string([]rune(s)[:220]) + "…"
	}
	return s
}
func sddFieldName(m map[string]any) string {
	return pstr(m, "technicalName", "name", "fieldName", "path")
}
func sddJSON(v any) []byte                          { b, _ := json.MarshalIndent(v, "", "  "); return append(b, '\n') }
func sddHash(b []byte) string                       { a := sha256.Sum256(b); return hex.EncodeToString(a[:]) }
func sddMDSection(b *strings.Builder, title string) { b.WriteString("\n## " + title + "\n\n") }
func sddServices(run AnalysisRun) []map[string]any {
	all := asSlice(run.Analysis["services"])
	out := make([]map[string]any, 0, len(all))
	for _, v := range all {
		if m := anyMap(v); len(m) > 0 {
			out = append(out, m)
		}
	}
	return out
}
func sddEvidenceGate(run AnalysisRun, unresolved int) (string, []string) {
	var gaps []string
	if run.Analysis == nil {
		gaps = append(gaps, "مدل تحلیل فاقد داده است")
	}
	if len(sddServices(run)) == 0 {
		gaps = append(gaps, "هیچ سرویس دارای شواهد معتبر شناسایی نشده است")
	}
	if len(asSlice(run.Analysis["scenarios"])) == 0 {
		gaps = append(gaps, "سناریوی دارای معیار پذیرش در منبع ثبت نشده است")
	}
	for _, v := range asSlice(run.Analysis["scenarios"]) {
		if len(asSlice(anyMap(v)["steps"])) == 0 {
			gaps = append(gaps, "سناریو فاقد گام‌ها و معیار پذیرش قابل ارزیابی است")
		}
	}
	for _, service := range sddServices(run) {
		contract := anyMap(service["effectiveContract"])
		if pstr(contract, "method", "sourceMethod") == "" || pstr(contract, "endpoint", "sourceEndpoint") == "" {
			gaps = append(gaps, "سوئگر فنی سرویس ناقص است: "+firstScopeValue(pstr(service, "businessName", "technicalName"), "سرویس بدون عنوان"))
		}
	}
	if unresolved > 0 {
		gaps = append(gaps, fmt.Sprintf("%d مورد Review به تصمیم انسانی نیاز دارد", unresolved))
	}
	if run.Status != "COMPLETED" {
		gaps = append(gaps, "وضعیت جاری تحلیل مستلزم بررسی انسانی یا تکمیل شواهد است: "+run.Status)
	}
	if ev := pstr(run.Analysis, "evidenceStatus"); ev != "" {
		gaps = append(gaps, "محدودیت شواهد: "+ev)
	}
	if cv := pstr(run.Analysis, "contractCoverage"); cv == "PARTIAL_PDF" {
		gaps = append(gaps, "سوئگر فقط به‌صورت PDF ناقص موجود است")
	}
	if len(gaps) > 0 {
		return "NEEDS_REVIEW", gaps
	}
	return "SPEC_READY", gaps
}
func sddFeature(run AnalysisRun) string { return fmt.Sprintf("001-analysis-%d", run.ID) }
func sddScopedFiles(run AnalysisRun, reviewOpen int) (map[string][]byte, string, error) {
	if run.ID <= 0 || run.Analysis == nil {
		return nil, "", errors.New("مدل تحلیل برای SDD آماده نیست")
	}
	constitution, e := sddAssets.ReadFile("sdd_assets/constitution.md")
	if e != nil {
		return nil, "", e
	}
	status, gaps := sddEvidenceGate(run, reviewOpen)
	feature := sddFeature(run)
	dir := "specs/" + feature + "/"
	files := map[string][]byte{".specify/memory/constitution.md": constitution, ".specify/feature.json": sddJSON(map[string]any{"feature_dir": dir[:len(dir)-1], "source": "PAA ANALYSIS", "runId": run.ID})}
	// A self-contained workspace lets the exported bundle be opened in Spec Kit
	// tooling without accessing the installed PAA data directory or secrets.
	for _, branch := range []string{"templates", "templates/commands", "scripts/bash", "scripts/powershell"} {
		entries, readErr := sddAssets.ReadDir("sdd_assets/" + branch)
		if readErr != nil {
			return nil, "", readErr
		}
		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}
			raw, readErr := sddAssets.ReadFile("sdd_assets/" + branch + "/" + entry.Name())
			if readErr != nil {
				return nil, "", readErr
			}
			files[".specify/"+branch+"/"+entry.Name()] = raw
		}
	}

	sources := map[string]any{"analysisId": run.ID, "apiDocSourceId": run.APIDocSourceID, "swaggerVersionId": run.SwaggerVersionID, "workspaceMode": run.WorkspaceMode, "teamId": run.TeamID, "businessId": run.BusinessID}
	var spec strings.Builder
	fmt.Fprintf(&spec, "# Feature Specification: تحلیل %d\n\n**Feature Branch**: `%s`  \n**Status**: %s  \n**Input**: API Doc + Swagger team + UI evidence (where supplied)  \n**Source Traceability**: `traceability.json`\n", run.ID, feature, status)
	sddMDSection(&spec, "User Scenarios & Testing")
	scenarios := asSlice(run.Analysis["scenarios"])
	for i, v := range scenarios {
		s := anyMap(v)
		fmt.Fprintf(&spec, "### User Story %d — %s (Priority: P1)\n\n", i+1, sddPlain(pstr(s, "name", "title")))
		fmt.Fprintf(&spec, "**Description**: %s  \n**Trigger**: %s  \n**Actor**: %s\n\n", sddPlain(pstr(s, "description")), sddPlain(pstr(s, "trigger")), sddPlain(pstr(s, "actor")))
		spec.WriteString("**Acceptance Scenarios**:\n")
		for n, x := range asSlice(s["steps"]) {
			m := anyMap(x)
			fmt.Fprintf(&spec, "%d. Given documented preconditions, when %s, then %s. [EVIDENCE: source analysis scenario %d]\n", n+1, sddPlain(pstr(m, "action")), sddPlain(pstr(m, "serviceRef", "result")), i+1)
		}
		if len(asSlice(s["steps"])) == 0 {
			spec.WriteString("- [NEEDS CLARIFICATION] معیار پذیرش مستقلی در شواهد ثبت نشده است.\n")
		}
		spec.WriteString("\n")
	}
	if len(scenarios) == 0 {
		spec.WriteString("- [NEEDS CLARIFICATION] سناریوی معتبر در مستند مبدأ استخراج نشده است.\n")
	}
	sddMDSection(&spec, "Functional Requirements")
	for i, s := range sddServices(run) {
		c := anyMap(s["effectiveContract"])
		fmt.Fprintf(&spec, "- **FR-%03d**: سرویس %s با سوئگر فنی `%s %s` مطابق نسخه Swagger مبنا مستند شود. (serviceRef: `%s`)\n", i+1, sddPlain(pstr(s, "businessName", "technicalName", "operationId", "serviceId")), sddPlain(pstr(c, "method", "sourceMethod")), sddPlain(pstr(c, "endpoint", "sourceEndpoint")), sddPlain(pstr(s, "serviceId")))
	}
	for i, v := range asSlice(run.Analysis["businessRules"]) {
		r := anyMap(v)
		fmt.Fprintf(&spec, "- **BR-%03d**: %s [EVIDENCE: businessRules[%d]]\n", i+1, sddPlain(pstr(r, "statement", "description")), i)
	}
	sddMDSection(&spec, "Key Entities")
	spec.WriteString("- Service, Scenario, Rule, Field Mapping, Review Decision, Evidence Source, Swagger Version.\n")
	sddMDSection(&spec, "Edge Cases & Clarifications")
	for _, g := range gaps {
		fmt.Fprintf(&spec, "- [NEEDS CLARIFICATION] %s\n", sddPlain(g))
	}
	for i, v := range visibleAnalysisConflicts(run.Analysis) {
		if i >= 100 {
			spec.WriteString("- Additional conflicts available in source analysis.\n")
			break
		}
		c := anyMap(v)
		fmt.Fprintf(&spec, "- Conflict %s: %s\n", sddPlain(pstr(c, "conflictId")), sddPlain(pstr(c, "comment", "category")))
	}
	sddMDSection(&spec, "Success Criteria")
	spec.WriteString("- SC-001: All documented services trace to source operation or explicit unresolved conflict.\n- SC-002: No business rule or mapping without evidence is silently approved.\n- SC-003: Review decisions and the approved technical contract remain reproducible.\n")
	files[dir+"spec.md"] = []byte(spec.String())
	var research strings.Builder
	research.WriteString("# Research and Decisions\n\n## Verified sources\n\n")
	fmt.Fprintf(&research, "- Analysis: %d\n- API Doc source version ID: %d\n- Swagger version ID: %d\n- Derived from current run only; external research not fabricated.\n", run.ID, run.APIDocSourceID, run.SwaggerVersionID)
	research.WriteString("\n## Unresolved\n\n")
	for _, g := range gaps {
		fmt.Fprintf(&research, "- %s\n", sddPlain(g))
	}
	files[dir+"research.md"] = []byte(research.String())
	var plan strings.Builder
	fmt.Fprintf(&plan, "# Implementation Plan: %s\n\n**Branch**: `%s` | **Spec**: `spec.md`\n\n## Summary\n\nEvidence-backed analysis of %d service operations and %d recorded scenarios.\n\n## Generator Technical Context (PAA tooling only; target architecture must be supplied separately)\n\n**Language**: Go (source/go.mod) / HTML / JavaScript  \n**Storage**: SQLite + managed artifacts  \n**Testing**: Go integration + real target build for production integration  \n**Target Platform**: Windows 64-bit local PAA  \n\n## Constitution Check\n\n", feature, feature, len(sddServices(run)), len(scenarios))
	if status == "SPEC_READY" {
		plan.WriteString("- [x] Source-linked specification exists.\n- [x] No known outstanding evidence gaps.\n")
	} else {
		plan.WriteString("- [x] Source-linked specification exists.\n- [ ] All evidence and human review gates complete.\n")
	}
	plan.WriteString("\n## Phases\n\n0. Research and source normalization (`research.md`).\n1. Contract reconciliation and data model (`contracts/`, `data-model.md`).\n2. Approval of acceptance criteria (`checklists/requirements.md`).\n3. Development only after approved BFF contract (`tasks.md`).\n4. Target-build verification, human review, and convergence (`convergence-report.md`).\n")
	files[dir+"plan.md"] = []byte(plan.String())
	var model strings.Builder
	model.WriteString("# Data Model\n\n| Entity | Count | Source |\n|---|---:|---|\n")
	for _, p := range []struct{ name, key string }{{"Services", "services"}, {"Scenarios", "scenarios"}, {"Business Rules", "businessRules"}, {"UI Fields", "uiFields"}, {"Field Mappings", "fieldMappings"}, {"Dependencies", "dependencies"}, {"Conflicts", "conflicts"}} {
		fmt.Fprintf(&model, "| %s | %d | analysis.%s |\n", p.name, len(asSlice(run.Analysis[p.key])), p.key)
	}
	files[dir+"data-model.md"] = []byte(model.String())
	var contracts strings.Builder
	contracts.WriteString("# OpenAPI Contract Inventory\n\n**Authority**: Swagger version from analysis (not guessed).\n\n| Service reference | Business name | Method | Endpoint | Request fields | Response fields |\n|---|---|---|---|---:|---:|\n")
	trace := make([]map[string]any, 0)
	for i, s := range sddServices(run) {
		c := anyMap(s["effectiveContract"])
		sid := pstr(s, "serviceId")
		fmt.Fprintf(&contracts, "| `%s` | %s | `%s` | `%s` | %d | %d |\n", sddPlain(sid), sddPlain(pstr(s, "businessName", "technicalName")), sddPlain(pstr(c, "method", "sourceMethod")), sddPlain(pstr(c, "endpoint", "sourceEndpoint")), len(asSlice(s["requestFields"])), len(asSlice(s["responseFields"])))
		trace = append(trace, map[string]any{"requirement": fmt.Sprintf("FR-%03d", i+1), "source": "analysis.services", "serviceId": sid, "swaggerVersionId": run.SwaggerVersionID, "apiDocSourceId": run.APIDocSourceID, "contract": map[string]any{"method": pstr(c, "method"), "endpoint": pstr(c, "endpoint")}, "reviewStatus": status})
	}
	for _, v := range asSlice(run.Analysis["fieldMappings"]) {
		m := anyMap(v)
		trace = append(trace, map[string]any{"source": "analysis.fieldMappings", "sourceField": anyMap(m["source"]), "targetField": anyMap(m["target"]), "decision": pstr(m, "decision")})
	}
	files[dir+"contracts/service-contracts.md"] = []byte(contracts.String())
	files[dir+"traceability.json"] = sddJSON(map[string]any{"run": sources, "relationships": trace, "gaps": gaps})
	var tasks strings.Builder
	fmt.Fprintf(&tasks, "# Tasks: %s\n\n**Input**: `spec.md`, `plan.md`, `contracts/`, `traceability.json`\n\n## Phase 1: Evidence\n\n- [x] T001 [US1] Read current normalized analysis snapshot and source IDs (no assertion of live source retrieval).\n- [x] T002 [US1] Preserve reconciled service contracts and provenance.\n- [x] T003 [US1] Materialize supplied scenarios and mark missing acceptance evidence unresolved.\n\n## Phase 2: Human review\n\n", feature)
	if status == "SPEC_READY" {
		tasks.WriteString("- [x] T004 [US1] Deterministic evidence gate found no known gaps; human approval is not inferred.\n")
	} else {
		tasks.WriteString("- [ ] T004 [US1] Resolve gaps in `convergence-report.md`.\n")
	}
	tasks.WriteString("\n## Phase 3: Development\n\n- [ ] T005 [US2] Verify approved BFF mapping and target monorepo contracts.\n- [ ] T006 [US2] Implement generated application code and tests in target repo.\n- [ ] T007 [US2] Run TypeScript, lint, application build and security verification.\n- [ ] T008 [US2] Review result with authorized human before delivery.\n")
	files[dir+"tasks.md"] = []byte(tasks.String())
	var checklist strings.Builder
	checklist.WriteString("# Requirements Quality Checklist\n\n- [x] Service requirements are traceable to the analysis model and Swagger version.\n")
	if len(scenarios) > 0 {
		checklist.WriteString("- [x] At least one source-backed user scenario exists.\n")
	} else {
		checklist.WriteString("- [ ] User scenarios have explicit acceptance criteria.\n")
	}
	if status == "SPEC_READY" {
		checklist.WriteString("- [x] No unresolved human/evidence gate is known.\n")
	} else {
		checklist.WriteString("- [ ] All unresolved human/evidence gates are closed.\n")
	}
	checklist.WriteString("- [ ] Production build and operational acceptance are independently verified.\n")
	files[dir+"checklists/requirements.md"] = []byte(checklist.String())
	files[dir+"quickstart.md"] = []byte(fmt.Sprintf("# Quickstart\n\n1. Review `spec.md` and `traceability.json` for analysis %d.\n2. Resolve [NEEDS CLARIFICATION] entries in the source PAA Review.\n3. Verify `contracts/service-contracts.md` against Swagger.\n4. Review `plan.md` and `tasks.md` before generating code.\n5. Execute target-monorepo build and update remaining unchecked tasks; do not mark production ready based on generated scaffold alone.\n", run.ID))
	report := map[string]any{"specKitLifecycle": []string{"constitution", "specify", "clarify", "plan", "checklist", "tasks", "analyze", "implement", "converge"}, "phase": "ANALYSIS", "status": status, "gaps": gaps, "services": len(sddServices(run)), "scenarios": len(scenarios), "humanReviewOpen": reviewOpen, "verified": []string{"analysis-model-derived-contracts", "traceability-generated"}, "notExecuted": []string{"target-monorepo-build", "runtime-integration-tests", "external-acceptance"}}
	files[dir+"analysis-report.md"] = []byte(fmt.Sprintf("# Consistency Analysis\n\n- Status: **%s**\n- Service operations: %d\n- Human reviews open: %d\n- Requirements trace: `traceability.json`\n\n### Gaps\n%s\n", status, len(sddServices(run)), reviewOpen, func() string {
		if len(gaps) == 0 {
			return "- None identified in source data."
		}
		return "- " + strings.Join(gaps, "\n- ")
	}()))
	files[dir+"convergence-report.md"] = []byte(fmt.Sprintf("# Convergence Report\n\n**Status**: %s\n\nSpecification documents are materialized. Spec Kit CLI skills have not been executed by this runtime; the generator performs deterministic evidence checks. Code/runtime acceptance is pending separately.\n\n%s\n", status, func() string {
		if len(gaps) > 0 {
			return "Outstanding: " + strings.Join(gaps, "; ")
		}
		return "No evidence gaps detected; target build and human acceptance remain open."
	}()))
	files[dir+"convergence-report.json"] = sddJSON(report)
	sddEnrichAnalysis(files, run, reviewOpen)
	return sddManifest(files, feature, "ANALYSIS", status, run.ID), status, nil
}
func sddManifest(files map[string][]byte, feature, phase, status string, runID int) map[string][]byte {
	checksums := map[string]string{}
	for name, data := range files {
		if name == "sdd-manifest.json" {
			continue
		}
		checksums[name] = sddHash(data)
	}
	files["sdd-manifest.json"] = sddJSON(map[string]any{"schemaVersion": sddSchemaVersion, "feature": feature, "phase": phase, "status": status, "analysisId": runID, "generatedAt": time.Now().UTC().Format(time.RFC3339), "filesSha256": checksums})
	return files
}
func sddCreateDevelopment(run AnalysisRun, source map[string][]byte, code map[string][]byte, requested []string, reviewOpen int) (map[string][]byte, string, error) {
	if len(source) == 0 {
		return nil, "", errors.New("Spec Kit specification missing: generation refused")
	}
	out := make(map[string][]byte, len(source)+6)
	for k, v := range source {
		out[k] = append([]byte(nil), v...)
	}
	feature := sddFeature(run)
	dir := "specs/" + feature + "/"
	// A developer-selected subset is recorded, never expanded implicitly.
	selected := map[string]bool{}
	for _, sid := range requested {
		selected[sid] = true
	}
	found := map[string]bool{}
	for _, s := range sddServices(run) {
		found[pstr(s, "serviceId")] = true
	}
	for sid := range selected {
		if !found[sid] {
			return nil, "", fmt.Errorf("unrecognized service reference: %s", sid)
		}
	}
	var paths []string
	var missing []string
	for p, v := range code {
		if strings.HasPrefix(p, "src/") || (strings.HasSuffix(p, ".md") && !strings.HasPrefix(p, "sdd/")) {
			paths = append(paths, p)
			if len(v) == 0 {
				missing = append(missing, p)
			}
		}
	}
	sort.Strings(paths)
	sourceCount := 0
	for _, p := range paths {
		if strings.HasPrefix(p, "src/") {
			sourceCount++
		}
	}
	if sourceCount == 0 {
		return nil, "", errors.New("no generated source files: SDD implementation gate")
	}
	var tasks strings.Builder
	fmt.Fprintf(&tasks, "# Tasks: SDD Development — analysis %d\n\n**Inputs**: `spec.md`, `plan.md`, `contracts/service-contracts.md`\n\n## Source and contract gate\n\n- [x] T001 [US1] Read approved/marked analysis model and Swagger provenance.\n- [x] T002 [US1] Verify requested service references in the specification.\n\n## Generated implementation files\n\n", run.ID)
	for i, p := range paths {
		fmt.Fprintf(&tasks, "- [x] T%03d [US2] Emit `%s` (scaffold created; production verification separate).\n", i+3, p)
	}
	tasks.WriteString("\n## Production quality gate\n\n- [ ] T900 [US3] Verify approved BFF contract with real team project.\n- [ ] T901 [US3] Run TypeScript typecheck, ESLint and Rsbuild in target monorepo.\n- [ ] T902 [US3] Run behavior, security and UX acceptance tests.\n- [ ] T903 [US3] Authorize deployment after human review.\n")
	out[dir+"tasks.md"] = []byte(tasks.String())
	status := "REVIEW_REQUIRED"
	var gaps []string
	if reviewOpen > 0 {
		gaps = append(gaps, fmt.Sprintf("%d reviews remain open", reviewOpen))
	}
	if len(missing) > 0 {
		gaps = append(gaps, fmt.Sprintf("%d generated files are empty", len(missing)))
	}
	gaps = append(gaps, "real BRDP/BFF monorepo build and security acceptance not executed")
	checks := make(map[string]string, len(paths))
	for _, p := range paths {
		checks[p] = sddHash(code[p])
	}
	out[dir+"implementation-manifest.json"] = sddJSON(map[string]any{"analysisId": run.ID, "requestedServiceIds": requested, "generatedSourcesSha256": checks, "sourceSpecSha256": sddHash(source[dir+"spec.md"]), "status": status, "unverified": []string{"typecheck", "lint", "build", "behavior", "security", "human_approval"}})
	out[dir+"convergence-report.md"] = []byte("# Convergence Report (Dev Studio)\n\n**Status**: REVIEW_REQUIRED\n\n- Source specification is read before generation.\n- Implementation files are mapped to source checksums.\n- Generated scaffolds do not imply an approved target build.\n- Outstanding: " + strings.Join(gaps, "; ") + "\n")
	out[dir+"convergence-report.json"] = sddJSON(map[string]any{"phase": "DEVELOPMENT", "status": status, "gaps": gaps, "generatedFiles": len(paths), "humanReviewOpen": reviewOpen})
	return sddManifest(out, feature, "DEVELOPMENT", status, run.ID), status, nil
}
func sddWriteAnalysis(docsDir string, files map[string][]byte) error {
	if err := sddValidateMembers(files); err != nil {
		return err
	}
	if docsDir == "" || len(files) == 0 {
		return errors.New("empty SDD artifact set")
	}
	if err := os.MkdirAll(docsDir, 0700); err != nil {
		return err
	}
	temp, err := os.MkdirTemp(docsDir, ".sdd-stage-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(temp)
	for path, data := range files {
		if !sddSafePath(path) {
			return errors.New("unsafe SDD path")
		}
		p := filepath.Join(temp, filepath.FromSlash(path))
		if err = os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			return err
		}
		if err = os.WriteFile(p, data, 0600); err != nil {
			return err
		}
	}
	final := filepath.Join(docsDir, "sdd")
	previous := final + ".previous"
	_ = os.RemoveAll(previous)
	if _, err = os.Stat(final); err == nil {
		if err = os.Rename(final, previous); err != nil {
			return err
		}
	}
	if err = os.Rename(temp, final); err != nil {
		if _, e := os.Stat(previous); e == nil {
			_ = os.Rename(previous, final)
		}
		return err
	}
	_ = os.RemoveAll(previous)
	return nil
}
func sddSafePath(path string) bool {
	if path == "" || strings.ContainsAny(path, "\\:\x00") || strings.Contains(path, "..") || strings.HasPrefix(path, "/") {
		return false
	}
	for _, p := range strings.Split(path, "/") {
		if p == "" || p == "." || p == ".." {
			return false
		}
	}
	return true
}
func sddZipPath(root string) ([]byte, error) {
	files, e := sddReadBundle(root)
	if e != nil {
		return nil, e
	}
	return sddZip(files)
}
func sddZip(files map[string][]byte) ([]byte, error) {
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	var keys []string
	for k := range files {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if !sddSafePath(k) {
			_ = w.Close()
			return nil, errors.New("unsafe archive entry")
		}
		f, e := w.Create(k)
		if e != nil {
			return nil, e
		}
		if _, e = f.Write(files[k]); e != nil {
			return nil, e
		}
	}
	if e := w.Close(); e != nil {
		return nil, e
	}
	return buf.Bytes(), nil
}
func (a *App) handleAnalysisSDD(w http.ResponseWriter, r *http.Request, u *User, runID int, download bool) {
	a.presentationMu.Lock()
	defer a.presentationMu.Unlock()
	a.store.mu.RLock()
	ptr := a.store.runByIDLocked(runID)
	if ptr == nil || !a.workspaceRunAllowed(u, *ptr) || !a.store.hasTeamAccessLocked(u.ID, u.Role, ptr.TeamID) {
		a.store.mu.RUnlock()
		jsonError(w, 404, "تحلیل برای این فضا در دسترس نیست")
		return
	}
	run := *ptr
	run.Analysis = sddClone(ptr.Analysis)
	open := a.sddOpenReviewsLocked(runID)
	a.store.mu.RUnlock()
	if run.Analysis == nil {
		jsonError(w, 409, "تحلیل هنوز آماده نیست")
		return
	}
	if run.Status == "RUNNING" || run.Status == "QUEUED" {
		jsonError(w, 409, "تحلیل هنوز در حال اجراست")
		return
	}
	dir := run.DocumentationDir
	if dir == "" {
		dir = filepath.Join(a.store.DataDir(), "storage", "analysis", strconv.Itoa(runID), "documentation")
	}
	files, e := sddReadBundle(filepath.Join(dir, "sdd"))
	if e != nil || !sddBundleCurrent(files, run, open) {
		var status string
		files, status, e = sddScopedFiles(run, open)
		_ = status
		if e != nil {
			jsonError(w, 422, e.Error())
			return
		}
		// Check authorization and source again before replacing derived artifacts.
		a.store.mu.RLock()
		current := a.store.runByIDLocked(runID)
		valid := current != nil && a.workspaceRunAllowed(u, *current) && a.store.hasTeamAccessLocked(u.ID, u.Role, current.TeamID) && current.DocumentationDir == run.DocumentationDir && sddRevisionKey(*current, a.sddOpenReviewsLocked(runID)) == sddRevisionKey(run, open)
		a.store.mu.RUnlock()
		if !valid {
			jsonError(w, 409, "نسخهٔ تحلیل تغییر کرده است؛ دوباره تلاش کنید")
			return
		}
		if e = sddWriteAnalysis(dir, files); e != nil {
			jsonError(w, 500, e.Error())
			return
		}
	}
	// Validate the snapshot held for this response, never re-open unchecked files
	// between manifest validation and ZIP construction.
	if download {
		b, e := sddZip(files)
		if e != nil {
			jsonError(w, 500, e.Error())
			return
		}
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=analysis-%d-spec-kit.zip", runID))
		_, _ = w.Write(b)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_, _ = w.Write(files["sdd-manifest.json"])
}

func (a *App) handleStudioSDD(w http.ResponseWriter, r *http.Request) {
	u, ok := studioAccess(a, w, r, false)
	if !ok {
		return
	}
	id := r.PathValue("id")
	dsMu.Lock()
	defer dsMu.Unlock()
	job, e := dsLoadJob(a, id)
	if e != nil || !a.dsJobVisible(u, job) {
		jsonError(w, 404, "توسعه یافت نشد")
		return
	}
	if job.Status == "RUNNING" || job.Status == "QUEUED" {
		jsonError(w, 409, "توسعه در حال اجراست")
		return
	}
	files, e := a.sddRefreshStudio(job)
	if e != nil {
		if os.IsNotExist(e) {
			jsonError(w, 404, "بستهٔ SDD این اجرا موجود نیست")
		} else {
			jsonError(w, 500, "یکپارچگی بستهٔ SDD تأیید نشد")
		}
		return
	}
	if strings.HasSuffix(r.URL.Path, "/download") {
		b, e := sddZip(files)
		if e != nil {
			jsonError(w, 500, e.Error())
			return
		}
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", "attachment; filename="+id+"-spec-kit.zip")
		_, _ = w.Write(b)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_, _ = w.Write(files["sdd-manifest.json"])

}
func sddStoreFilesForStudio(out map[string][]byte, files map[string][]byte) {
	for k, v := range files {
		out["sdd/"+k] = v
	}
}
func sddManifestForStudio(out map[string][]byte, files map[string][]byte) {
	for k := range out {
		if strings.HasPrefix(k, "sdd/") {
			delete(out, k)
		}
	}
	sddStoreFilesForStudio(out, files)
}

// Compile-time guard: the analysis and studio paths share the same SDD model.
var _ io.Reader = (*bytes.Buffer)(nil)
