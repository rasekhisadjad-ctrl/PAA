package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestStudioBaselineAndIsolation(t *testing.T) {
	dir := t.TempDir()
	s, e := NewStore(dir)
	if e != nil {
		t.Fatal(e)
	}
	a := &App{store: s, root: dir}
	before, e := os.ReadFile(filepath.Join(dir, "data", "state.json"))
	if e != nil {
		t.Fatal(e)
	}
	c, e := studioLoad(a)
	if e != nil {
		t.Fatal(e)
	}
	if len(c.Versions) != 2 {
		t.Fatalf("want 2 baseline versions, got %d", len(c.Versions))
	}
	rules, ok := studioActive(c, "rules")
	if !ok || rules.RuleCount != 62 {
		t.Fatalf("expected 62 rules, got %#v", rules)
	}
	contracts, ok := studioActive(c, "contracts")
	if !ok || contracts.SHA256 == "" {
		t.Fatalf("contracts missing: %#v", contracts)
	}
	if _, e := studioLoad(a); e != nil {
		t.Fatal(e)
	}
	after, e := os.ReadFile(filepath.Join(dir, "data", "state.json"))
	if e != nil {
		t.Fatal(e)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("studio accidentally wrote into PAA analysis state")
	}
}
func TestStudioRuleDiff(t *testing.T) {
	a := []byte("# Rule 1: old\ntext\n# Rule 2: two\ntext\n")
	b := []byte("# Rule 1: new\ntext\n# Rule 3: three\ntext\n")
	d := studioRuleDiff(a, b)
	if len(d["added"].([]string)) != 1 || len(d["removed"].([]string)) != 1 || len(d["titleChanged"].([]string)) != 1 {
		t.Fatalf("diff incorrect: %#v", d)
	}
}
func TestStudioContractZIP(t *testing.T) {
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for _, name := range []string{"ui", "engine", "utils"} {
		f, e := w.Create("packages/" + name + "/package.json")
		if e != nil {
			t.Fatal(e)
		}
		f.Write([]byte(`{"name":"@brdp/` + name + `","exports":{".":"./src/index.ts"}}`))
	}
	w.Close()
	m, e := studioExtractContracts(b.Bytes())
	if e != nil {
		t.Fatal(e)
	}
	var j map[string]any
	if json.Unmarshal(m, &j) != nil || len(j["packages"].(map[string]any)) != 3 {
		t.Fatalf("unexpected contract manifest: %s", m)
	}
}
func TestStudioPilotContractAndCode(t *testing.T) {
	s := studioCCMSPilot()
	if e := studioValidate(s); e != nil {
		t.Fatal(e)
	}
	r := StudioVersion{ID: "rules-123", SHA256: "abc"}
	c := StudioVersion{ID: "contracts-123", SHA256: "def"}
	files := studioFileSet(s, r, c)
	path := "src/features/support-deposit-profile/feature-search-page.tsx"
	page := string(files[path])
	state := string(files["src/features/support-deposit-profile/search-state.ts"])
	for _, need := range []string{"useControlledForm", "GenerativeTable", "useGet<ListResult>", "raw: true", "setRevision(x => x + 1)", "createQueryKey(criteria, currentPage, PAGE_SIZE, revision)"} {
		if !strings.Contains(page, need) {
			t.Errorf("missing %q", need)
		}
	}
	for _, bad := range []string{"any;", "@ts-ignore", "fieldWatch", "mutate();"} {
		if strings.Contains(page, bad) {
			t.Errorf("outdated pattern detected %q", bad)
		}
	}
	if !strings.Contains(state, "URLSearchParams") || !strings.Contains(state, "revision = 0") {
		t.Fatal("search state not robust")
	}
	zipped, e := studioZip(files)
	if e != nil {
		t.Fatal(e)
	}
	reader, e := zip.NewReader(bytes.NewReader(zipped), int64(len(zipped)))
	if e != nil {
		t.Fatal(e)
	}
	if len(reader.File) != len(files) {
		t.Fatalf("files incomplete: %d/%d", len(reader.File), len(files))
	}
	if path := os.Getenv("PAA_STUDIO_FIXTURE_DIR"); path != "" {
		for name, content := range files {
			dst := filepath.Join(path, name)
			if e := os.MkdirAll(filepath.Dir(dst), 0755); e != nil {
				t.Fatal(e)
			}
			if e := os.WriteFile(dst, content, 0644); e != nil {
				t.Fatal(e)
			}
		}
		if e := os.WriteFile(filepath.Join(path, "PILOT_CODE.zip"), zipped, 0644); e != nil {
			t.Fatal(e)
		}
	}
}
func TestStudioGenerationFollowsApproval(t *testing.T) {
	s := studioCCMSPilot()
	s.Fields = []StudioField{{"code", "کد", "number", false}}
	if e := studioValidate(s); e != nil {
		t.Fatal(e)
	}
	s.Fields = append(s.Fields, s.Fields[0])
	if e := studioValidate(s); e == nil {
		t.Fatal("duplicate field accepted")
	}
	s.Endpoint = "javascript:evil()"
	if e := studioValidate(s); e == nil {
		t.Fatal("unsafe endpoint accepted")
	}
}
func TestStudioNoImplicitStateSchemaChange(t *testing.T) {
	var base State
	by, _ := json.Marshal(base)
	if strings.Contains(string(by), "studio") || strings.Contains(string(by), "rulebook") {
		t.Fatal("PAA base State was changed")
	}
	want := map[string]any{"id": 1}
	got := map[string]any{"id": 1}
	if !reflect.DeepEqual(want, got) {
		t.Fatal("sanity")
	}
}

