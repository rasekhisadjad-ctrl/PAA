package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func dsFixture(t *testing.T) (*App, User, AnalysisRun, string) {
	t.Helper()
	a := testApp(t, false)
	a.store.mu.Lock()
	hash, salt := hashPasswordV4("testpass123")
	u := User{ID: a.store.nextIDLocked(), Email: "studio-test@example.test", FullName: "QA Studio", Role: "ADMIN", Active: true, PasswordScheme: "PBKDF2", PasswordHash: hash, Salt: salt, CreatedAt: nowISO()}
	a.store.state.Users = append(a.store.state.Users, u)
	team := Team{ID: a.store.nextIDLocked(), Name: "CCMS"}
	a.store.state.Teams = append(a.store.state.Teams, team)
	biz := BusinessNode{ID: a.store.nextIDLocked(), Name: "پروفایل", TeamID: team.ID, NodeType: "SUBMENU"}
	a.store.state.Businesses = append(a.store.state.Businesses, biz)
	s1 := map[string]any{"serviceId": "SRV-01", "businessName": "جست‌وجوی نمونه", "effectiveContract": map[string]any{"method": "GET", "endpoint": "/sample/items"}, "requestFields": []any{map[string]any{"technicalName": "code", "businessLabel": "کد", "effectiveContract": map[string]any{"dataType": "integer", "required": true}}}, "responseFields": []any{map[string]any{"technicalName": "description", "businessLabel": "شرح", "effectiveContract": map[string]any{"dataType": "string"}}}}
	s2 := map[string]any{"serviceId": "SRV-02", "businessName": "ثبت نمونه", "effectiveContract": map[string]any{"method": "POST", "endpoint": "/sample/items"}, "requestFields": []any{map[string]any{"technicalName": "title", "businessLabel": "عنوان", "effectiveContract": map[string]any{"dataType": "string", "required": true}}}, "responseFields": []any{map[string]any{"technicalName": "id", "businessLabel": "شناسه", "effectiveContract": map[string]any{"dataType": "integer"}}}}
	run := AnalysisRun{ID: a.store.nextIDLocked(), TeamID: team.ID, BusinessID: biz.ID, UserID: u.ID, Status: "COMPLETED", CreatedAt: nowISO(), Analysis: map[string]any{"documentTitle": "تست توسعه", "services": []any{s1, s2}}}
	a.store.state.Runs = append(a.store.state.Runs, run)
	tok := a.store.createSessionLocked(u.ID)
	if e := a.store.saveLocked(); e != nil {
		t.Fatal(e)
	}
	a.store.mu.Unlock()
	return a, u, run, tok
}
func dsReq(t *testing.T, a *App, method, path, token, payload string) (int, []byte) {
	t.Helper()
	r := httptest.NewRequest(method, path, bytes.NewBufferString(payload))
	r.Header.Set("Authorization", "Bearer "+token)
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	// Exercise retired job fixtures without publishing the legacy HTTP endpoints.
	if strings.HasPrefix(path, "/api/studio/") {
		legacy := http.NewServeMux()
		a.dsNextRoutes(legacy)
		legacy.ServeHTTP(w, r)
	} else {
		assistantFixtureHTTP(t, a, w, r)
	}
	return w.Code, w.Body.Bytes()
}
func TestDSV2SettingsAndIsolation(t *testing.T) {
	a, u, _, tok := dsFixture(t)
	before, e := os.ReadFile(filepath.Join(a.store.DataDir(), "state.json"))
	if e != nil {
		t.Fatal(e)
	}
	status, raw := dsReq(t, a, "GET", "/api/studio/v2/settings", tok, "")
	if status != 200 || !bytes.Contains(raw, []byte(`"autoDevelop":true`)) || !bytes.Contains(raw, []byte(`"statusScope":"BOTH"`)) {
		t.Fatalf("default settings: %d %s", status, raw)
	}
	input := `{"autoDevelop":false,"statusScope":"COMPLETED","rulesSource":"default","contractsSource":"default","componentsSource":"default","librariesSource":"default","gitMode":"MANUAL","gitProvider":"github","gitBase":"main"}`
	status, raw = dsReq(t, a, "PUT", "/api/studio/v2/settings", tok, input)
	if status != 200 {
		t.Fatalf("settings: %d %s", status, raw)
	}
	if dsReadSettings(a, u.ID).AutoDevelop {
		t.Fatal("preference not persisted")
	}
	after, _ := os.ReadFile(filepath.Join(a.store.DataDir(), "state.json"))
	if !bytes.Equal(before, after) {
		t.Fatal("settings changed stable analysis state")
	}
}
func TestDSV2AllMethodsGenerationPostmanAndMarkdown(t *testing.T) {
	a, u, run, tok := dsFixture(t)
	files, warnings, e := dsBuildAllFiles(a, run, nil, u.ID)
	if e != nil {
		t.Fatal(e)
	}
	if len(warnings) == 0 {
		t.Fatalf("unverified BFF must produce explicit warnings")
	}
	for _, need := range []string{"documentation/ALL_SERVICES.md", "postman/collection.json", "preview/index.html", "src/pages/items/items-page.tsx", "src/pages/items/add-items-modal.DEVELOPMENT.md"} {
		if len(files[need]) == 0 {
			t.Errorf("missing %s", need)
		}
	}
	page := files["src/pages/items/items-page.tsx"]
	if !bytes.Contains(page, []byte("<GenerativeTable<")) || !bytes.Contains(page, []byte("<FormGenerator<")) {
		t.Fatal("business page requires search form and table")
	}
	for path := range files {
		if strings.HasPrefix(path, "src/features/") || strings.Contains(path, "service-hook") || strings.Contains(path, "models.ts") {
			t.Fatalf("endpoint-first fragmentation returned: %s", path)
		}
	}
	if bytes.Contains(page, []byte("export interface")) || bytes.Contains(page, []byte("resultData.content")) {
		t.Fatal("generated page contains legacy interface or incorrect source-swagger response path")
	}
	var collection struct {
		Item []any `json:"item"`
	}
	if json.Unmarshal(files["postman/collection.json"], &collection) != nil || len(collection.Item) != 2 {
		t.Fatal("invalid postman collection")
	}
	first := anyMap(collection.Item[0])
	req := anyMap(first["request"])
	url := anyMap(req["url"])
	if len(asSlice(url["query"])) != 1 || anyMap(asSlice(url["query"])[0])["disabled"] != true {
		t.Fatal("GET query candidates must be explicit but disabled until parameter location is reviewed")
	}
	z, e := studioZip(files)
	if e != nil {
		t.Fatal(e)
	}
	r, e := zip.NewReader(bytes.NewReader(z), int64(len(z)))
	if e != nil || len(r.File) != len(files) {
		t.Fatal("invalid zip")
	}
	status, body := dsReq(t, a, "GET", "/api/studio/v2/analysis/"+itoa(run.ID)+"/markdown", tok, "")
	if status != 200 || !bytes.Contains(body, []byte("`POST /sample/items`")) {
		t.Fatalf("md %d %s", status, body)
	}
}
func TestDSV2ReviewConsentAndEdit(t *testing.T) {
	a, _, run, tok := dsFixture(t)
	a.store.mu.Lock()
	a.store.state.Runs[0].Status = "NEEDS_REVIEW"
	run.Status = "NEEDS_REVIEW"
	a.store.mu.Unlock()
	input := `{"analysisId":` + itoa(run.ID) + `,"serviceIds":[],"proceedWithReview":false}`
	status, _ := dsReq(t, a, "POST", "/api/studio/v2/jobs", tok, input)
	if status != 409 {
		t.Fatalf("review consent expected 409 got %d", status)
	}
	input = `{"analysisId":` + itoa(run.ID) + `,"proceedWithReview":true}`
	status, body := dsReq(t, a, "POST", "/api/studio/v2/jobs", tok, input)
	if status != 202 {
		t.Fatalf("job expected 202 got %d %s", status, body)
	}
	var r struct {
		Job DSJob `json:"job"`
	}
	_ = json.Unmarshal(body, &r)
	if r.Job.ID == "" {
		t.Fatal("missing job id")
	}
	var job DSJob
	for i := 0; i < 40; i++ {
		job, _ = dsLoadJob(a, r.Job.ID)
		if job.Status == "REVIEW_REQUIRED" || job.Status == "FAILED" {
			break
		}
		time.Sleep(35 * time.Millisecond)
	}
	if job.Status != "REVIEW_REQUIRED" {
		t.Fatalf("job not completed %s %+v", job.Status, job.Warnings)
	}
	path := "src/pages/items/items-page.tsx"
	prior, e := dsReadFileChecked(a, job, path)
	if e != nil {
		t.Fatal(e)
	}
	payload := map[string]any{"path": path, "content": string(prior) + "\n// local edit", "expectedHash": studioDigest(prior)}
	raw, _ := json.Marshal(payload)
	status, body = dsReq(t, a, "PATCH", "/api/studio/v2/jobs/"+job.ID+"/files", tok, string(raw))
	if status != 200 {
		t.Fatalf("edit failed: %d %s", status, body)
	}
	status, body = dsReq(t, a, "POST", "/api/studio/v2/jobs/"+job.ID+"/comments", tok, `{"file":"`+path+`","line":2,"text":"لطفاً اعتبارسنجی بررسی شود"}`)
	if status != 201 {
		t.Fatalf("comment failed %d %s", status, body)
	}
	status, body = dsReq(t, a, "POST", "/api/studio/v2/jobs/"+job.ID+"/handback", tok, `{"reason":"نیازمند بازبینی قانون کسب‌وکار"}`)
	if status != 200 || !strings.Contains(string(body), "analysisUrl") {
		t.Fatalf("handback failed %d %s", status, body)
	}
}
func TestDSV2PreventUnsafeResourceZip(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	f, _ := zw.Create("../evil.txt")
	f.Write([]byte("evil"))
	_ = zw.Close()
	if _, e := dsCheckZip(buf.Bytes()); e == nil {
		t.Fatal("zip traversal accepted")
	}
}

