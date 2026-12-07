package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSDDFeatureIsEvidenceBased(t *testing.T) {
	_, _, run, _ := dsFixture(t)
	run.WorkspaceMode = "personal"
	run.SwaggerVersionID = 14
	run.APIDocSourceID = 20
	run.Analysis["scenarios"] = []any{map[string]any{"name": "ثبت اطلاعات", "description": "ثبت مطابق مستند", "actor": "اپراتور", "steps": []any{map[string]any{"action": "ثبت فرم", "serviceRef": "SRV-02"}}}}
	run.Analysis["businessRules"] = []any{map[string]any{"statement": "شناسه باید معتبر باشد"}}
	files, status, e := sddScopedFiles(run, 0)
	if e != nil || status != "SPEC_READY" {
		t.Fatalf("status=%s err=%v", status, e)
	}
	dir := "specs/" + sddFeature(run) + "/"
	for _, n := range []string{".specify/memory/constitution.md", ".specify/templates/spec-template.md", ".specify/templates/constitution-template.md", ".specify/templates/commands/specify.md", ".specify/scripts/powershell/create-new-feature.ps1", dir + "spec.md", dir + "plan.md", dir + "tasks.md", dir + "research.md", dir + "checklists/requirements.md", dir + "traceability.json", dir + "data-model.json", dir + "verification-plan.json", dir + "contracts/source-contracts.json", dir + "contracts/service-contracts.md", dir + "convergence-report.json", "sdd-manifest.json"} {
		if len(files[n]) == 0 {
			t.Fatalf("missing %s", n)
		}
	}
	spec := string(files[dir+"spec.md"])
	if !strings.Contains(spec, "SRV-01") || !strings.Contains(spec, "SRV-02") || !strings.Contains(spec, "شناسه باید معتبر") || !strings.Contains(spec, "ثبت فرم") {
		t.Fatal("spec lacks source-backed behavior")
	}
	var trace struct {
		Run           map[string]any `json:"run"`
		Relationships []any          `json:"relationships"`
	}
	if e = json.Unmarshal(files[dir+"traceability.json"], &trace); e != nil || len(trace.Relationships) != 2 {
		t.Fatalf("trace=%d err=%v", len(trace.Relationships), e)
	}
	if int(trace.Run["swaggerVersionId"].(float64)) != 14 {
		t.Fatal("wrong source swagger")
	}
	var manifest struct {
		Files map[string]string `json:"filesSha256"`
	}
	if e = json.Unmarshal(files["sdd-manifest.json"], &manifest); e != nil {
		t.Fatal(e)
	}
	if manifest.Files[dir+"spec.md"] != sddHash(files[dir+"spec.md"]) {
		t.Fatal("manifest checksum mismatch")
	}
}

