package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const sddBundleMaxBytes = 64 << 20

// Only explicit generation/edit/export calls use these routines. There is no
// startup, login, dashboard or periodic SDD worker.
func sddClone(model map[string]any) map[string]any {
	data, err := json.Marshal(model)
	if err != nil {
		return nil
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var out map[string]any
	if decoder.Decode(&out) != nil {
		return nil
	}
	return out
}

func sddRevisionKey(run AnalysisRun, open int) string {
	return sddHash(sddJSON(map[string]any{"schema": sddSchemaVersion, "analysis": run.Analysis, "presentationRevision": 2043, "analysisId": run.ID, "apiDocSourceId": run.APIDocSourceID, "swaggerVersionId": run.SwaggerVersionID, "mode": run.WorkspaceMode, "teamId": run.TeamID, "businessId": run.BusinessID, "status": run.Status, "reviewOpen": open}))
}
func sddEnrichAnalysis(files map[string][]byte, run AnalysisRun, open int) {
	dir := "specs/" + sddFeature(run) + "/"
	files["revision-input.json"] = sddJSON(map[string]any{"schemaVersion": sddSchemaVersion, "sourceFingerprint": sddRevisionKey(run, open), "reviewOpen": open})
	contracts := []map[string]any{}
	for _, s := range sddServices(run) {
		contracts = append(contracts, map[string]any{"serviceId": s["serviceId"], "businessName": s["businessName"], "effectiveContract": s["effectiveContract"], "requestFields": s["requestFields"], "responseFields": s["responseFields"], "sourceSwaggerOperationId": s["sourceSwaggerOperationId"], "provenance": "current normalized analysis; unknown/null values are unresolved, not fabricated Swagger facts"})
	}
	files[dir+"contracts/source-contracts.json"] = sddJSON(map[string]any{"analysisId": run.ID, "swaggerVersionId": run.SwaggerVersionID, "apiDocSourceId": run.APIDocSourceID, "services": contracts})
	// Preserve field/entity/rule structure rather than exporting counts alone.
	files[dir+"data-model.json"] = sddJSON(map[string]any{"services": contracts, "businessRules": run.Analysis["businessRules"], "uiFields": run.Analysis["uiFields"], "fieldMappings": run.Analysis["fieldMappings"], "dependencies": run.Analysis["dependencies"]})
	checks := []map[string]any{}
	requirements := []map[string]any{}
	for i, service := range sddServices(run) {
		id := fmt.Sprintf("FR-%03d", i+1)
		check := fmt.Sprintf("VC-%03d", i+1)
		checks = append(checks, map[string]any{"id": check, "requirement": id, "serviceId": service["serviceId"], "procedure": "Compare method, endpoint and every request/response field with current normalized analysis and its Swagger version; resolve missing or conflicting evidence before acceptance", "sourceHash": sddHash(sddJSON(service)), "targetBehaviorTest": "NOT_EXECUTED", "humanApproval": "NOT_INFERRED"})
		requirements = append(requirements, map[string]any{"id": id, "task": "T002", "source": fmt.Sprintf("analysis.services[%d]", i), "artifact": "contracts/source-contracts.json", "verification": check})
	}
	for i, rule := range asSlice(run.Analysis["businessRules"]) {
		requirements = append(requirements, map[string]any{"id": fmt.Sprintf("BR-%03d", i+1), "task": "T004", "source": fmt.Sprintf("analysis.businessRules[%d]", i), "sourceHash": sddHash(sddJSON(rule)), "verification": "source business-rule review; target acceptance NOT_EXECUTED"})
	}
	files[dir+"verification-plan.json"] = sddJSON(map[string]any{"checks": checks, "acceptanceScenarios": run.Analysis["scenarios"], "status": "TARGET_ACCEPTANCE_NOT_EXECUTED", "unknownPreconditions": "must be clarified from source; not supplied by the generator"})
	var trace map[string]any
	if json.Unmarshal(files[dir+"traceability.json"], &trace) == nil {
		for _, v := range asSlice(trace["relationships"]) {
			m := anyMap(v)
			if pstr(m, "requirement") != "" {
				m["task"] = "T002"
				m["artifact"] = "contracts/source-contracts.json"
				m["verification"] = map[string]any{"method": "deterministic source contract preservation", "targetAcceptance": "NOT_EXECUTED", "humanApproval": "NOT_INFERRED"}
			}
		}
		trace["requirements"] = requirements
		trace["verificationPlan"] = "verification-plan.json"
		trace["sourceFingerprint"] = sddRevisionKey(run, open)
		files[dir+"traceability.json"] = sddJSON(trace)
	}
}

// Validate an exact, bounded file set before any bytes enter an export. Symlinks
// are refused including directory links, and the manifest never hashes itself.
func sddReadBundle(root string) (map[string][]byte, error) {
	st, e := os.Lstat(root)
	if e != nil {
		return nil, e
	}
	if !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
		return nil, errors.New("unsafe SDD root")
	}
	files := map[string][]byte{}
	total := int64(0)
	e = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type()&os.ModeSymlink != 0 {
			return errors.New("SDD symlink refused")
		}
		if d.IsDir() {
			return nil
		}
		if len(files) >= 1000 {
			return errors.New("too many SDD files")
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if !sddSafePath(rel) {
			return errors.New("unsafe SDD member")
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() || info.Size() > 8<<20 {
			return errors.New("SDD file too large or nonregular")
		}
		total += info.Size()
		if total > sddBundleMaxBytes {
			return errors.New("SDD bundle too large")
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if len(data) > 8<<20 {
			return errors.New("SDD file grew beyond limit")
		}
		files[rel] = data
		return nil
	})
	if e != nil {
		return nil, e
	}
	if e := sddValidateMembers(files); e != nil {
		return nil, e
	}
	return files, nil
}
func sddValidateMembers(files map[string][]byte) error {
	if len(files) == 0 || len(files) > 1000 {
		return errors.New("SDD file count invalid")
	}
	total := 0
	for name, data := range files {
		if !sddSafePath(name) || len(data) > 8<<20 {
			return errors.New("SDD member invalid")
		}
		total += len(data)
		if total > sddBundleMaxBytes {
			return errors.New("SDD bundle too large")
		}
	}
	var manifest struct {
		Schema string            `json:"schemaVersion"`
		Files  map[string]string `json:"filesSha256"`
	}
	if e := json.Unmarshal(files["sdd-manifest.json"], &manifest); e != nil {
		return fmt.Errorf("invalid SDD manifest: %w", e)
	}
	if manifest.Schema == "" || len(manifest.Files) == 0 || len(manifest.Files) != len(files)-1 {
		return errors.New("SDD manifest membership mismatch")
	}
	for name, want := range manifest.Files {
		data, ok := files[name]
		if name == "sdd-manifest.json" || !sddSafePath(name) || !ok || sddHash(data) != want {
			return fmt.Errorf("SDD checksum mismatch: %s", name)
		}
	}
	return nil
}
func sddBundleCurrent(files map[string][]byte, run AnalysisRun, open int) bool {
	var revision struct {
		Fingerprint string `json:"sourceFingerprint"`
	}
	return json.Unmarshal(files["revision-input.json"], &revision) == nil && revision.Fingerprint == sddRevisionKey(run, open)
}
func (a *App) sddOpenReviewsLocked(id int) int {
	n := 0
	var hidden map[string]bool
	if run := a.store.runByIDLocked(id); run != nil { hidden = hiddenExampleConflictIDs(run.Analysis) }
	for _, r := range a.store.state.Reviews {
		if r.RunID == id && r.Status == "OPEN" && !hiddenExampleReview(r, hidden) {
			n++
		}
	}
	return n
}

// The development specification stays pinned to the original job. Rehashing an
// edited scaffold never silently swaps in a newer analysis or approves a build.
// Caller holds dsMu so edits and SDD exports see a consistent generated revision.
func (a *App) sddRefreshStudio(j DSJob) (map[string][]byte, error) {
	root := filepath.Join(dsJobDir(a, j.ID), "files")
	files, e := sddReadBundle(filepath.Join(root, "sdd"))
	if e != nil {
		return nil, e
	}
	var manifest map[string]any
	if e = json.Unmarshal(files["sdd-manifest.json"], &manifest); e != nil {
		return nil, e
	}
	feature := pstr(manifest, "feature")
	if feature == "" || !sddSafePath(feature) {
		return nil, errors.New("missing SDD feature")
	}
	dir := "specs/" + feature + "/"
	var implementation map[string]any
	if e = json.Unmarshal(files[dir+"implementation-manifest.json"], &implementation); e != nil {
		return nil, e
	}
	checks := map[string]string{}
	total := int64(0)
	e = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type()&os.ModeSymlink != 0 {
			return errors.New("source symlink refused")
		}
		if d.IsDir() {
			if path == filepath.Join(root, "sdd") {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if !strings.HasPrefix(rel, "src/") && !strings.HasSuffix(rel, ".md") {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() || info.Size() > 8<<20 {
			return errors.New("generated source too large")
		}
		total += info.Size()
		if total > sddBundleMaxBytes || len(checks) >= 1000 {
			return errors.New("generated source limit")
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		checks[filepath.ToSlash(rel)] = sddHash(raw)
		return nil
	})
	if e != nil {
		return nil, e
	}
	if len(checks) == 0 {
		return nil, errors.New("generated source missing")
	}
	if sddHash(sddJSON(implementation["generatedSourcesSha256"])) == sddHash(sddJSON(checks)) {
		return files, nil
	}
	implementation["generatedSourcesSha256"] = checks
	implementation["status"] = "REVIEW_REQUIRED"
	implementation["revisionReason"] = "source edited; target verification remains unexecuted"
	implementation["unverified"] = []string{"typecheck", "lint", "build", "behavior", "security", "human_approval"}
	files[dir+"implementation-manifest.json"] = sddJSON(implementation)
	files[dir+"convergence-report.json"] = sddJSON(map[string]any{"phase": "DEVELOPMENT", "status": "REVIEW_REQUIRED", "gaps": implementation["unverified"], "reason": implementation["revisionReason"], "generatedFiles": len(checks)})
	files[dir+"convergence-report.md"] = []byte("# Convergence Report\n\nStatus: REVIEW_REQUIRED\n\nGenerated source hashes reflect the edited revision. Source specification remains pinned to this job. Target build, behavior, security and human acceptance have not been executed by this refresh.\n")
	files[dir+"tasks.md"] = append(files[dir+"tasks.md"], []byte("\n## Edited revision\n\nCurrent hashes: `implementation-manifest.json`. Target verification gates T900–T903 remain open; editing does not complete them.\n")...)
	files = sddManifest(files, feature, "DEVELOPMENT", "REVIEW_REQUIRED", j.AnalysisID)
	if e = sddWriteAnalysis(root, files); e != nil {
		return nil, e
	}
	return files, nil
}

func sddInternalPath(path string) bool {
	return strings.HasPrefix(strings.ToLower(filepath.ToSlash(filepath.Clean(strings.ReplaceAll(path, "\\", "/")))), "sdd/")
}

// Export themes may change Markdown bytes. Keep the source bundle immutable on
// disk and describe the exact exported representation in its own manifest.
func sddStyledDevelopment(bundle, exported map[string][]byte, runID int) map[string][]byte {
	var manifest map[string]any
	_ = json.Unmarshal(bundle["sdd-manifest.json"], &manifest)
	feature := pstr(manifest, "feature")
	dir := "specs/" + feature + "/"
	var impl map[string]any
	_ = json.Unmarshal(bundle[dir+"implementation-manifest.json"], &impl)
	checks := anyMap(impl["generatedSourcesSha256"])
	changed := false
	for path, want := range checks {
		if data, ok := exported[path]; ok {
			hash := sddHash(data)
			if hash != fmt.Sprint(want) {
				checks[path] = hash
				changed = true
			}
		}
	}
	if !changed {
		return bundle
	}
	out := map[string][]byte{}
	for name, data := range bundle {
		out[name] = data
	}
	impl["generatedSourcesSha256"] = checks
	impl["representation"] = "export presentation variant; original job specification and unverified gates retained"
	out[dir+"implementation-manifest.json"] = sddJSON(impl)
	return sddManifest(out, feature, "DEVELOPMENT", "REVIEW_REQUIRED", runID)
}