func TestDSBusinessBFFContractExplicitAndCorrect(t *testing.T) {
	a, u, run, _ := dsFixture(t)
	mapping := BFFMapping{BusinessID: run.BusinessID, Folder: "support-deposit-profile", Services: map[string]BFFService{
		"SRV-01": {Method: "GET", Endpoint: "/api/ccms/supportDepositProfile", ServiceExpression: "Services.SupportDepositProfile.SEARCH", ResultItemsPath: "resultData.items", ResultCountPath: "resultData.totalCount", Fields: []StudioField{{Name: "code", Label: "کد", Type: "number", Required: true}, {Name: "desc", Label: "شرح", Type: "string", Required: false}}, RequestFields: []StudioField{{Name: "code", Label: "کد", Type: "number"}}, RowKey: "code", PageNumberParam: "pageNumber", PageSizeParam: "pageSize"},
	}}
	if err := dsValidBFFMapping(mapping); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(mapping)
	hash := studioDigest(raw)
	id := "bff-mapping-" + hash[:16]
	folder := filepath.Join(dsSettingsDir(a), "resources", itoa(u.ID))
	if err := os.MkdirAll(folder, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, id), raw, 0600); err != nil {
		t.Fatal(err)
	}
	if err := dsPersist(dsResourcesPath(a), []DSResource{{ID: id, Kind: "bff-mapping", Owner: u.ID, Active: true, SHA256: hash}}); err != nil {
		t.Fatal(err)
	}
	files, _, err := dsBuildAllFiles(a, run, nil, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	page := string(files["src/pages/support-deposit-profile/support-deposit-profile-page.tsx"])
	if out := os.Getenv("PAA_TYPED_FIXTURE"); out != "" {
		dir := filepath.Join(out, "mapped")
		if e := os.MkdirAll(dir, 0755); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(filepath.Join(dir, "support-deposit-profile-page.tsx"), []byte(page), 0644); e != nil {
			t.Fatal(e)
		}
	}
	for _, s := range []string{"useGet<", "Services.SupportDepositProfile.SEARCH", "resultData?.items", "resultData?.totalCount", "type SupportDepositProfileRow"} {
		if !strings.Contains(page, s) {
			t.Fatalf("BFF page missing %s", s)
		}
	}
	for _, bad := range []string{"export interface", "resultData.content", "/sample/items", "src/features"} {
		if strings.Contains(page, bad) {
			t.Fatalf("source contract leaked into frontend: %s", bad)
		}
	}
}
func TestDSBFFValidationRejectsUnknownFrontendContracts(t *testing.T) {
	for _, m := range []BFFMapping{
		{BusinessID: 5, Services: map[string]BFFService{"S": {Method: "GET", Endpoint: "/api/ccms/a", ServiceExpression: "anything()", ResultItemsPath: "resultData.items"}}},
		{BusinessID: 5, Services: map[string]BFFService{"S": {Method: "GET", Endpoint: "/api/ccms/a", ServiceExpression: "Services.Test.SEARCH", ResultItemsPath: "resultData.content"}}},
	} {
		if dsValidBFFMapping(m) == nil {
			t.Fatal("unsafe BFF mapping accepted")
		}
	}
}
func TestDSBFFMappingsAreScopedPerBusiness(t *testing.T) {
	a, u, run, _ := dsFixture(t)
	ids := []int{run.BusinessID, run.BusinessID + 1000}
	var resources []DSResource
	for _, businessID := range ids {
		m := BFFMapping{BusinessID: businessID, Folder: "test-business", Services: map[string]BFFService{"SRV-01": {Method: "GET", Endpoint: "/api/x", ServiceExpression: "Services.Test.SEARCH", ResultItemsPath: "resultData.items", ResultCountPath: "resultData.totalCount", PageNumberParam: "pageNumber", PageSizeParam: "pageSize", RowKey: "code", RequestFields: []StudioField{{Name: "code", Type: "number"}}, Fields: []StudioField{{Name: "code", Type: "number"}}}}}
		raw, _ := json.Marshal(m)
		hash := studioDigest(raw)
		id := "bff-mapping-" + hash[:16]
		folder := filepath.Join(dsSettingsDir(a), "resources", itoa(u.ID))
		if err := os.MkdirAll(folder, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(folder, id), raw, 0600); err != nil {
			t.Fatal(err)
		}
		resources = append(resources, DSResource{ID: id, Kind: "bff-mapping", Owner: u.ID, Active: true, SHA256: hash})
	}
	if err := dsPersist(dsResourcesPath(a), resources); err != nil {
		t.Fatal(err)
	}
	for _, businessID := range ids {
		m, _ := dsBFFMappingFromResources(a, u.ID, businessID)
		if m.BusinessID != businessID {
			t.Fatalf("BFF mapping crossed business boundary %d", businessID)
		}
	}
}