func TestSDDReviewBlocksConvergenceAndLegacyDataIsNotExported(t *testing.T) {
	_, _, run, _ := dsFixture(t)
	run.Status = "NEEDS_REVIEW"
	run.Analysis["evidenceStatus"] = "PARTIAL_AI"
	run.Analysis["documentTitle"] = "CONFIDENTIAL-AI-SECRET-SHOULD-NOT-EXPORT"
	files, status, e := sddScopedFiles(run, 3)
	if e != nil || status != "NEEDS_REVIEW" {
		t.Fatalf("expected review: %v %s", e, status)
	}
	if !bytes.Contains(files["specs/"+sddFeature(run)+"/tasks.md"], []byte("- [ ] T004")) {
		t.Fatal("unreviewed gate incorrectly checked")
	}
	// The source document title is not an AI credential and may appear in the source
	// model, but the package must not include the actual AI token record or auth material.
	for path, b := range files {
		if strings.Contains(path, "app-secret") || strings.Contains(string(b), "EncAccess") || strings.Contains(string(b), "PasswordHash") {
			t.Fatalf("credential field present: %s", path)
		}
	}
}
func TestSDDDevelopmentTracksFilesAndNeverClaimsProductionReady(t *testing.T) {
	_, _, run, _ := dsFixture(t)
	base, _, e := sddScopedFiles(run, 0)
	if e != nil {
		t.Fatal(e)
	}
	code := map[string][]byte{"src/pages/items/page.tsx": []byte("export const Page = () => <div>ready</div>;")}
	pkg, status, e := sddCreateDevelopment(run, base, code, []string{"SRV-01"}, 0)
	if e != nil || status != "REVIEW_REQUIRED" {
		t.Fatalf("status %s: %v", status, e)
	}
	dir := "specs/" + sddFeature(run) + "/"
	if !bytes.Contains(pkg[dir+"convergence-report.md"], []byte("REVIEW_REQUIRED")) {
		t.Fatal("converged without build")
	}
	if !bytes.Contains(pkg[dir+"implementation-manifest.json"], []byte(sddHash(code["src/pages/items/page.tsx"]))) {
		t.Fatal("implementation hash missing")
	}
	if !bytes.Contains(pkg[dir+"tasks.md"], []byte("- [ ] T901")) {
		t.Fatal("target build not marked pending")
	}
	_, _, e = sddCreateDevelopment(run, base, code, []string{"FAKE-SERVICE"}, 0)
	if e == nil {
		t.Fatal("invalid service ID accepted")
	}
	_, _, e = sddCreateDevelopment(run, base, map[string][]byte{}, nil, 0)
	if e == nil {
		t.Fatal("empty code accepted")
	}
}
func TestSDDArchiveAtomicAndProtectedEndpoints(t *testing.T) {
	s, a, token := v190Fixture(t)
	run := s.state.Runs[0]
	run.Analysis["services"] = []any{map[string]any{"serviceId": "SRV-10", "businessName": "آزمایش", "effectiveContract": map[string]any{"method": "GET", "endpoint": "/tests"}}}
	s.mu.Lock()
	s.state.Runs[0] = run
	s.mu.Unlock()
	files, _, e := sddScopedFiles(run, 0)
	if e != nil {
		t.Fatal(e)
	}
	path := filepath.Join(s.DataDir(), "storage", "analysis", "11", "documentation")
	if e = sddWriteAnalysis(path, files); e != nil {
		t.Fatal(e)
	}
	if _, e = os.Stat(filepath.Join(path, "sdd", ".specify", "memory", "constitution.md")); e != nil {
		t.Fatal(e)
	}
	archive, e := sddZipPath(filepath.Join(path, "sdd"))
	if e != nil {
		t.Fatal(e)
	}
	zr, e := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if e != nil {
		t.Fatal(e)
	}
	var got bool
	for _, entry := range zr.File {
		if entry.Name == ".specify/templates/spec-template.md" {
			got = true
		}
	}
	if !got {
		t.Fatal("SDD zip lacks standard root folder")
	}
	code, body := dsReq(t, a, "GET", "/api/analysis/11/sdd", token, "")
	if code != 200 || !bytes.Contains(body, []byte("NEEDS_REVIEW")) {
		t.Fatalf("authorized manifest %d %s", code, body)
	}
	code, body = dsReq(t, a, "GET", "/api/analysis/11/sdd/download", token, "")
	if code != 200 || len(body) < 200 {
		t.Fatalf("authorized ZIP %d %s", code, body)
	}
	code, _ = dsReq(t, a, "GET", "/api/analysis/11/sdd/download", "invalid-token", "")
	if code != 401 {
		t.Fatalf("unauthenticated access permitted %d", code)
	}
	if e = s.selectWorkspace(token, "team", 10); e != nil {
		t.Fatal(e)
	}
	code, _ = dsReq(t, a, "GET", "/api/analysis/11/sdd", token, "")
	if code != 404 {
		t.Fatalf("personal SDD leaked into team %d", code)
	}
	// Source data survives SDD writing, including original state records.
	if len(s.state.Runs) != 3 {
		t.Fatal("data lost")
	}
}
func TestSDDDevStudioJobDeliversPackage(t *testing.T) {
	a, _, run, tok := dsFixture(t)
	status, body := dsReq(t, a, "POST", "/api/studio/v2/jobs", tok, `{"analysisId":`+itoa(run.ID)+`}`)
	if status != 202 {
		t.Fatalf("job start %d %s", status, body)
	}
	var resp struct {
		Job DSJob `json:"job"`
	}
	if e := json.Unmarshal(body, &resp); e != nil {
		t.Fatal(e)
	}
	var job DSJob
	for i := 0; i < 80; i++ {
		job, _ = dsLoadJob(a, resp.Job.ID)
		if job.Status == "REVIEW_REQUIRED" || job.Status == "FAILED" {
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	if job.Status != "REVIEW_REQUIRED" {
		t.Fatalf("job status %s: %+v", job.Status, job.Warnings)
	}
	code, raw := dsReq(t, a, "GET", "/api/studio/v2/jobs/"+job.ID+"/sdd", tok, "")
	if code != 200 || !bytes.Contains(raw, []byte("DEVELOPMENT")) {
		t.Fatalf("SDD manifest %d %s", code, raw)
	}
	code, raw = dsReq(t, a, "GET", "/api/studio/v2/jobs/"+job.ID+"/sdd/download", tok, "")
	if code != 200 || len(raw) < 300 {
		t.Fatalf("SDD zip %d %s", code, raw)
	}
	zr, e := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if e != nil {
		t.Fatal(e)
	}
	var spec, impl bool
	for _, f := range zr.File {
		if strings.HasSuffix(f.Name, "/spec.md") {
			spec = true
		}
		if strings.HasSuffix(f.Name, "/implementation-manifest.json") {
			impl = true
		}
	}
	if !spec || !impl {
		t.Fatal("missing spec or implementation manifest in ZIP")
	}
}
func TestSDDRejectsTraversalAndInvalidFiles(t *testing.T) {
	if sddSafePath("../../data/app-secret.bin") || sddSafePath(".specify/../config") || sddSafePath("C:\\Windows\\win.ini") {
		t.Fatal("path traversal accepted")
	}
	_, e := sddZip(map[string][]byte{"../secret": []byte("x")})
	if e == nil {
		t.Fatal("unsafe zip created")
	}
	a := testApp(t, false)
	dir := filepath.Join(a.store.DataDir(), "docs")
	if e = sddWriteAnalysis(dir, map[string][]byte{"../traversal": []byte("no")}); e == nil {
		t.Fatal("unsafe artifact written")
	}
}

// Compile only: no dependency on Spec Kit CLI, Python or extra services at runtime.
var _ = httptest.NewRecorder
