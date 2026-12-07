package main

// BRDP Development Studio v2 is an additive downstream component.
// It NEVER mutates AnalysisRun, Analysis Model, business sources or team Swagger.
// It persists its own settings, drafts, annotations and jobs below data/devstudio/v2.

import (
	"archive/zip"
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type DSSettings struct {
	AutoDevelop       bool   `json:"autoDevelop"`
	StatusScope       string `json:"statusScope"` // BOTH, COMPLETED, NEEDS_REVIEW
	RulesSource       string `json:"rulesSource"` // default/custom
	ContractsSource   string `json:"contractsSource"`
	ComponentsSource  string `json:"componentsSource"`
	LibrariesSource   string `json:"librariesSource"`
	AutoRefresh       bool   `json:"autoRefresh"`
	GitMode           string `json:"gitMode"` // MANUAL or AUTO; AUTO requires configured/approved provider
	GitProvider       string `json:"gitProvider"`
	GitRepo           string `json:"gitRepo"`
	GitBase           string `json:"gitBase"`
	GitTokenEncrypted string `json:"gitTokenEncrypted,omitempty"`
}

func dsDefaults() DSSettings {
	return DSSettings{AutoDevelop: true, StatusScope: "BOTH", RulesSource: "default", ContractsSource: "default", ComponentsSource: "default", LibrariesSource: "default", AutoRefresh: true, GitMode: "MANUAL", GitProvider: "github", GitBase: "main"}
}
func dsSettingsDir(a *App) string { return filepath.Join(studioDir(a), "v2") }
func dsSettingsPath(a *App, id int) string {
	return filepath.Join(dsSettingsDir(a), "settings", fmt.Sprintf("user-%d.json", id))
}
func dsReadSettings(a *App, id int) DSSettings {
	s := dsDefaults()
	b, e := os.ReadFile(dsSettingsPath(a, id))
	if e == nil {
		_ = json.Unmarshal(b, &s)
	}
	// Default must not be overridden by a zero-value/invalid setting from old clients.
	if s.StatusScope != "BOTH" && s.StatusScope != "COMPLETED" && s.StatusScope != "NEEDS_REVIEW" {
		s.StatusScope = "BOTH"
	}
	for _, v := range []*string{&s.RulesSource, &s.ContractsSource, &s.ComponentsSource, &s.LibrariesSource} {
		if *v != "default" && *v != "custom" {
			*v = "default"
		}
	}
	if s.GitMode != "AUTO" {
		s.GitMode = "MANUAL"
	}
	if s.GitBase == "" {
		s.GitBase = "main"
	}
	return s
}
func dsSafeSettings(s DSSettings) DSSettings { s.GitTokenEncrypted = ""; return s }
func (a *App) dsSettingsGet(w http.ResponseWriter, r *http.Request) {
	u, ok := studioAccess(a, w, r, false)
	if !ok {
		return
	}
	jsonWrite(w, 200, dsSafeSettings(dsReadSettings(a, u.ID)))
}
func (a *App) dsSettingsPut(w http.ResponseWriter, r *http.Request) {
	u, ok := studioAccess(a, w, r, false)
	if !ok {
		return
	}
	old := dsReadSettings(a, u.ID)
	var in struct {
		AutoDevelop      *bool  `json:"autoDevelop"`
		StatusScope      string `json:"statusScope"`
		RulesSource      string `json:"rulesSource"`
		ContractsSource  string `json:"contractsSource"`
		ComponentsSource string `json:"componentsSource"`
		LibrariesSource  string `json:"librariesSource"`
		AutoRefresh      *bool  `json:"autoRefresh"`
		GitMode          string `json:"gitMode"`
		GitProvider      string `json:"gitProvider"`
		GitRepo          string `json:"gitRepo"`
		GitBase          string `json:"gitBase"`
		GitToken         string `json:"gitToken"`
	}
	if decodeJSON(r, &in) != nil {
		jsonError(w, 400, "تنظیمات نامعتبر است")
		return
	}
	if in.StatusScope != "BOTH" && in.StatusScope != "COMPLETED" && in.StatusScope != "NEEDS_REVIEW" {
		jsonError(w, 422, "وضعیت مستندات نامعتبر است")
		return
	}
	for _, v := range []string{in.RulesSource, in.ContractsSource, in.ComponentsSource, in.LibrariesSource} {
		if v != "default" && v != "custom" {
			jsonError(w, 422, "منبع قوانین یا کتابخانه‌ها نامعتبر است")
			return
		}
	}
	if in.GitMode != "MANUAL" && in.GitMode != "AUTO" {
		jsonError(w, 422, "حالت Git نامعتبر است")
		return
	}
	if in.GitProvider != "github" {
		jsonError(w, 422, "در این نسخه فقط GitHub REST برای ساخت Pull Request پشتیبانی می‌شود؛ در سایر Gitها از خروجی دستی استفاده کنید")
		return
	}
	if in.GitRepo != "" && !regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`).MatchString(in.GitRepo) {
		jsonError(w, 422, "مخزن GitHub باید به‌شکل owner/repo وارد شود")
		return
	}
	if in.AutoDevelop != nil {
		old.AutoDevelop = *in.AutoDevelop
	}
	old.StatusScope = in.StatusScope
	old.RulesSource = in.RulesSource
	old.ContractsSource = in.ContractsSource
	old.ComponentsSource = in.ComponentsSource
	old.LibrariesSource = in.LibrariesSource
	if in.AutoRefresh != nil {
		old.AutoRefresh = *in.AutoRefresh
	}
	old.GitMode = in.GitMode
	old.GitProvider = in.GitProvider
	old.GitRepo = in.GitRepo
	old.GitBase = in.GitBase
	if in.GitToken != "" {
		enc, e := a.encryptSecret(in.GitToken)
		if e != nil {
			jsonError(w, 500, "امکان ذخیره امن توکن Git وجود ندارد")
			return
		}
		old.GitTokenEncrypted = enc
	}
	if e := dsPersist(dsSettingsPath(a, u.ID), old); e != nil {
		jsonError(w, 500, e.Error())
		return
	}
	jsonWrite(w, 200, dsSafeSettings(old))
}
func dsPersist(path string, val any) error {
	b, e := json.MarshalIndent(val, "", "  ")
	if e != nil {
		return e
	}
	return studioWriteAtomic(path, b)
}

type DSResource struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	Name      string `json:"name"`
	SHA256    string `json:"sha256"`
	Owner     int    `json:"owner"`
	CreatedAt string `json:"createdAt"`
	Files     int    `json:"files"`
	Active    bool   `json:"active"`
}

func dsResourcesPath(a *App) string { return filepath.Join(dsSettingsDir(a), "resources.json") }
func dsResources(a *App) []DSResource {
	var list []DSResource
	b, e := os.ReadFile(dsResourcesPath(a))
	if e == nil {
		_ = json.Unmarshal(b, &list)
	}
	return list
}

var dsPathRX = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.\-/]{0,210}$`)

func dsCheckZip(raw []byte) (int, error) {
	z, e := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if e != nil {
		return 0, errors.New("ZIP معتبر نیست")
	}
	n := 0
	var size uint64
	for _, f := range z.File {
		if f.FileInfo().IsDir() {
			continue
		}
		n++
		size += f.UncompressedSize64
		if n > 2000 || size > 100<<20 {
			return 0, errors.New("فایل‌های داخل ZIP بیش از حد مجاز هستند")
		}
		p := strings.ReplaceAll(f.Name, "\\", "/")
		if !dsPathRX.MatchString(p) || strings.Contains(p, "../") || strings.HasPrefix(p, "/") {
			return 0, errors.New("مسیر ناامن در ZIP")
		}
	}
	if n == 0 {
		return 0, errors.New("ZIP خالی است")
	}
	return n, nil
}
func (a *App) dsResourceUpload(w http.ResponseWriter, r *http.Request) {
	u, ok := studioAccess(a, w, r, false)
	if !ok {
		return
	}
	kind := r.PathValue("kind")
	if kind != "rules" && kind != "contracts" && kind != "components" && kind != "libraries" && kind != "bff-mapping" {
		jsonError(w, 400, "دسته منبع معتبر نیست")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 20<<20)
	if r.ParseMultipartForm(20<<20) != nil {
		jsonError(w, 413, "حداکثر حجم فایل ۲۰ مگابایت است")
		return
	}
	f, h, e := r.FormFile("file")
	if e != nil {
		jsonError(w, 400, "فایلی انتخاب نشده است")
		return
	}
	defer f.Close()
	raw, e := io.ReadAll(io.LimitReader(f, 20<<20))
	if e != nil {
		jsonError(w, 400, "خواندن فایل ممکن نیست")
		return
	}
	name := filepath.Base(h.Filename)
	bffBusinessID := 0
	files := 1
	if kind == "rules" {
		if !strings.HasSuffix(strings.ToLower(name), ".md") || len(studioRuleTitles(raw)) == 0 {
			jsonError(w, 422, "فایل قوانین باید Markdown شامل Ruleهای معتبر باشد")
			return
		}
	} else if kind == "bff-mapping" {
		if !strings.HasSuffix(strings.ToLower(name), ".json") {
			jsonError(w, 422, "نگاشت BFF باید فایل JSON معتبر باشد")
			return
		}
		var mapping BFFMapping
		if json.Unmarshal(raw, &mapping) != nil || dsValidBFFMapping(mapping) != nil {
			jsonError(w, 422, "ساختار نگاشت BFF نامعتبر است. Business ID، Service ID، Endpoint و Services Expression تأییدشده را وارد کنید.")
			return
		}
		bffBusinessID = mapping.BusinessID
	} else {
		files, e = dsCheckZip(raw)
		if e != nil {
			jsonError(w, 422, e.Error())
			return
		}
	}
	hash := studioDigest(raw)
	id := fmt.Sprintf("%s-%s", kind, hash[:16])
	dsMu.Lock()
	defer dsMu.Unlock()
	list := dsResources(a)
	for _, v := range list {
		if v.ID == id && v.Owner == u.ID {
			jsonWrite(w, 200, v)
			return
		}
	}
	item := DSResource{ID: id, Kind: kind, Name: name, SHA256: hash, Owner: u.ID, CreatedAt: nowISO(), Files: files, Active: true}
	if e = studioWriteAtomic(filepath.Join(dsSettingsDir(a), "resources", strconv.Itoa(u.ID), id), raw); e != nil {
		jsonError(w, 500, e.Error())
		return
	}
	for i := range list {
		if list[i].Owner != u.ID || list[i].Kind != kind {
			continue
		}
		if kind == "bff-mapping" {
			older, err := os.ReadFile(filepath.Join(dsSettingsDir(a), "resources", strconv.Itoa(u.ID), list[i].ID))
			if err != nil {
				continue
			}
			var prior BFFMapping
			if json.Unmarshal(older, &prior) != nil || prior.BusinessID != bffBusinessID {
				continue
			}
		}
		list[i].Active = false
	}
	list = append(list, item)
	if e = dsPersist(dsResourcesPath(a), list); e != nil {
		jsonError(w, 500, e.Error())
		return
	}
	jsonWrite(w, 201, item)
}
func (a *App) dsResourceList(w http.ResponseWriter, r *http.Request) {
	u, ok := studioAccess(a, w, r, false)
	if !ok {
		return
	}
	dsMu.Lock()
	defer dsMu.Unlock()
	var items []DSResource
	for _, x := range dsResources(a) {
		if x.Owner == u.ID {
			items = append(items, x)
		}
	}
	jsonWrite(w, 200, map[string]any{"resources": items})
}

type DSLog struct {
	At       string `json:"at"`
	Step     string `json:"step"`
	Message  string `json:"message"`
	Progress int    `json:"progress"`
}
type DSJob struct {
	ID                string                `json:"id"`
	Owner             int                   `json:"owner"`
	AnalysisID        int                   `json:"analysisId"`
	TeamID            int                   `json:"teamId"`
	BusinessID        int                   `json:"businessId"`
	ServiceIDs        []string              `json:"serviceIds"`
	Status            string                `json:"status"`
	Progress          int                   `json:"progress"`
	Step              string                `json:"step"`
	Logs              []DSLog               `json:"logs"`
	CreatedAt         string                `json:"createdAt"`
	UpdatedAt         string                `json:"updatedAt"`
	StartedAt         string                `json:"startedAt,omitempty"`
	CompletedAt       string                `json:"completedAt,omitempty"`
	ProcessingSeconds int64                 `json:"processingSeconds,omitempty"`
	SourceHash        string                `json:"sourceHash"`
	Versions          map[string]string     `json:"versions"`
	Generated         []string              `json:"generated"`
	Warnings          []string              `json:"warnings"`
	TokenInput        int                   `json:"tokenInput"`
	TokenOutput       int                   `json:"tokenOutput"`
	GenerationMode    string                `json:"generationMode,omitempty"`
	ReviewMode        string                `json:"reviewMode,omitempty"`
	ModelUsed         string                `json:"modelUsed,omitempty"`
	AIOperations      []TokenUsageOperation `json:"aiOperations,omitempty"`
	AIChangedFiles    []string              `json:"aiChangedFiles,omitempty"`
	Reason            string                `json:"reason"`
	PendingReview     bool                  `json:"pendingReview"`
	Stale             bool                  `json:"stale"`
	GitURL            string                `json:"gitUrl,omitempty"`
	GitStatus         string                `json:"gitStatus,omitempty"`
}

var dsMu sync.Mutex

func dsID() string                       { b := make([]byte, 10); _, _ = rand.Read(b); return "dev-" + hex.EncodeToString(b) }
func dsJobDir(a *App, id string) string  { return filepath.Join(dsSettingsDir(a), "jobs", id) }
func dsJobFile(a *App, id string) string { return filepath.Join(dsJobDir(a, id), "job.json") }
func dsLoadJob(a *App, id string) (DSJob, error) {
	if !regexp.MustCompile(`^dev-[0-9a-f]{20}$`).MatchString(id) {
		return DSJob{}, os.ErrNotExist
	}
	var j DSJob
	b, e := os.ReadFile(dsJobFile(a, id))
	if e != nil {
		return j, e
	}
	e = json.Unmarshal(b, &j)
	return j, e
}
func dsJobs(a *App) []DSJob {
	paths, _ := filepath.Glob(filepath.Join(dsSettingsDir(a), "jobs", "dev-*", "job.json"))
	var jobs []DSJob
	for _, p := range paths {
		var x DSJob
		b, e := os.ReadFile(p)
		if e == nil && json.Unmarshal(b, &x) == nil {
			jobs = append(jobs, x)
		}
	}
	sort.Slice(jobs, func(i, k int) bool { return jobs[i].CreatedAt > jobs[k].CreatedAt })
	return jobs
}
func dsUpdateJob(a *App, j *DSJob, stage, msg string, progress int) error {
	j.Step = stage
	j.Progress = progress
	j.UpdatedAt = nowISO()
	switch stage {
	case "SOURCE":
		j.StartedAt = j.UpdatedAt
	case "COMPLETE", "ERROR", "CANCELLED":
		j.CompletedAt = j.UpdatedAt
		j.ProcessingSeconds = elapsedBetween(j.StartedAt, j.CompletedAt)
	}
	j.Logs = append(j.Logs, DSLog{At: j.UpdatedAt, Step: stage, Message: msg, Progress: progress})
	return dsPersist(dsJobFile(a, j.ID), j)
}
func dsGetRun(a *App, id int, u *User) (AnalysisRun, error) {
	a.store.mu.RLock()
	defer a.store.mu.RUnlock()
	p := a.store.runByIDLocked(id)
	if p == nil || !a.store.hasTeamAccessLocked(u.ID, u.Role, p.TeamID) || !a.workspaceRunAllowed(u, *p) {
		return AnalysisRun{}, errors.New("تحلیل یافت نشد یا دسترسی کافی نیست")
	}
	copy := *p
	return copy, nil
}
func dsEligible(status, scope string) bool {
	if status != "COMPLETED" && status != "NEEDS_REVIEW" {
		return false
	}
	return scope == "BOTH" || status == scope
}
func dsFromRun(a *App, id int, u *User) (AnalysisRun, error) { return dsGetRun(a, id, u) }
func dsRunHash(run AnalysisRun) string {
	raw, _ := json.Marshal(map[string]any{"analysis": run.Analysis, "review": run.Review, "swaggerVersion": run.SwaggerVersionID, "docVersion": run.APIDocSourceID})
	return studioDigest(raw)
}
func dsServices(run AnalysisRun, requested []string) ([]map[string]any, []string) {
	filter := map[string]bool{}
	for _, id := range requested {
		filter[id] = true
	}
	var out []map[string]any
	var warnings []string
	for _, v := range asSlice(run.Analysis["services"]) {
		s := anyMap(v)
		sid := pstr(s, "serviceId")
		if len(filter) > 0 && !filter[sid] {
			continue
		}
		c := anyMap(s["effectiveContract"])
		method := strings.ToUpper(pstr(c, "method"))
		endpoint := pstr(c, "endpoint")
		if method == "" || endpoint == "" {
			warnings = append(warnings, "سرویس «"+pstr(s, "businessName", "technicalName")+"» فاقد سوئگر قابل استناد است و فقط در گزارش ثبت شد.")
			continue
		}
		if !strings.HasPrefix(endpoint, "/") {
			warnings = append(warnings, "Endpoint سرویس «"+sid+"» معتبر نیست")
			continue
		}
		switch method {
		case "GET", "POST", "PUT", "PATCH", "DELETE":
			out = append(out, s)
		default:
			warnings = append(warnings, "متد "+method+" در سرویس "+sid+" ناشناخته است")
		}
	}
	return out, warnings
}
func dsFullName(m map[string]any) string {
	return pstr(m, "businessName", "technicalName", "serviceId")
}
func dsFieldList(s map[string]any, kind string) []StudioField {
	var result []StudioField
	seen := map[string]bool{}
	for _, v := range asSlice(s[kind]) {
		f := anyMap(v)
		name := pstr(f, "technicalName")
		if !studioIdentifier.MatchString(name) || seen[name] {
			continue
		}
		seen[name] = true
		c := anyMap(f["effectiveContract"])
		typ := pstr(c, "dataType")
		if typ == "" {
			typ = pstr(f, "dataType")
		}
		result = append(result, StudioField{Name: name, Label: pstr(f, "businessLabel", "technicalName"), Type: studioSafeType(typ), Required: c["required"] == true || f["required"] == true})
	}
	return result
}
func dsMarkdown(run AnalysisRun, svc map[string]any) string {
	c := anyMap(svc["effectiveContract"])
	var b strings.Builder
	b.WriteString("# " + dsFullName(svc) + "\n\n")
	fmt.Fprintf(&b, "> این جدول سوئگر تیم مبدأ است و **سوئگر مصرف React/BFF نیست**. نمونه Response این سند را مبنای مسیر داده در UI قرار ندهید. تحلیل #%d.\n\n", run.ID)
	fmt.Fprintf(&b, "**HTTP:** `%s %s`\n\n", strings.ToUpper(pstr(c, "method")), pstr(c, "endpoint"))
	for _, part := range []struct{ Title, Key string }{{"ورودی‌ها", "requestFields"}, {"خروجی‌ها", "responseFields"}} {
		b.WriteString("## " + part.Title + "\n\n| فیلد | عنوان فارسی | نوع | اجباری | توضیحات |\n|---|---|---|---|---|\n")
		for _, v := range asSlice(svc[part.Key]) {
			f := anyMap(v)
			effective := anyMap(f["effectiveContract"])
			typ := pstr(effective, "dataType")
			if typ == "" {
				typ = pstr(f, "dataType")
			}
			req := "خیر"
			if effective["required"] == true {
				req = "بله"
			}
			desc := strings.ReplaceAll(pstr(f, "description", "control", "validation"), "|", "\\|")
			fmt.Fprintf(&b, "| `%s` | %s | `%s` | %s | %s |\n", pstr(f, "technicalName"), pstr(f, "businessLabel"), typ, req, desc)
		}
		b.WriteString("\n")
	}
	requestExample := map[string]any{}
	for _, f := range dsFieldList(svc, "requestFields") {
		switch f.Type {
		case "boolean":
			requestExample[f.Name] = false
		case "number":
			requestExample[f.Name] = 123
		default:
			requestExample[f.Name] = "SAMPLE_VALUE"
		}
	}
	resultExample := map[string]any{}
	for _, f := range dsFieldList(svc, "responseFields") {
		switch f.Type {
		case "boolean":
			resultExample[f.Name] = true
		case "number":
			resultExample[f.Name] = 123
		default:
			resultExample[f.Name] = "SAMPLE_VALUE"
		}
	}
	asPretty := func(x any) string { data, _ := json.MarshalIndent(x, "", "  "); return string(data) }
	b.WriteString("## نمونه‌های ساختگی درخواست و پاسخ\n\n> نمونه‌ها صرفاً برای توسعه و تست هستند، نتیجه اجرای واقعی سرویس نیستند.\n\n")
	b.WriteString("**نمونه Request:**\n\n```json\n" + asPretty(requestExample) + "\n```\n\n")
	b.WriteString("**نمونه Response موفق:**\n\n```json\n" + asPretty(map[string]any{"isSuccess": true, "rsCode": "CMS_200", "message": "نمونه موفقیت", "resultData": resultExample, "errorList": []any{}}) + "\n```\n\n")
	b.WriteString("**نمونه Response ناموفق:**\n\n```json\n" + asPretty(map[string]any{"isSuccess": false, "rsCode": "SAMPLE_ERROR", "message": "پیغام خطای نمونه", "resultData": nil, "errorList": []any{map[string]any{"desc": "خطای نمونه", "paramName": "sampleField"}}}) + "\n```\n\n")
	for _, x := range []struct{ key, title string }{{"businessRules", "قوانین کسب‌وکار"}, {"enums", "Enumهای مرتبط"}, {"configs", "Configهای مرتبط"}} {
		var items []any
		for _, v := range asSlice(run.Analysis[x.key]) {
			m := anyMap(v)
			sid := pstr(m, "serviceId", "serviceRef", "relatedServiceId")
			if sid == pstr(svc, "serviceId") {
				items = append(items, v)
			}
		}
		if len(items) > 0 {
			b.WriteString("## " + x.title + "\n\n")
			for _, it := range items {
				raw, _ := json.MarshalIndent(it, "", "  ")
				b.WriteString("```json\n" + string(raw) + "\n```\n\n")
			}
		}
	}
	b.WriteString("## شواهد و محدودیت‌ها\n\n- این مستند از داده تحلیل ذخیره‌شده ایجاد شده است.\n- اطلاعات فاقد شاهد Swagger نباید به سوئگر قطعی تبدیل شوند.\n- قواعد، Enum و Config در صورت وجود در تحلیل باید قبل از Merge بازبینی شوند.\n")
	return b.String()
}
func dsTSQuote(s string) string { b, _ := json.Marshal(s); return string(b) }
func dsSafeSlug(s string) string {
	re := regexp.MustCompile(`[^a-z0-9-]+`)
	x := re.ReplaceAllString(strings.ToLower(s), "-")
	x = strings.Trim(x, "-")
	if x == "" {
		x = "service"
	}
	if len(x) > 46 {
		x = x[:46]
	}
	return x
}
func dsPostman(run AnalysisRun, services []map[string]any) []byte {
	collection := map[string]any{"info": map[string]any{"name": fmt.Sprintf("PAA Analysis #%d — Postman", run.ID), "schema": "https://schema.getpostman.com/json/collection/v2.1.0/collection.json", "description": "Generated from approved Swagger-mapped services; review authentication and examples before execution."}, "variable": []any{map[string]any{"key": "baseUrl", "value": "https://example.invalid", "type": "string"}}, "item": []any{}}
	items := []any{}
	for _, s := range services {
		c := anyMap(s["effectiveContract"])
		endpoint := pstr(c, "endpoint")
		method := strings.ToUpper(pstr(c, "method"))
		request := map[string]any{"method": method, "header": []any{map[string]any{"key": "Content-Type", "value": "application/json"}}, "url": map[string]any{"raw": "{{baseUrl}}" + endpoint, "host": []string{"{{baseUrl}}"}}, "description": "Imported from Swagger evidence; requires environment authorization"}
		if method == "GET" {
			// The existing analysis model does not always preserve parameter location.
			// Suggest GET fields as optional Postman query parameters for review,
			// but never duplicate path placeholders such as /items/{itemId}.
			params := []any{}
			for _, f := range dsFieldList(s, "requestFields") {
				if strings.Contains(endpoint, "{"+f.Name+"}") {
					continue
				}
				params = append(params, map[string]any{"key": f.Name, "value": "{{" + f.Name + "}}", "description": "پیشنهاد اولیه بر اساس ورودی تحلیل؛ Query/Path در Swagger بازبینی شود", "disabled": true})
			}
			if len(params) > 0 {
				request["url"].(map[string]any)["query"] = params
			}
		}
		if method != "GET" {
			sample := map[string]any{}
			for _, f := range dsFieldList(s, "requestFields") {
				switch f.Type {
				case "boolean":
					sample[f.Name] = false
				case "number":
					sample[f.Name] = 0
				default:
					sample[f.Name] = "sample"
				}
			}
			b, _ := json.MarshalIndent(sample, "", "  ")
			request["body"] = map[string]any{"mode": "raw", "raw": string(b), "options": map[string]any{"raw": map[string]any{"language": "json"}}}
		}
		items = append(items, map[string]any{"name": dsFullName(s), "request": request})
	}
	collection["item"] = items
	b, _ := json.MarshalIndent(collection, "", "  ")
	return b
}
func escHTML(s string) string {
	var b bytes.Buffer
	for _, c := range s {
		switch c {
		case '&':
			b.WriteString("&amp;")
		case '<':
			b.WriteString("&lt;")
		case '>':
			b.WriteString("&gt;")
		case '\'':
			b.WriteString("&#39;")
		case '"':
			b.WriteString("&quot;")
		default:
			b.WriteRune(c)
		}
	}
	return b.String()
}
func dsBuildAllFiles(a *App, run AnalysisRun, selected []string, userID int) (map[string][]byte, []string, error) {
	svcs, warnings := dsServices(run, selected)
	// Generate SDD specification FIRST, before any source-code output.
	sddSource, _, sddErr := sddScopedFiles(run, 0)
	if sddErr != nil {
		return nil, nil, fmt.Errorf("Spec Kit source gate: %w", sddErr)
	}
	if len(svcs) == 0 {
		return nil, warnings, errors.New("هیچ سرویس دارای سوئگر معتبر Swagger برای تولید کد یافت نشد")
	}
	bff, _ := dsBFFMappingFromResources(a, userID, run.BusinessID)
	generated, w := dsBusinessFiles(run, svcs, bff)
	files := generated
	sddStoreFilesForStudio(files, sddSource)
	warnings = append(warnings, w...)
	files["postman/collection.json"] = dsPostman(run, svcs)
	files["preview/index.html"] = []byte(dsPreviewOfStructure(run, svcs, warnings))
	files["documentation/ALL_SERVICES.md"] = dsBusinessDocs(run, svcs)
	bffDoc := map[string]any{"businessId": run.BusinessID, "mappingSupplied": len(bff.Services) > 0, "sourceSwaggerIsNotBFF": true, "bffResponseRequired": "resultData.items / resultData.totalCount"}
	bffDocRaw, _ := json.MarshalIndent(bffDoc, "", "  ")
	files["documentation/BFF_CONTRACT_STATUS.json"] = bffDocRaw
	files["documentation/BFF_DEVELOPMENT_RULES.md"] = []byte("# مرز بین Swagger تیم مبدا و سوئگر BFF\n\n- مدل Swagger مبدا صرفاً مرجع تحلیل است، نه ساختار مصرف React.\n- DTO فرانت از سوئگر تأییدشده BFF تولید می‌شود.\n- `resultData.content` در مستند مبدا نباید به مسیر مصرف UI تبدیل شود.\n- برای این نمونه‌ها الگوی تأییدشده `resultData.items` و `totalCount` است؛ سایر بیزنس‌ها باید سوئگر خود را ارائه کنند.\n- int/long/float به TypeScript number نگاشت می‌شوند، مگر شناسه‌های خیلی بزرگ یا مقادیر حساس به دقت که سوئگر اختصاصی لازم دارند.\n- هر سرویس باید نقش خود را در صفحه بیزنس داشته باشد.\n\n**وضعیت نگاشت BFF:** " + func() string {
		if len(bff.Services) > 0 {
			return "نگاشت صریح دریافت شده؛ هنوز مستلزم Build در Monorepo واقعی است."
		}
		return "فاقد نگاشت معتبر؛ اتصال سرویس‌ها عمداً غیرفعال است."
	}() + "\n")

	for _, s := range svcs {
		sid := dsSafeSlug(pstr(s, "serviceId"))
		files["documentation/services/"+sid+".md"] = []byte(dsMarkdown(run, s))
		files["preview/"+sid+".html"] = []byte(dsPreviewOfStructure(run, []map[string]any{s}, warnings))
	}
	files["QUALITY_GATE.md"] = []byte("# BRDP Integration Quality Gate\n\n- [ ] BFF endpoint and response contract are explicitly approved\n- [ ] Business folder and route match the real Monorepo\n- [ ] Search form and table follow the current BRDP page pattern\n- [ ] Each row action follows an approved Modal pattern\n- [ ] TypeScript checked with real @brdp packages\n- [ ] ESLint, Rsbuild and behavior tests passed in Cockpit\n- [ ] Rulebook version and developer review approved\n- [ ] No auto-Git PR while the BFF mapping is missing\n")
	return files, warnings, nil
}

func dsResourceVersions(a *App, owner int, settings DSSettings) map[string]string {
	versions := map[string]string{"rules": "bundled", "contracts": "bundled", "components": "BRDP-default", "libraries": "BRDP-default"}

	for _, x := range []struct{ kind, file string }{{"rules", "RULES.md"}, {"contracts", "contracts.json"}} {
		if raw, e := studioDefaults.ReadFile("devstudio_assets/" + x.file); e == nil {
			versions[x.kind] = studioDigest(raw)
		}
	}
	sources := map[string]string{"rules": settings.RulesSource, "contracts": settings.ContractsSource, "components": settings.ComponentsSource, "libraries": settings.LibrariesSource}
	for _, r := range dsResources(a) {
		if r.Owner == owner && r.Active && sources[r.Kind] == "custom" {
			versions[r.Kind] = r.SHA256
		}
	}
	return versions
}
func dsValidateSources(a *App, owner int, s DSSettings) error {
	ver := dsResourceVersions(a, owner, s)
	for kind, source := range map[string]string{"rules": s.RulesSource, "contracts": s.ContractsSource, "components": s.ComponentsSource, "libraries": s.LibrariesSource} {
		if source == "custom" && (ver[kind] == "bundled" || ver[kind] == "BRDP-default") {
			return fmt.Errorf("منبع اختصاصی %s انتخاب شده اما نسخه‌ای بارگذاری نشده است", kind)
		}
	}
	return nil
}
func dsDoJob(a *App, id string) {
	dsMu.Lock()
	job, e := dsLoadJob(a, id)
	if e != nil {
		dsMu.Unlock()
		return
	}
	if job.Status == "CANCEL_REQUESTED" || job.Status == "CANCELLED" {
		job.Status = "CANCELLED"
		_ = dsUpdateJob(a, &job, "CANCELLED", "این درخواست پیش از شروع لغو شد", job.Progress)
		dsMu.Unlock()
		return
	}
	job.Status = "RUNNING"
	_ = dsUpdateJob(a, &job, "SOURCE", "دریافت مدل تحلیل و شناسایی سرویس‌ها", 12)
	dsMu.Unlock()
	finishError := func(err error) {
		if dsJobShouldStop(a, id) {
			return
		}
		dsMu.Lock()
		j, x := dsLoadJob(a, id)
		if x == nil {
			j.Status = "FAILED"
			j.Warnings = append(j.Warnings, err.Error())
			_ = dsUpdateJob(a, &j, "ERROR", "تولید متوقف شد: "+err.Error(), j.Progress)
		}
		dsMu.Unlock()
	}
	a.store.mu.RLock()
	p := a.store.runByIDLocked(job.AnalysisID)
	var run AnalysisRun
	if p != nil {
		run = *p
	}
	a.store.mu.RUnlock()
	if p == nil || run.Analysis == nil {
		finishError(errors.New("مدل تحلیل برای توسعه وجود ندارد"))
		return
	}
	dsMu.Lock()
	j, _ := dsLoadJob(a, id)
	_ = dsUpdateJob(a, &j, "CONTRACT", "تطبیق سوئگرها با Swagger و بررسی Rulebook", 30)
	dsMu.Unlock()
	files, warnings, e := dsBuildAllFiles(a, run, job.ServiceIDs, job.Owner)
	if e == nil {
		ref, _ := json.MarshalIndent(map[string]any{"sourceSelection": job.Versions, "note": "پکیج‌های سفارشی به عنوان منابع مرجع نسخه‌بندی می‌شوند؛ Import ناشناخته تا تأیید Public API وارد کد نمی‌شود."}, "", "  ")
		files["evidence/REFERENCE_SOURCES.json"] = ref
	}
	if e != nil {
		finishError(e)
		return
	}
	if dsJobShouldStop(a, id) {
		return
	}
	dsMu.Lock()
	j, _ = dsLoadJob(a, id)
	_ = dsUpdateJob(a, &j, "AI", "توسعه مبتنی بر مدل و بازبینی کنترل‌شده", 46)
	dsMu.Unlock()
	if e = dsAIProcess(a, run, &j, files, &warnings); e != nil {
		finishError(e)
		return
	}
	if dsJobShouldStop(a, id) {
		return
	}
	// Validate generated code against the source specification after AI edits.
	devSpec, _, devErr := sddScopedFiles(run, 0)
	if devErr == nil {
		devSpec, _, devErr = sddCreateDevelopment(run, devSpec, files, job.ServiceIDs, 0)
	}
	if devErr != nil {
		finishError(fmt.Errorf("Spec Kit development gate: %w", devErr))
		return
	}
	sddManifestForStudio(files, devSpec)
	dsMu.Lock()
	_ = dsUpdateJob(a, &j, "REACT", "تولید فایل اصلی بیزنس و مستندهای سرویس‌های مرتبط", 55)
	dsMu.Unlock()
	for path, raw := range files {
		if dsJobShouldStop(a, id) {
			return
		}
		if !dsPathRX.MatchString(path) || strings.Contains(path, "../") {
			finishError(errors.New("مسیر خروجی نامعتبر است"))
			return
		}
		if e = studioWriteAtomic(filepath.Join(dsJobDir(a, id), "files", filepath.FromSlash(path)), raw); e != nil {
			finishError(e)
			return
		}
	}
	dsMu.Lock()
	j, _ = dsLoadJob(a, id)
	_ = dsUpdateJob(a, &j, "POSTMAN", "ساخت Postman و نقشه آمادگی توسعه؛ بدون فرم نمایشی تکراری", 76)
	dsMu.Unlock()
	manifest := map[string]any{"analysis": run.ID, "sourceFingerprint": dsRunHash(run), "swaggerVersion": run.SwaggerVersionID, "apiDocSource": run.APIDocSourceID, "ruleVersions": job.Versions, "createdAt": nowISO(), "status": "REQUIRES_REAL_BRDP_BUILD_AND_REVIEW", "limitations": warnings, "qualityGate": map[string]string{"typescript": "NOT_EXECUTED_IN_TARGET_MONOREPO", "lint": "NOT_EXECUTED_IN_TARGET_MONOREPO", "rsbuild": "NOT_EXECUTED_IN_TARGET_MONOREPO", "authorization": "NOT_VERIFIED", "visual": "STRUCTURAL_EVIDENCE_ONLY"}, "generationMode": j.GenerationMode, "sddStatus": "REVIEW_REQUIRED", "sddFeature": sddFeature(run), "modelUsed": j.ModelUsed, "aiUsage": map[string]any{"inputTokens": j.TokenInput, "outputTokens": j.TokenOutput, "operations": j.AIOperations}, "aiModifiedFiles": j.AIChangedFiles}
	raw, _ := json.MarshalIndent(manifest, "", "  ")
	files["evidence/GENERATION_MANIFEST.json"] = raw
	if e = studioWriteAtomic(filepath.Join(dsJobDir(a, id), "files", "evidence", "GENERATION_MANIFEST.json"), raw); e != nil {
		finishError(e)
		return
	}
	names := []string{}
	for k := range files {
		names = append(names, k)
	}
	sort.Strings(names)
	if dsJobShouldStop(a, id) {
		return
	}
	dsMu.Lock()
	j, _ = dsLoadJob(a, id)
	j.Status = "REVIEW_REQUIRED"
	j.Generated = names
	j.Warnings = warnings
	j.SourceHash = dsRunHash(run)
	_ = dsUpdateJob(a, &j, "COMPLETE", "کد، مستند توسعه و مجموعه Postman آماده بازبینی است", 100)
	dsMu.Unlock()
	settings := dsReadSettings(a, job.Owner)
	// Prevent auto-PR of unreviewed scaffolds when backend/frontend contracts diverge.
	// A future verified pipeline may re-enable this only after target-monorepo build checks.
	_ = settings
}
func dsNewJob(a *App, run AnalysisRun, owner int, serviceIDs []string, status, reason string) (DSJob, error) {
	s := dsReadSettings(a, owner)
	j := DSJob{ID: dsID(), Owner: owner, AnalysisID: run.ID, TeamID: run.TeamID, BusinessID: run.BusinessID, ServiceIDs: serviceIDs, Status: status, Progress: 0, CreatedAt: nowISO(), UpdatedAt: nowISO(), Reason: reason, PendingReview: status == "WAITING_REVIEW", SourceHash: dsRunHash(run), Versions: dsResourceVersions(a, owner, s), Logs: []DSLog{}, Generated: []string{}, Warnings: []string{}, GitStatus: "NOT_SUBMITTED", GenerationMode: dsModeDeterministic, ReviewMode: dsReviewNone}
	if _, bffHash := dsBFFMappingFromResources(a, owner, run.BusinessID); bffHash != "" {
		j.Versions["bff-mapping"] = bffHash
	}
	if e := dsUpdateJob(a, &j, "CREATED", "درخواست توسعه ثبت شد", 0); e != nil {
		return j, e
	}
	return j, nil
}

// Team-scoped runs can be inspected by team members; code generation and
// actions using the owner's AI credentials remain owner-only.
func (a *App) dsJobVisible(u *User, j DSJob) bool {
	a.store.mu.RLock()
	defer a.store.mu.RUnlock()
	run := a.store.runByIDLocked(j.AnalysisID)
	if run == nil || !a.workspaceRunAllowed(u, *run) {
		return false
	}
	if !a.store.hasTeamAccessLocked(u.ID, u.Role, j.TeamID) {
		return false
	}
	return j.Owner == u.ID || (u.WorkspaceMode == "team" && run.WorkspaceMode == "team" && run.TeamID == u.WorkspaceTeamID)
}
func (a *App) dsJobsGet(w http.ResponseWriter, r *http.Request) {
	u, ok := studioAccess(a, w, r, false)
	if !ok {
		return
	}
	dsMu.Lock()
	jobs := dsJobs(a)
	dsMu.Unlock()
	var result []DSJob
	for _, j := range jobs {
		if a.dsJobVisible(u, j) {
			result = append(result, j)
		}
	}
	jsonWrite(w, 200, map[string]any{"jobs": result})
}
func dsIsJobStale(a *App, j DSJob) bool {
	a.store.mu.RLock()
	defer a.store.mu.RUnlock()
	run := a.store.runByIDLocked(j.AnalysisID)
	if run == nil {
		return true
	}
	if dsRunHash(*run) != j.SourceHash {
		return true
	}
	for _, v := range a.store.state.Swagger {
		if v.TeamID == run.TeamID && v.IsCurrent && v.ID != run.SwaggerVersionID {
			return true
		}
	}
	for _, v := range a.store.state.Sources {
		if v.BusinessID == run.BusinessID && v.SourceType == "API_DOC" && v.IsCurrent && v.ID != run.APIDocSourceID {
			return true
		}
	}
	for _, v := range a.store.state.Runs {
		if v.BusinessID == run.BusinessID && v.ID != run.ID && v.CreatedAt > run.CreatedAt && v.Analysis != nil && v.Status != "FAILED" {
			return true
		}
	}
	return false
}
func (a *App) dsJobGet(w http.ResponseWriter, r *http.Request) {
	u, ok := studioAccess(a, w, r, false)
	if !ok {
		return
	}
	dsMu.Lock()
	j, e := dsLoadJob(a, r.PathValue("id"))
	dsMu.Unlock()
	if e != nil || !a.dsJobVisible(u, j) {
		jsonError(w, 404, "اجرای توسعه یافت نشد")
		return
	}
	j.Stale = dsIsJobStale(a, j)
	jsonWrite(w, 200, j)
}
func (a *App) dsCreateJob(w http.ResponseWriter, r *http.Request) {
	u, ok := studioAccess(a, w, r, false)
	if !ok {
		return
	}
	var in struct {
		AnalysisID        int      `json:"analysisId"`
		ServiceIDs        []string `json:"serviceIds"`
		ProceedWithReview bool     `json:"proceedWithReview"`
		Reason            string   `json:"reason"`
		GenerationMode    string   `json:"generationMode"`
		ReviewMode        string   `json:"reviewMode"`
	}
	if decodeJSON(r, &in) != nil || in.AnalysisID <= 0 {
		jsonError(w, 400, "شناسه تحلیل باید مشخص باشد")
		return
	}
	run, e := dsFromRun(a, in.AnalysisID, u)
	if e != nil {
		jsonError(w, 404, e.Error())
		return
	}
	if run.Analysis == nil {
		jsonError(w, 422, "اطلاعات تحلیل برای توسعه موجود نیست")
		return
	}
	if run.Status != "COMPLETED" && run.Status != "NEEDS_REVIEW" {
		jsonError(w, 422, "تنها تحلیل پایان‌یافته، قابل انتقال به توسعه است")
		return
	}
	settings := dsReadSettings(a, u.ID)
	if e := dsValidateSources(a, u.ID, settings); e != nil {
		jsonError(w, 422, e.Error())
		return
	}
	if !dsEligible(run.Status, settings.StatusScope) {
		jsonError(w, 422, "وضعیت تحلیل در تنظیمات توسعه مجاز نشده است")
		return
	}
	if run.Status == "NEEDS_REVIEW" && !in.ProceedWithReview {
		jsonWrite(w, 409, map[string]any{"detail": "این تحلیل نیازمند Review است؛ ابتدا بررسی یا توسعه بدون بازبینی را انتخاب کنید", "reviewRequired": true})
		return
	}
	if in.GenerationMode == "" {
		in.GenerationMode = dsModeDeterministic
	}
	if in.ReviewMode == "" {
		in.ReviewMode = dsReviewNone
	}
	if !dsValidGenerationMode(in.GenerationMode) || !dsValidReviewMode(in.ReviewMode) {
		jsonError(w, 422, "روش تولید یا بازبینی انتخاب‌شده معتبر نیست")
		return
	}
	if in.GenerationMode != dsModeDeterministic || in.ReviewMode != dsReviewNone {
		if _, _, err := dsUserEnterprise(a, u.ID, in.GenerationMode != dsModeDeterministic || in.ReviewMode == dsReviewDual); err != nil {
			jsonError(w, 422, err.Error())
			return
		}
	}
	// Validate requested IDs; do not silently fall back to all if a submitted ID is invalid.
	if len(in.ServiceIDs) > 0 {
		found := map[string]bool{}
		for _, v := range asSlice(run.Analysis["services"]) {
			found[pstr(anyMap(v), "serviceId")] = true
		}
		for _, sid := range in.ServiceIDs {
			if !found[sid] {
				jsonError(w, 422, "سرویس انتخاب‌شده در تحلیل وجود ندارد: "+sid)
				return
			}
		}
	}
	dsMu.Lock()
	job, e := dsNewJob(a, run, u.ID, in.ServiceIDs, "QUEUED", in.Reason)
	if e == nil {
		job.GenerationMode = in.GenerationMode
		job.ReviewMode = in.ReviewMode
		e = dsUpdateJob(a, &job, "QUEUED", "روش توسعه و نقش مدل‌ها ثبت شد", 0)
	}
	dsMu.Unlock()
	if e != nil {
		jsonError(w, 500, e.Error())
		return
	}
	go dsDoJob(a, job.ID)
	jsonWrite(w, 202, map[string]any{"job": job, "url": "/studio/job/" + job.ID})
}
func (a *App) dsApprovePending(w http.ResponseWriter, r *http.Request) {
	u, ok := studioAccess(a, w, r, false)
	if !ok {
		return
	}
	id := r.PathValue("id")
	dsMu.Lock()
	j, e := dsLoadJob(a, id)
	if e != nil || j.Owner != u.ID {
		dsMu.Unlock()
		jsonError(w, 404, "توسعه یافت نشد")
		return
	}
	if j.Status != "WAITING_REVIEW" {
		dsMu.Unlock()
		jsonError(w, 409, "این توسعه منتظر تصمیم نیست")
		return
	}
	j.Status = "QUEUED"
	j.PendingReview = false
	_ = dsUpdateJob(a, &j, "APPROVED_TO_DEVELOP", "کاربر توسعه بدون بازبینی را تأیید کرد", 2)
	dsMu.Unlock()
	go dsDoJob(a, id)
	jsonWrite(w, 200, map[string]any{"job": j})
}
func dsBootMonitor(a *App) {
	started := time.Now().Add(-5 * time.Second)
	ticker := time.NewTicker(3 * time.Second)
	go func() {
		defer ticker.Stop()
		for range ticker.C {
			dsScan(a, started)
		}
	}()
}
func dsScan(a *App, started time.Time) {
	a.store.mu.RLock()
	runs := append([]AnalysisRun{}, a.store.state.Runs...)
	a.store.mu.RUnlock()
	for _, run := range runs {
		if run.Archived || run.Analysis == nil {
			continue
		}
		t, e := time.Parse(time.RFC3339, run.CreatedAt)
		if e != nil || t.Before(started) {
			continue
		}
		if run.Status != "COMPLETED" && run.Status != "NEEDS_REVIEW" {
			continue
		}
		s := dsReadSettings(a, run.UserID)
		if !s.AutoDevelop || !dsEligible(run.Status, s.StatusScope) || dsValidateSources(a, run.UserID, s) != nil {
			continue
		}
		dsMu.Lock()
		exists := false
		for _, j := range dsJobs(a) {
			if j.AnalysisID == run.ID && j.Owner == run.UserID {
				exists = true
				break
			}
		}
		if exists {
			dsMu.Unlock()
			continue
		}
		status := "QUEUED"
		if run.Status == "NEEDS_REVIEW" {
			status = "WAITING_REVIEW"
		}
		j, err := dsNewJob(a, run, run.UserID, nil, status, "AUTOMATIC_AFTER_ANALYSIS")
		dsMu.Unlock()
		if err == nil && status == "QUEUED" {
			go dsDoJob(a, j.ID)
		}
	}
}
func (a *App) dsMarkdownDownload(w http.ResponseWriter, r *http.Request) {
	u, ok := studioAccess(a, w, r, false)
	if !ok {
		return
	}
	id, e := strconv.Atoi(r.PathValue("id"))
	if e != nil {
		jsonError(w, 400, "شناسه نامعتبر است")
		return
	}
	run, e := dsFromRun(a, id, u)
	if e != nil || run.Analysis == nil {
		jsonError(w, 404, "مستند تحلیل یافت نشد")
		return
	}
	sid := r.URL.Query().Get("serviceId")
	services, warnings := dsServices(run, nil)
	var md strings.Builder
	md.WriteString(fmt.Sprintf("# مستند آماده توسعه — تحلیل #%d\n\n", run.ID))
	for _, s := range services {
		if sid != "" && pstr(s, "serviceId") != sid {
			continue
		}
		md.WriteString(dsMarkdown(run, s))
		md.WriteString("\n\n---\n\n")
	}
	for _, v := range warnings {
		md.WriteString("\n> ⚠ " + v + "\n")
	}
	if md.Len() < 100 {
		jsonError(w, 404, "مستند سرویس انتخاب‌شده یافت نشد")
		return
	}
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=analysis-%d.md", id))
	_, _ = io.WriteString(w, styleReportMarkdown(md.String(), requestedExportStyle(r), a.swaggerTeamTargets(r, run.TeamID)))
}
func dsReadFileChecked(a *App, j DSJob, path string) ([]byte, error) {
	path = strings.ReplaceAll(path, "\\", "/")
	if path == "" || !dsPathRX.MatchString(path) || strings.Contains(path, "../") {
		return nil, errors.New("مسیر فایل معتبر نیست")
	}
	return os.ReadFile(filepath.Join(dsJobDir(a, j.ID), "files", filepath.FromSlash(path)))
}
func (a *App) dsFileGet(w http.ResponseWriter, r *http.Request) {
	u, ok := studioAccess(a, w, r, false)
	if !ok {
		return
	}
	j, e := dsLoadJob(a, r.PathValue("id"))
	if e != nil || !a.dsJobVisible(u, j) {
		jsonError(w, 404, "خروجی یافت نشد")
		return
	}
	path := r.URL.Query().Get("path")
	raw, e := dsReadFileChecked(a, j, path)
	if e != nil {
		jsonError(w, 404, e.Error())
		return
	}
	jsonWrite(w, 200, map[string]any{"path": path, "content": string(raw), "sha256": studioDigest(raw)})
}
func (a *App) dsFilePatch(w http.ResponseWriter, r *http.Request) {
	u, ok := studioAccess(a, w, r, false)
	if !ok {
		return
	}
	id := r.PathValue("id")
	j, e := dsLoadJob(a, id)
	if e != nil || j.Owner != u.ID {
		jsonError(w, 404, "خروجی یافت نشد")
		return
	}
	var in struct {
		Path         string `json:"path"`
		Content      string `json:"content"`
		ExpectedHash string `json:"expectedHash"`
	}
	if decodeJSON(r, &in) != nil || len(in.Content) > 600000 {
		jsonError(w, 413, "ویرایش نامعتبر یا بیش از حد مجاز است")
		return
	}
	if sddInternalPath(in.Path) {
		jsonError(w, 422, "فایل‌های SDD از مشخصات تولید می‌شوند و در این مسیر قابل ویرایش نیستند")
		return
	}
	if !strings.HasSuffix(in.Path, ".ts") && !strings.HasSuffix(in.Path, ".tsx") && !strings.HasSuffix(in.Path, ".md") {
		jsonError(w, 422, "تنها فایل‌های TypeScript و Markdown قابل ویرایش هستند")
		return
	}
	dsMu.Lock()
	defer dsMu.Unlock()
	j, e = dsLoadJob(a, id)
	if e != nil || j.Owner != u.ID {
		jsonError(w, 404, "خروجی یافت نشد")
		return
	}
	if j.Status == "RUNNING" || j.Status == "QUEUED" {
		jsonError(w, 409, "توسعه در حال اجراست. پس از پایان، فایل را ویرایش کنید")
		return
	}
	previous, e := dsReadFileChecked(a, j, in.Path)
	if e != nil {
		jsonError(w, 404, e.Error())
		return
	}
	if in.ExpectedHash != "" && studioDigest(previous) != in.ExpectedHash {
		jsonError(w, 409, "فایل از آخرین مشاهده تغییر کرده است؛ ابتدا نسخه تازه را دریافت کنید")
		return
	}
	history := fmt.Sprintf("%s-%s", time.Now().UTC().Format("20060102T150405.000000000"), studioDigest(previous)[:10])
	_ = studioWriteAtomic(filepath.Join(dsJobDir(a, id), "revisions", history), previous)
	if e = studioWriteAtomic(filepath.Join(dsJobDir(a, id), "files", filepath.FromSlash(in.Path)), []byte(in.Content)); e != nil {
		jsonError(w, 500, e.Error())
		return
	}
	// Old pre-SDD jobs remain editable; existing bundles must stay coherent.
	if _, statErr := os.Stat(filepath.Join(dsJobDir(a, id), "files", "sdd")); statErr == nil {
		if _, syncErr := a.sddRefreshStudio(j); syncErr != nil {
			rollbackErr := studioWriteAtomic(filepath.Join(dsJobDir(a, id), "files", filepath.FromSlash(in.Path)), previous)
			if rollbackErr != nil {
				jsonError(w, 500, "بازگردانی فایل ناموفق بود؛ خروجی نیازمند بازیابی است")
			} else {
				jsonError(w, 500, "همگام‌سازی SDD ناموفق بود؛ فایل قبلی حفظ شد")
			}
			return
		}
	}
	j.Status = "EDITED_REVIEW_REQUIRED"
	_ = dsUpdateJob(a, &j, "CODE_EDIT", "فایل "+in.Path+" با ثبت نسخه قبلی ویرایش شد", j.Progress)
	jsonWrite(w, 200, map[string]any{"sha256": studioDigest([]byte(in.Content)), "revision": history})
}

type DSComment struct {
	ID        string `json:"id"`
	Owner     int    `json:"owner"`
	File      string `json:"file"`
	Line      int    `json:"line"`
	Text      string `json:"text"`
	CreatedAt string `json:"createdAt"`
}

func dsCommentsPath(a *App, id string) string { return filepath.Join(dsJobDir(a, id), "comments.json") }
func dsReadComments(a *App, id string) []DSComment {
	var out []DSComment
	raw, _ := os.ReadFile(dsCommentsPath(a, id))
	_ = json.Unmarshal(raw, &out)
	return out
}
func (a *App) dsComments(w http.ResponseWriter, r *http.Request) {
	u, ok := studioAccess(a, w, r, false)
	if !ok {
		return
	}
	j, e := dsLoadJob(a, r.PathValue("id"))
	if e != nil || !a.dsJobVisible(u, j) {
		jsonError(w, 404, "خروجی یافت نشد")
		return
	}
	dsMu.Lock()
	defer dsMu.Unlock()
	list := dsReadComments(a, j.ID)
	if r.Method == "GET" {
		jsonWrite(w, 200, map[string]any{"comments": list})
		return
	}
	var in DSComment
	if decodeJSON(r, &in) != nil || len(in.Text) < 2 || len(in.Text) > 3000 {
		jsonError(w, 422, "متن کامنت باید بین ۲ تا ۳۰۰۰ کاراکتر باشد")
		return
	}
	if _, e = dsReadFileChecked(a, j, in.File); e != nil {
		jsonError(w, 404, "فایل کامنت موجود نیست")
		return
	}
	in.ID = dsID()
	in.Owner = u.ID
	in.CreatedAt = nowISO()
	list = append(list, in)
	if e = dsPersist(dsCommentsPath(a, j.ID), list); e != nil {
		jsonError(w, 500, e.Error())
		return
	}
	jsonWrite(w, 201, in)
}
func (a *App) dsJobDownload(w http.ResponseWriter, r *http.Request) {
	u, ok := studioAccess(a, w, r, false)
	if !ok {
		return
	}
	dsMu.Lock()
	defer dsMu.Unlock()
	j, e := dsLoadJob(a, r.PathValue("id"))
	if e != nil || !a.dsJobVisible(u, j) {
		jsonError(w, 404, "خروجی یافت نشد")
		return
	}
	if j.Status == "RUNNING" || j.Status == "QUEUED" {
		jsonError(w, 409, "توسعه در حال اجراست")
		return
	}
	if len(j.Generated) == 0 {
		jsonError(w, 409, "خروجی هنوز آماده نیست")
		return
	}
	var sddFiles map[string][]byte
	if _, err := os.Stat(filepath.Join(dsJobDir(a, j.ID), "files", "sdd")); err == nil {
		sddFiles, e = a.sddRefreshStudio(j)
		if e != nil {
			jsonError(w, 500, "یکپارچگی بستهٔ SDD تأیید نشد")
			return
		}
	}
	filter := r.URL.Query().Get("serviceId")
	slug := dsSafeSlug(filter)
	files := map[string][]byte{}
	for _, path := range j.Generated {
		if filter != "" && !strings.HasPrefix(path, "src/pages/") && !strings.HasPrefix(path, "documentation/services/"+slug+".") && !strings.HasPrefix(path, "evidence/") {
			continue
		}
		raw, e := dsReadFileChecked(a, j, path)
		if e == nil {
			files[path] = raw
		}
	}
	if len(files) == 0 {
		jsonError(w, 404, "فایل برای سرویس انتخاب‌شده وجود ندارد")
		return
	}
	if r.URL.Query().Has("exportStyle") {
		links := a.swaggerTeamTargets(r, j.TeamID)
		style := requestedExportStyle(r)
		for path, raw := range files {
			if sddInternalPath(path) {
				continue
			}
			switch strings.ToLower(filepath.Ext(path)) {
			case ".html":
				files[path] = []byte(styleReportHTML(string(raw), style, links))
			case ".md":
				files[path] = []byte(styleReportMarkdown(string(raw), style, links))
			}
		}
	}
	if filter == "" && sddFiles != nil {
		sddFiles = sddStyledDevelopment(sddFiles, files, j.AnalysisID)
		for path := range files {
			if sddInternalPath(path) {
				delete(files, path)
			}
		}
		sddStoreFilesForStudio(files, sddFiles)
	}
	data, e := studioZip(files)
	if e != nil {
		jsonError(w, 500, e.Error())
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", "attachment; filename="+j.ID+".zip")
	_, _ = w.Write(data)
}
func (a *App) dsPreview(w http.ResponseWriter, r *http.Request) {
	u, ok := studioAccess(a, w, r, false)
	if !ok {
		return
	}
	j, e := dsLoadJob(a, r.PathValue("id"))
	if e != nil || !a.dsJobVisible(u, j) {
		jsonError(w, 404, "خروجی یافت نشد")
		return
	}
	filename := "preview/index.html"
	if sid := r.URL.Query().Get("serviceId"); sid != "" {
		filename = "preview/" + dsSafeSlug(sid) + ".html"
	}
	raw, e := dsReadFileChecked(a, j, filename)
	if e != nil {
		jsonError(w, 404, "پیش‌نمایش یافت نشد")
		return
	}
	w.Header().Set("Content-Security-Policy", "sandbox allow-popups allow-popups-to-escape-sandbox; default-src 'none'; style-src 'unsafe-inline'; font-src data:")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = io.WriteString(w, styleReportHTML(string(raw), "system", a.swaggerTeamTargets(r, j.TeamID)))
}
func (a *App) dsHandback(w http.ResponseWriter, r *http.Request) {
	u, ok := studioAccess(a, w, r, false)
	if !ok {
		return
	}
	j, e := dsLoadJob(a, r.PathValue("id"))
	if e != nil || j.Owner != u.ID {
		jsonError(w, 404, "خروجی یافت نشد")
		return
	}
	var req struct {
		Reason string `json:"reason"`
	}
	if decodeJSON(r, &req) != nil || len(strings.TrimSpace(req.Reason)) < 5 {
		jsonError(w, 422, "برای بازگشت به تحلیل، دلیل کافی ثبت کنید")
		return
	}
	dsMu.Lock()
	j.Status = "RETURNED_TO_ANALYSIS"
	_ = dsUpdateJob(a, &j, "HANDBACK", "درخواست بازبینی تحلیل: "+req.Reason, j.Progress)
	dsMu.Unlock()
	jsonWrite(w, 200, map[string]any{"job": j, "analysisUrl": fmt.Sprintf("/analysis/%d", j.AnalysisID), "note": "درخواست بازگشت ثبت شد؛ نتایج تحلیل به‌صورت خودکار بازنویسی نمی‌شوند."})
}
func (a *App) dsStudioOverview(w http.ResponseWriter, r *http.Request) {
	u, ok := studioAccess(a, w, r, false)
	if !ok {
		return
	}
	dsMu.Lock()
	jobs := dsJobs(a)
	dsMu.Unlock()
	var mine []DSJob
	for _, j := range jobs {
		if a.dsJobVisible(u, j) {
			mine = append(mine, j)
		}
	}
	a.store.mu.RLock()
	runs := []map[string]any{}
	for _, run := range a.store.state.Runs {
		if run.Archived || !a.store.hasTeamAccessLocked(u.ID, u.Role, run.TeamID) || !a.workspaceRunAllowed(u, run) {
			continue
		}
		if run.Analysis != nil {
			runs = append(runs, map[string]any{"id": run.ID, "teamId": run.TeamID, "businessId": run.BusinessID, "title": displayRunTitle(run, a.store.state.Businesses), "status": run.Status, "createdAt": run.CreatedAt, "services": len(asSlice(run.Analysis["services"]))})
		}
	}
	a.store.mu.RUnlock()
	for i := range runs {
		tid, _ := runs[i]["teamId"].(int)
		bid, _ := runs[i]["businessId"].(int)
		a.store.mu.RLock()
		for _, t := range a.store.state.Teams {
			if t.ID == tid {
				runs[i]["teamName"] = t.Name
				break
			}
		}
		for _, b := range a.store.state.Businesses {
			if b.ID == bid {
				runs[i]["businessName"] = b.Name
				break
			}
		}
		a.store.mu.RUnlock()
	}
	for i := range mine {
		mine[i].Stale = dsIsJobStale(a, mine[i])
	}
	sort.Slice(runs, func(i, j int) bool { return fmt.Sprint(runs[i]["createdAt"]) > fmt.Sprint(runs[j]["createdAt"]) })
	if len(runs) > 180 {
		runs = runs[:180]
	}
	jsonWrite(w, 200, map[string]any{"jobs": mine, "runs": runs, "settings": dsSafeSettings(dsReadSettings(a, u.ID))})
}
func (a *App) dsNextRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/studio/v2", a.dsStudioOverview)
	mux.HandleFunc("GET /api/studio/v2/settings", a.dsSettingsGet)
	mux.HandleFunc("PUT /api/studio/v2/settings", a.dsSettingsPut)
	mux.HandleFunc("GET /api/studio/v2/resources", a.dsResourceList)
	mux.HandleFunc("POST /api/studio/v2/resources/{kind}", a.dsResourceUpload)
	mux.HandleFunc("GET /api/studio/v2/jobs", a.dsJobsGet)
	mux.HandleFunc("POST /api/studio/v2/jobs", a.dsCreateJob)
	mux.HandleFunc("GET /api/studio/v2/jobs/{id}", a.dsJobGet)
	mux.HandleFunc("POST /api/studio/v2/jobs/{id}/proceed", a.dsApprovePending)
	mux.HandleFunc("POST /api/studio/v2/jobs/{id}/cancel", a.dsCancelJob)
	mux.HandleFunc("POST /api/studio/v2/jobs/{id}/retry", a.dsRetryJob)
	mux.HandleFunc("GET /api/studio/v2/jobs/{id}/files", a.dsFileGet)
	mux.HandleFunc("PATCH /api/studio/v2/jobs/{id}/files", a.dsFilePatch)
	mux.HandleFunc("GET /api/studio/v2/jobs/{id}/comments", a.dsComments)
	mux.HandleFunc("POST /api/studio/v2/jobs/{id}/comments", a.dsComments)
	mux.HandleFunc("GET /api/studio/v2/jobs/{id}/sdd", a.handleStudioSDD)
	mux.HandleFunc("GET /api/studio/v2/jobs/{id}/sdd/download", a.handleStudioSDD)
	mux.HandleFunc("GET /api/studio/v2/jobs/{id}/download", a.dsJobDownload)
	mux.HandleFunc("GET /api/studio/v2/jobs/{id}/preview", a.dsPreview)
	mux.HandleFunc("POST /api/studio/v2/jobs/{id}/handback", a.dsHandback)
	mux.HandleFunc("GET /api/studio/v2/analysis/{id}/markdown", a.dsMarkdownDownload)
	mux.HandleFunc("POST /api/studio/v2/jobs/{id}/git-pr", a.dsGitPR)
}