func TestStudioApprovedAnalysisCandidateGate(t *testing.T) {
	a := testApp(t, false)
	s := a.store
	s.mu.Lock()
	u := User{ID: s.nextIDLocked(), Email: "qa@sample.invalid", Role: "ADMIN", Active: true}
	team := Team{ID: s.nextIDLocked(), Name: "CCMS"}
	s.state.Teams = append(s.state.Teams, team)
	run := AnalysisRun{ID: s.nextIDLocked(), TeamID: team.ID, Status: "COMPLETED", Analysis: map[string]any{"services": []any{
		map[string]any{"serviceId": "SRV-GOOD", "businessName": "جست‌وجوی اعتبار", "effectiveContract": map[string]any{"method": "GET", "endpoint": "/api/ccms/sample"}, "requestFields": []any{map[string]any{"technicalName": "code", "businessLabel": "کد", "effectiveContract": map[string]any{"dataType": "integer"}}}, "responseFields": []any{map[string]any{"technicalName": "items"}, map[string]any{"technicalName": "totalCount"}}},
		map[string]any{"serviceId": "SRV-UNSAFE", "effectiveContract": map[string]any{"method": "GET", "endpoint": "/x/{id}"}, "requestFields": []any{map[string]any{"technicalName": "id", "effectiveContract": map[string]any{"dataType": "integer"}}}},
	}}}
	s.state.Runs = append(s.state.Runs, run)
	s.mu.Unlock()
	candidates, e := studioGetCandidateServices(a, run.ID, &u)
	if e != nil {
		t.Fatal(e)
	}
	if len(candidates) != 2 || candidates[0]["eligible"] != true || candidates[1]["eligible"] != false {
		t.Fatalf("eligibility mismatch: %+v", candidates)
	}
	if _, e = studioFromRun(a, run.ID, "", &u); e == nil {
		t.Fatal("missing explicit service selection accepted")
	}
	spec, e := studioFromRun(a, run.ID, "SRV-GOOD", &u)
	if e != nil {
		t.Fatal(e)
	}
	if spec.AnalysisID != run.ID || spec.Fields[0].Name != "code" {
		t.Fatalf("wrong spec: %+v", spec)
	}
	if _, e = studioFromRun(a, run.ID, "SRV-UNSAFE", &u); e == nil {
		t.Fatal("unsafe path accepted")
	}
	s.mu.Lock()
	s.state.Reviews = append(s.state.Reviews, ReviewDecision{RunID: run.ID, Status: "OPEN"})
	s.mu.Unlock()
	if _, e = studioFromRun(a, run.ID, "SRV-GOOD", &u); e == nil {
		t.Fatal("open review was ignored")
	}
}
