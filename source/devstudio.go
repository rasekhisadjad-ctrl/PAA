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
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Studio is an isolated downstream bounded context. No existing State, Parser or
// analysis functions are changed by this module. All writes are under data/devstudio.
//
//go:embed devstudio_assets/*
var studioDefaults embed.FS
var studioMutex sync.Mutex

type StudioVersion struct {
	ID        string         `json:"id"`
	Kind      string         `json:"kind"`
	Name      string         `json:"name"`
	SHA256    string         `json:"sha256"`
	CreatedAt string         `json:"createdAt"`
	Active    bool           `json:"active"`
	RuleCount int            `json:"ruleCount,omitempty"`
	Summary   map[string]any `json:"summary,omitempty"`
}
type StudioGeneration struct {
	ID            string            `json:"id"`
	AnalysisID    int               `json:"analysisId"`
	Feature       string            `json:"feature"`
	Kind          string            `json:"kind"`
	Status        string            `json:"status"`
	CreatedAt     string            `json:"createdAt"`
	RulesHash     string            `json:"rulesHash"`
	ContractsHash string            `json:"contractsHash"`
	Warnings      []string          `json:"warnings"`
	Files         []string          `json:"files"`
	QA            map[string]string `json:"qa"`
}
type StudioCatalog struct {
	Versions    []StudioVersion    `json:"versions"`
	Generations []StudioGeneration `json:"generations"`
}

func studioDir(a *App) string      { return filepath.Join(a.store.DataDir(), "devstudio") }
func studioDigest(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }
func studioWriteAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	f, e := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	if _, e = f.Write(data); e != nil {
		f.Close()
		return e
	}
	if e = f.Sync(); e != nil {
		f.Close()
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	return os.Rename(f.Name(), path)
}

var studioRuleRX = regexp.MustCompile(`(?m)^# Rule\s+(\d+):\s*(.+)$`)

func studioRuleTitles(b []byte) map[string]string {
	out := map[string]string{}
	for _, m := range studioRuleRX.FindAllSubmatch(b, -1) {
		out[string(m[1])] = strings.TrimSpace(string(m[2]))
	}
	return out
}
func studioRuleBodies(b []byte) map[string]string {
	matches := studioRuleRX.FindAllSubmatchIndex(b, -1)
	result := map[string]string{}
	for i, m := range matches {
		id := string(b[m[2]:m[3]])
		end := len(b)
		if i+1 < len(matches) {
			end = matches[i+1][0]
		}
		result[id] = strings.TrimSpace(string(b[m[0]:end]))
	}
	return result
}
func studioRuleDiff(before, after []byte) map[string]any {
	a, b := studioRuleTitles(before), studioRuleTitles(after)
	ab, bb := studioRuleBodies(before), studioRuleBodies(after)
	add, remove, modified, bodyChange := []string{}, []string{}, []string{}, []string{}
	for id, v := range b {
		if old, ok := a[id]; !ok {
			add = append(add, id+": "+v)
		} else {
			if old != v {
				modified = append(modified, id+": "+v)
			}
			if ab[id] != bb[id] {
				bodyChange = append(bodyChange, id+": "+v)
			}
		}
	}
	for id, v := range a {
		if _, ok := b[id]; !ok {
			remove = append(remove, id+": "+v)
		}
	}
	sort.Strings(add)
	sort.Strings(remove)
	sort.Strings(modified)
	sort.Strings(bodyChange)
	return map[string]any{"added": add, "removed": remove, "titleChanged": modified, "rulesChanged": bodyChange, "contentChanged": studioDigest(before) != studioDigest(after), "note": "قواعد تغییرکرده با مقایسه محتوای کامل هر Rule شناسایی می‌شوند؛ فعال‌سازی پس از بازبینی انجام شود."}
}
func studioLoad(a *App) (StudioCatalog, error) {
	dir := studioDir(a)
	if err := os.MkdirAll(filepath.Join(dir, "artifacts"), 0700); err != nil {
		return StudioCatalog{}, err
	}
	b, e := os.ReadFile(filepath.Join(dir, "catalog.json"))
	var c StudioCatalog
	if e == nil {
		if e = json.Unmarshal(b, &c); e != nil {
			return c, e
		}
	} else if !errors.Is(e, os.ErrNotExist) {
		return c, e
	}
	if len(c.Versions) == 0 {
		for _, entry := range []struct{ file, kind, name string }{{"RULES.md", "rules", "BRDP RULES — baseline"}, {"contracts.json", "contracts", "BRDP shared packages — reference"}} {
			raw, err := studioDefaults.ReadFile("devstudio_assets/" + entry.file)
			if err != nil {
				return c, err
			}
			id := entry.kind + "-" + studioDigest(raw)[:12]
			if err := studioWriteAtomic(filepath.Join(dir, entry.kind, id), raw); err != nil {
				return c, err
			}
			v := StudioVersion{ID: id, Kind: entry.kind, Name: entry.name, SHA256: studioDigest(raw), CreatedAt: nowISO(), Active: true}
			if entry.kind == "rules" {
				v.RuleCount = len(studioRuleTitles(raw))
			}
			if entry.kind == "contracts" {
				var obj map[string]any
				_ = json.Unmarshal(raw, &obj)
				v.Summary = map[string]any{"packages": obj["packages"]}
			}
			c.Versions = append(c.Versions, v)
		}
		if err := studioSave(a, c); err != nil {
			return c, err
		}
	}
	return c, nil
}
func studioSave(a *App, c StudioCatalog) error {
	b, e := json.MarshalIndent(c, "", "  ")
	if e != nil {
		return e
	}
	return studioWriteAtomic(filepath.Join(studioDir(a), "catalog.json"), b)
}
func studioActive(c StudioCatalog, kind string) (StudioVersion, bool) {
	for _, v := range c.Versions {
		if v.Kind == kind && v.Active {
			return v, true
		}
	}
	return StudioVersion{}, false
}
func studioVersionPath(a *App, v StudioVersion) string {
	return filepath.Join(studioDir(a), v.Kind, v.ID)
}
func studioAccess(a *App, w http.ResponseWriter, r *http.Request, requireAdmin bool) (*User, bool) {
	u, ok := a.requireUser(w, r)
	if !ok {
		return nil, false
	}
	if requireAdmin && u.Role != "ADMIN" {
		jsonError(w, 403, "فقط مدیر سامانه مجاز به تغییر استانداردهای توسعه است")
		return nil, false
	}
	return u, true
}
func (a *App) handleStudioGet(w http.ResponseWriter, r *http.Request) {
	if _, ok := studioAccess(a, w, r, false); !ok {
		return
	}
	studioMutex.Lock()
	defer studioMutex.Unlock()
	c, e := studioLoad(a)
	if e != nil {
		jsonError(w, 500, e.Error())
		return
	}
	jsonWrite(w, 200, map[string]any{"title": "BRDP Development Studio", "phase": "PILOT_WITH_GATES", "versions": c.Versions, "generations": c.Generations, "requirements": []string{"تحلیل تأییدشده", "Rulebook فعال", "سوئگر معتبر کتابخانه‌ها", "بررسی توسعه‌دهنده و Build در مونوریپوی اصلی"}, "warning": "این استودیو تنها Draft تولید می‌کند و تغییر مستقیمی در مخزن اصلی اعمال نمی‌کند."})
}
func studioExtractContracts(raw []byte) ([]byte, error) {
	zr, e := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if e != nil {
		return nil, fmt.Errorf("ZIP سوئگرها معتبر نیست: %w", e)
	}
	packages := map[string]any{}
	paths := map[string][]string{}
	exports := map[string]any{}
	var count int
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		count++
		if count > 3000 {
			return nil, errors.New("تعداد فایل‌های ZIP از حد مجاز بیشتر است")
		}
		path := strings.ReplaceAll(f.Name, "\\", "/")
		if strings.HasPrefix(path, "/") || strings.Contains(path, "../") {
			return nil, errors.New("مسیر غیرمجاز در ZIP")
		}
		for _, name := range []string{"ui", "engine", "utils"} {
			idx := strings.Index(path, "packages/"+name+"/")
			if idx < 0 {
				continue
			}
			suffix := path[idx+len("packages/"+name+"/"):]
			if suffix == "package.json" {
				if f.UncompressedSize64 > 100000 {
					return nil, errors.New("فایل package.json بیش از حد بزرگ است")
				}
				rc, e := f.Open()
				if e != nil {
					return nil, e
				}
				content, _ := io.ReadAll(io.LimitReader(rc, 100001))
				rc.Close()
				var pkg map[string]any
				if json.Unmarshal(content, &pkg) != nil {
					return nil, errors.New("package.json نامعتبر است")
				}
				packages[name] = map[string]any{"name": pkg["name"], "version": pkg["version"], "exports": pkg["exports"]}
				exports[name] = pkg["exports"]
			}
			if strings.HasPrefix(suffix, "src/") && (strings.HasSuffix(suffix, ".tsx") || strings.HasSuffix(suffix, ".ts")) {
				paths[name] = append(paths[name], suffix)
			}
		}
	}
	if len(packages) < 3 {
		return nil, errors.New("ZIP باید package.json هر سه کتابخانه ui، engine و utils را داشته باشد")
	}
	obj := map[string]any{"packages": packages, "sourcePaths": paths, "kind": "public-contract-manifest", "warning": "Manifest فقط سطح Public API و مسیر فایل‌ها را نشان می‌دهد؛ صحت کامل Types نیازمند Typecheck در Monorepo است."}
	return json.MarshalIndent(obj, "", "  ")
}
func (a *App) handleStudioUpload(w http.ResponseWriter, r *http.Request) {
	if _, ok := studioAccess(a, w, r, true); !ok {
		return
	}
	kind := r.PathValue("kind")
	if kind != "rules" && kind != "contracts" {
		jsonError(w, 400, "نوع استاندارد ناشناخته است")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 12<<20)
	if e := r.ParseMultipartForm(12 << 20); e != nil {
		jsonError(w, 413, "حجم فایل مجاز نیست")
		return
	}
	f, h, e := r.FormFile("file")
	if e != nil {
		jsonError(w, 400, "فایل انتخاب نشده است")
		return
	}
	defer f.Close()
	raw, e := io.ReadAll(io.LimitReader(f, 11<<20))
	if e != nil {
		jsonError(w, 400, e.Error())
		return
	}
	if kind == "rules" {
		if len(studioRuleTitles(raw)) == 0 {
			jsonError(w, 400, "فایل قوانین دارای ساختار Rule معتبر نیست")
			return
		}
		if !strings.HasSuffix(strings.ToLower(h.Filename), ".md") {
			jsonError(w, 400, "RULES.md مورد نیاز است")
			return
		}
	}
	if kind == "contracts" {
		raw, e = studioExtractContracts(raw)
		if e != nil {
			jsonError(w, 400, e.Error())
			return
		}
	}
	studioMutex.Lock()
	defer studioMutex.Unlock()
	c, e := studioLoad(a)
	if e != nil {
		jsonError(w, 500, e.Error())
		return
	}
	hash := studioDigest(raw)
	id := kind + "-" + hash[:12]
	for _, v := range c.Versions {
		if v.ID == id {
			jsonWrite(w, 200, map[string]any{"version": v, "unchanged": true})
			return
		}
	}
	v := StudioVersion{ID: id, Kind: kind, Name: filepath.Base(h.Filename), SHA256: hash, CreatedAt: nowISO(), RuleCount: len(studioRuleTitles(raw)), Active: false}
	if kind == "rules" {
		if current, ok := studioActive(c, kind); ok {
			previous, _ := os.ReadFile(studioVersionPath(a, current))
			v.Summary = studioRuleDiff(previous, raw)
		}
	}
	if e := studioWriteAtomic(studioVersionPath(a, v), raw); e != nil {
		jsonError(w, 500, e.Error())
		return
	}
	c.Versions = append(c.Versions, v)
	if e = studioSave(a, c); e != nil {
		jsonError(w, 500, e.Error())
		return
	}
	jsonWrite(w, 201, map[string]any{"version": v, "message": "نسخه جدید ثبت شد؛ برای استفاده باید صریحاً فعال شود."})
}
func (a *App) handleStudioActivate(w http.ResponseWriter, r *http.Request) {
	if _, ok := studioAccess(a, w, r, true); !ok {
		return
	}
	id := r.PathValue("id")
	studioMutex.Lock()
	defer studioMutex.Unlock()
	c, e := studioLoad(a)
	if e != nil {
		jsonError(w, 500, e.Error())
		return
	}
	found, kind := false, ""
	for _, v := range c.Versions {
		if v.ID == id {
			found = true
			kind = v.Kind
		}
	}
	if !found {
		jsonError(w, 404, "نسخه یافت نشد")
		return
	}
	for i := range c.Versions {
		if c.Versions[i].Kind == kind {
			c.Versions[i].Active = c.Versions[i].ID == id
		}
	}
	if e = studioSave(a, c); e != nil {
		jsonError(w, 500, e.Error())
		return
	}
	jsonWrite(w, 200, map[string]any{"active": id, "kind": kind})
}
func (a *App) handleStudioDiff(w http.ResponseWriter, r *http.Request) {
	if _, ok := studioAccess(a, w, r, false); !ok {
		return
	}
	id := r.PathValue("id")
	studioMutex.Lock()
	defer studioMutex.Unlock()
	c, e := studioLoad(a)
	if e != nil {
		jsonError(w, 500, e.Error())
		return
	}
	var chosen *StudioVersion
	for i := range c.Versions {
		if c.Versions[i].ID == id {
			chosen = &c.Versions[i]
		}
	}
	if chosen == nil || chosen.Kind != "rules" {
		jsonError(w, 404, "نسخه قوانین یافت نشد")
		return
	}
	after, e := os.ReadFile(studioVersionPath(a, *chosen))
	if e != nil {
		jsonError(w, 500, e.Error())
		return
	}
	before := []byte{}
	if active, ok := studioActive(c, "rules"); ok && active.ID != id {
		before, _ = os.ReadFile(studioVersionPath(a, active))
	}
	jsonWrite(w, 200, map[string]any{"version": *chosen, "diff": studioRuleDiff(before, after)})
}

type StudioField struct {
	Name     string `json:"name"`
	Label    string `json:"label"`
	Type     string `json:"type"`
	Required bool   `json:"required"`
}
type StudioSpec struct {
	Feature    string        `json:"feature"`
	Title      string        `json:"title"`
	Endpoint   string        `json:"endpoint"`
	Method     string        `json:"method"`
	Fields     []StudioField `json:"fields"`
	Origin     string        `json:"origin"`
	AnalysisID int           `json:"analysisId"`
	Evidence   string        `json:"evidence"`
}

var studioIdentifier = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*$`)
var studioFeature = regexp.MustCompile(`^[a-z][a-z0-9-]{2,59}$`)

func studioSafeType(t string) string {
	// JS/TS consumer types describe the approved BFF contract, not Java/OpenAPI spellings.
	// Avoid using JavaScript number for 64-bit identifiers beyond Number.MAX_SAFE_INTEGER.
	normalized := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(t), " ", ""))
	switch normalized {
	case "number", "integer", "int", "int32", "int64", "long", "short", "float", "double", "decimal", "integer($int32)", "integer($int64)", "number($double)", "number($float)":
		return "number"
	case "boolean", "bool":
		return "boolean"
	case "object", "map":
		return "Record<string, unknown>"
	case "array", "array<object>", "object[]":
		return "unknown[]"
	case "string", "date", "date-time", "uuid", "char":
		return "string"
	default:
		return "string"
	}
}
func studioCCMSPilot() StudioSpec {
	return StudioSpec{Feature: "support-deposit-profile", Title: "جست‌وجوی پروفایل سپرده پشتیبان", Endpoint: "/api/ccms/supportDepositProfile", Method: "GET", Fields: []StudioField{{"code", "کد", "number", false}, {"desc", "شرح", "string", false}}, Origin: "CCMS_EXISTING_IMPLEMENTATION_PILOT", Evidence: "ccms/src/pages/basic-info/support-deposit-profile/support-deposit-profile-page.tsx + src/services/url.ts"}
}

// studioGetCandidateServices is read-only. It never modifies Analysis Model.
func studioGetCandidateServices(a *App, id int, user *User) ([]map[string]any, error) {
	a.store.mu.RLock()
	defer a.store.mu.RUnlock()
	run := a.store.runByIDLocked(id)
	if run == nil || !a.store.hasTeamAccessLocked(user.ID, user.Role, run.TeamID) {
		return nil, errors.New("تحلیل معتبر یا مجوز دسترسی یافت نشد")
	}
	if run.Analysis == nil {
		return nil, errors.New("داده تحلیلی یافت نشد")
	}
	var out []map[string]any
	for _, v := range asSlice(run.Analysis["services"]) {
		m := anyMap(v)
		c := anyMap(m["effectiveContract"])
		fields := 0
		for _, v := range asSlice(m["requestFields"]) {
			f := anyMap(v)
			if studioIdentifier.MatchString(pstr(f, "technicalName")) && pstr(f, "evidenceSource") != "API_DOC_ONLY" {
				fields++
			}
		}
		response := map[string]bool{}
		for _, v := range asSlice(m["responseFields"]) {
			response[strings.ToLower(pstr(anyMap(v), "technicalName"))] = true
		}
		method := strings.ToUpper(pstr(c, "method"))
		endpoint := pstr(c, "endpoint")
		reason := ""
		if method != "GET" {
			reason = "پایلوت فعلی فقط GET را پشتیبانی می‌کند"
		} else if !strings.HasPrefix(endpoint, "/") || strings.ContainsAny(endpoint, "{}") {
			reason = "Endpoint دارای پارامتر مسیر یا فاقد ساختار مناسب است"
		} else if fields == 0 {
			reason = "فیلد ورودی تأییدشده برای جست‌وجو وجود ندارد"
		} else if !(response["items"] && response["totalcount"]) {
			reason = "خروجی صفحه‌بندی items / totalCount در شواهد تأیید نشده است"
		}
		out = append(out, map[string]any{"serviceId": pstr(m, "serviceId"), "name": pstr(m, "businessName", "technicalName"), "method": method, "endpoint": endpoint, "inputFields": fields, "eligible": reason == "", "reason": reason})
	}
	return out, nil
}
func studioFromRun(a *App, id int, serviceID string, user *User) (StudioSpec, error) {
	if serviceID == "" {
		return StudioSpec{}, errors.New("انتخاب صریح سرویس برای تولید کد الزامی است")
	}
	candidates, e := studioGetCandidateServices(a, id, user)
	if e != nil {
		return StudioSpec{}, e
	}
	allowed := false
	for _, c := range candidates {
		if c["serviceId"] == serviceID {
			if c["eligible"] != true {
				return StudioSpec{}, fmt.Errorf("سرویس آماده نیست: %v", c["reason"])
			}
			allowed = true
			break
		}
	}
	if !allowed {
		return StudioSpec{}, errors.New("سرویس موردنظر در تحلیل معتبر نیست")
	}
	a.store.mu.RLock()
	defer a.store.mu.RUnlock()
	run := a.store.runByIDLocked(id)
	if run == nil {
		return StudioSpec{}, errors.New("تحلیل یافت نشد")
	}
	if run.Status != "COMPLETED" {
		return StudioSpec{}, fmt.Errorf("وضعیت تحلیل %s است؛ ابتدا تحلیل تکمیل شود", run.Status)
	}
	for _, v := range a.store.state.Reviews {
		if v.RunID == id && v.Status == "OPEN" {
			return StudioSpec{}, errors.New("Review باز وجود دارد؛ ابتدا تعیین تکلیف شود")
		}
	}
	for _, v := range asSlice(run.Analysis["services"]) {
		svc := anyMap(v)
		if pstr(svc, "serviceId") != serviceID {
			continue
		}
		contract := anyMap(svc["effectiveContract"])
		endpoint := pstr(contract, "endpoint")
		fields := []StudioField{}
		for _, v := range asSlice(svc["requestFields"]) {
			f := anyMap(v)
			ec := anyMap(f["effectiveContract"])
			name := pstr(f, "technicalName")
			if !studioIdentifier.MatchString(name) || pstr(f, "evidenceSource") == "API_DOC_ONLY" {
				continue
			}
			fields = append(fields, StudioField{Name: name, Label: pstr(f, "businessLabel", "technicalName"), Type: studioSafeType(pstr(ec, "dataType")), Required: ec["required"] == true})
		}
		if len(fields) > 20 {
			return StudioSpec{}, errors.New("بیش از ۲۰ فیلد در سرویس وجود دارد؛ طراحی فرم نیازمند تقسیم‌بندی است")
		}
		slug := regexp.MustCompile(`[^a-z0-9-]+`).ReplaceAllString(strings.ToLower(serviceID), "-")
		slug = strings.Trim(slug, "-")
		if len(slug) < 3 {
			slug = "service-" + strconv.Itoa(id)
		}
		if len(slug) > 40 {
			slug = slug[:40]
		}
		slug = "run-" + strconv.Itoa(id) + "-" + slug
		return StudioSpec{Feature: slug, Title: pstr(svc, "businessName", "technicalName"), Endpoint: endpoint, Method: "GET", Fields: fields, Origin: "APPROVED_ANALYSIS", AnalysisID: id, Evidence: "Swagger-verified GET+items+totalCount; service=" + serviceID}, nil
	}
	return StudioSpec{}, errors.New("سرویس انتخاب‌شده وجود ندارد")
}
func (a *App) handleStudioCandidates(w http.ResponseWriter, r *http.Request) {
	user, ok := studioAccess(a, w, r, false)
	if !ok {
		return
	}
	id, e := strconv.Atoi(r.PathValue("id"))
	if e != nil || id < 1 {
		jsonError(w, 400, "شناسه تحلیل معتبر نیست")
		return
	}
	list, e := studioGetCandidateServices(a, id, user)
	if e != nil {
		jsonError(w, 404, e.Error())
		return
	}
	jsonWrite(w, 200, map[string]any{"analysisId": id, "candidates": list, "note": "سرویس باید صریحاً انتخاب شود و سوئگر صفحه‌بندی و پاسخ آن در Swagger تأیید شده باشد."})
}
func studioValidate(s StudioSpec) error {
	if !studioFeature.MatchString(s.Feature) {
		return errors.New("شناسه بیزنس باید kebab-case باشد")
	}
	if s.Method != "GET" || !strings.HasPrefix(s.Endpoint, "/") || strings.ContainsAny(s.Endpoint, "\n\r\"'`\\$") {
		return errors.New("برای پایلوت تنها GET با Endpoint معتبر پشتیبانی می‌شود")
	}
	seen := map[string]bool{}
	if len(s.Fields) == 0 || len(s.Fields) > 20 {
		return errors.New("تعداد فیلدهای ورودی باید بین ۱ و ۲۰ باشد")
	}
	for _, f := range s.Fields {
		if !studioIdentifier.MatchString(f.Name) || seen[f.Name] {
			return errors.New("نام فیلد نامعتبر یا تکراری است")
		}
		seen[f.Name] = true
	}
	return nil
}
func studioFileSet(s StudioSpec, rv, cv StudioVersion) map[string][]byte {
	q := func(x string) string { b, _ := json.Marshal(x); return string(b) }
	tstype := func(f StudioField) string { return studioSafeType(f.Type) }
	var props, rows, columns strings.Builder
	for _, f := range s.Fields {
		fmt.Fprintf(&props, "  %s?: %s;\n", f.Name, tstype(f))
		typeName := "input"
		if tstype(f) == "number" {
			typeName = "numeric"
		}
		if tstype(f) == "boolean" {
			typeName = "checkbox"
		}
		fmt.Fprintf(&rows, "          { name: %s, type: %s, label: %s },\n", q(f.Name), q(typeName), q(f.Label))
		fmt.Fprintf(&columns, "        { key: %s, dataIndex: %s, title: %s, align: 'center' },\n", q(f.Name), q(f.Name), q(f.Label))
	}
	fileBase := "src/features/" + s.Feature + "/"
	model := "// Generated from approved evidence. Do not treat inferred fields as confirmed.\nexport interface SearchFilters {\n" + props.String() + "}\nexport interface SearchResultRow extends Record<string, unknown> { id?: number | string; }\nexport interface ListResult { items: SearchResultRow[]; totalCount: number; }\n"
	state := `import type { SearchFilters } from './models';
export const SEARCH_KEY = ` + q(s.Feature+"-search") + `;
export const createQueryKey = (filters: SearchFilters | null, page: number, size: number, revision = 0) =>
  [SEARCH_KEY, page, size, filters ? JSON.stringify(filters) : 'not-submitted', revision] as const;
export const serializeSearch = (filters: SearchFilters | null, page: number, size: number): string => {
  const params = new URLSearchParams({ pageNumber: String(page), pageSize: String(size) });
  if (filters) Object.entries(filters).forEach(([key, value]) => {
    if (value !== undefined && value !== null && value !== '') params.set(key, String(value));
  });
  return params.toString();
};
export const normalizeSearch = (filters: SearchFilters): SearchFilters => ({ ...filters });
`
	service := "import type { SearchFilters } from './models';\nimport { serializeSearch } from './search-state';\nexport const featureEndpoint = " + q(s.Endpoint) + ";\nexport const getSearchURL = (filters: SearchFilters | null, page: number, size: number): string =>\n  `${featureEndpoint}?${serializeSearch(filters, page, size)}`;\n"
	page := `import { useState } from 'react';
import { Content, GenerativeTable, useTablePagination, ErrorAlert } from '@brdp/ui';
import { useControlledForm } from '@brdp/ui/form';
import { useGet } from '@brdp/engine';
import type { SearchFilters, ListResult } from './models';
import { createQueryKey, normalizeSearch } from './search-state';
import { getSearchURL } from './services';

export const FeatureSearchPage = () => {
  const [criteria, setCriteria] = useState<SearchFilters | null>(null);
  const [revision, setRevision] = useState(0);
  const { ControlledForm } = useControlledForm<SearchFilters>({ id: ` + q(s.Feature+"-form") + ` });
  const { currentPage, PAGE_SIZE, resetPage, tableConfig, tableFromIndex } = useTablePagination();
  const url = getSearchURL(criteria, currentPage, PAGE_SIZE);
  // useGet generic is resultData contract, NOT the outer response envelope (Rule 60).
  const { data, isFetching, error } = useGet<ListResult>(
    createQueryKey(criteria, currentPage, PAGE_SIZE, revision), url,
    { raw: true, enable: criteria !== null, hasPagination: true },
  );
  // Incrementing the key explicitly supports submitting identical criteria again.
  // No synchronous mutate(): React batches page reset and criteria update.
  const submit = (filters: SearchFilters) => { resetPage(); setCriteria(normalizeSearch(filters)); setRevision(x => x + 1); };
  const reset = () => { setCriteria(null); setRevision(0); resetPage(); };
  return <Content title={` + q(s.Title) + `}>
    {error ? <ErrorAlert errorMessage={String(error)} /> : null}
    <ControlledForm onSubmit={submit} onReset={reset} submitLabel="جست‌وجو" resetLabel="پاک‌کردن" fields={[
` + rows.String() + `    ]} />
    <GenerativeTable id={` + q(s.Feature+"-table") + `} rowKey="id"
      loading={isFetching} fromIndex={tableFromIndex}
      pagination={tableConfig(data?.resultData?.totalCount ?? 0)}
      data={data?.resultData?.items ?? []} columns={[
` + columns.String() + `      ]} />
  </Content>;
};
`
	specBytes, _ := json.MarshalIndent(s, "", "  ")
	manifest := map[string]any{"analysisId": s.AnalysisID, "origin": s.Origin, "rulesVersion": rv.ID, "rulesSHA256": rv.SHA256, "contractVersion": cv.ID, "contractSHA256": cv.SHA256, "integrationStatus": "DEVELOPER_REVIEW_REQUIRED", "generatedAt": nowISO(), "limitations": []string{"فقط قابلیت جست‌وجوی read-only تولید شده است؛ CRUD، Auth، Route، Menu و i18n نیازمند سوئگر پروژه میزبان هستند.", "Build کامل با pnpm/Rsbuild باید در Monorepo سازمان اجرا شود."}}
	manifestBytes, _ := json.MarshalIndent(manifest, "", "  ")
	qa := `# BRDP Development Studio · QA Handoff

- [ ] Compare generated endpoint with the active team Swagger; no inferred methods allowed.
- [ ] Check actual installed @brdp package versions against contract snapshot.
- [ ] Run pnpm install --frozen-lockfile (in approved workspace only).
- [ ] Run pnpm --filter ccms check-types, lint and build (or matching monorepo scripts).
- [ ] Verify routing, authorization and i18n with Cockpit; none are auto-overwritten.
- [ ] Test empty criteria, repeat submit, reset, pagination and server errors.
- [ ] Obtain developer sign-off before merge. No automatic PR or merge.
`
	return map[string][]byte{fileBase + "models.ts": []byte(model), fileBase + "search-state.ts": []byte(state), fileBase + "services.ts": []byte(service), fileBase + "feature-search-page.tsx": []byte(page), "evidence/UI_SPEC.json": specBytes, "evidence/GENERATION_MANIFEST.json": manifestBytes, "QA_HANDOFF.md": []byte(qa)}
}
func studioZip(files map[string][]byte) ([]byte, error) {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, name := range names {
		w, e := z.Create(name)
		if e != nil {
			return nil, e
		}
		if _, e = w.Write(files[name]); e != nil {
			return nil, e
		}
	}
	if e := z.Close(); e != nil {
		return nil, e
	}
	return b.Bytes(), nil
}
func (a *App) handleStudioGenerate(w http.ResponseWriter, r *http.Request) {
	user, ok := studioAccess(a, w, r, false)
	if !ok {
		return
	}
	var in struct {
		AnalysisID int    `json:"analysisId"`
		Pilot      string `json:"pilot"`
		ServiceID  string `json:"serviceId"`
	}
	if decodeJSON(r, &in) != nil {
		jsonError(w, 400, "درخواست نامعتبر است")
		return
	}
	var spec StudioSpec
	var err error
	if in.Pilot == "ccms-support-deposit-profile" && in.AnalysisID == 0 {
		spec = studioCCMSPilot()
	} else if in.AnalysisID > 0 {
		spec, err = studioFromRun(a, in.AnalysisID, in.ServiceID, user)
	} else {
		jsonError(w, 400, "یک تحلیل تأییدشده یا پایلوت CCMS انتخاب شود")
		return
	}
	if err != nil {
		jsonError(w, 422, err.Error())
		return
	}
	if err = studioValidate(spec); err != nil {
		jsonError(w, 422, err.Error())
		return
	}
	studioMutex.Lock()
	defer studioMutex.Unlock()
	c, err := studioLoad(a)
	if err != nil {
		jsonError(w, 500, err.Error())
		return
	}
	rules, rok := studioActive(c, "rules")
	contracts, cok := studioActive(c, "contracts")
	if !rok || !cok {
		jsonError(w, 409, "Rulebook و سوئگرهای فعال نیاز است")
		return
	}
	files := studioFileSet(spec, rules, contracts)
	z, err := studioZip(files)
	if err != nil {
		jsonError(w, 500, err.Error())
		return
	}
	id := fmt.Sprintf("draft-%s-%s", time.Now().UTC().Format("20060102T150405"), studioDigest(z)[:9])
	if err = studioWriteAtomic(filepath.Join(studioDir(a), "artifacts", id+".zip"), z); err != nil {
		jsonError(w, 500, err.Error())
		return
	}
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	g := StudioGeneration{ID: id, Feature: spec.Feature, AnalysisID: spec.AnalysisID, Kind: spec.Origin, CreatedAt: nowISO(), RulesHash: rules.SHA256, ContractsHash: contracts.SHA256, Status: "DEVELOPER_REVIEW_REQUIRED", Files: names, Warnings: []string{"بدون Build واقعی Monorepo و تأیید توسعه‌دهنده قابلیت Merge ندارد.", "تنها جست‌وجوی read-only اجرا شده و توسعه CRUD در گام کنترل‌شده بعدی قرار دارد."}, QA: map[string]string{"static": "GENERATED_WITH_BOUNDED_TEMPLATES", "tsc": "NOT_RUN_FOR_THIS_DRAFT", "lint": "NOT_RUN_FOR_THIS_DRAFT", "rsbuild": "NOT_RUN_FOR_THIS_DRAFT", "behavior": "REQUIRES_DEVELOPER_ACCEPTANCE"}}
	c.Generations = append(c.Generations, g)
	if err = studioSave(a, c); err != nil {
		jsonError(w, 500, err.Error())
		return
	}
	jsonWrite(w, 201, map[string]any{"generation": g, "download": "/api/studio/artifacts/" + id})
}
func (a *App) handleStudioDownload(w http.ResponseWriter, r *http.Request) {
	if _, ok := studioAccess(a, w, r, false); !ok {
		return
	}
	id := r.PathValue("id")
	if !regexp.MustCompile(`^draft-[0-9T]+-[0-9a-f]{9}$`).MatchString(id) {
		jsonError(w, 404, "خروجی یافت نشد")
		return
	}
	studioMutex.Lock()
	c, e := studioLoad(a)
	studioMutex.Unlock()
	if e != nil {
		jsonError(w, 500, e.Error())
		return
	}
	found := false
	for _, g := range c.Generations {
		if g.ID == id {
			found = true
		}
	}
	if !found {
		jsonError(w, 404, "خروجی یافت نشد")
		return
	}
	data, e := os.ReadFile(filepath.Join(studioDir(a), "artifacts", id+".zip"))
	if e != nil {
		jsonError(w, 404, "فایل خروجی یافت نشد")
		return
	}
	if r.URL.Query().Has("exportStyle") {
		data, e = styleLegacyStudioArchive(data, requestedExportStyle(r))
		if e != nil {
			jsonError(w, 500, "آماده‌سازی خروجی توسعه ناموفق بود.")
			return
		}
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", id+".zip"))
	w.Write(data)
}
func styleLegacyStudioArchive(data []byte, style string) ([]byte, error) {
	input, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}
	var result bytes.Buffer
	out := zip.NewWriter(&result)
	defer out.Close()
	for _, entry := range input.File {
		if entry.Name != "QA_HANDOFF.md" {
			if err := out.Copy(entry); err != nil {
				return nil, err
			}
			continue
		}
		file, err := entry.Open()
		if err != nil {
			return nil, err
		}
		body, err := io.ReadAll(file)
		_ = file.Close()
		if err != nil {
			return nil, err
		}
		dest, err := out.Create(entry.Name)
		if err != nil {
			return nil, err
		}
		if _, err := io.WriteString(dest, styleReportMarkdown(string(body), style, swaggerTargets{})); err != nil {
			return nil, err
		}
	}
	if err := out.Close(); err != nil {
		return nil, err
	}
	return result.Bytes(), nil
}
func (a *App) handleStudioReport(w http.ResponseWriter, r *http.Request) {
	if _, ok := studioAccess(a, w, r, false); !ok {
		return
	}
	studioMutex.Lock()
	c, e := studioLoad(a)
	studioMutex.Unlock()
	if e != nil {
		jsonError(w, 500, e.Error())
		return
	}
	kinds := map[string]int{}
	for _, g := range c.Generations {
		kinds[g.Status]++
	}
	jsonWrite(w, 200, map[string]any{"draftCount": len(c.Generations), "byStatus": kinds, "qualityGate": map[string]string{"contract": "SUPPORTED_SOURCE_SNAPSHOT", "generator": "DETERMINISTIC_AND_REVIEW_GATED", "typescript": "NEEDS_REAL_WORKSPACE", "lint": "NEEDS_REAL_WORKSPACE", "rsbuild": "NEEDS_REAL_WORKSPACE", "behavior": "FIXTURE_ONLY"}, "rollout": "Feature-by-feature, approved analysis only; no automatic repo writes."})
}

// Ensure that each request is authenticated and that source version changes do
// not silently mutate existing generated drafts. Catalog pins exact hashes.
func (a *App) studioRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/studio", a.handleStudioGet)
	mux.HandleFunc("GET /api/studio/report", a.handleStudioReport)
	mux.HandleFunc("GET /api/studio/analysis/{id}/candidates", a.handleStudioCandidates)
	mux.HandleFunc("POST /api/studio/upload/{kind}", a.handleStudioUpload)
	mux.HandleFunc("POST /api/studio/versions/{id}/activate", a.handleStudioActivate)
	mux.HandleFunc("GET /api/studio/versions/{id}/diff", a.handleStudioDiff)
	mux.HandleFunc("POST /api/studio/generate", a.handleStudioGenerate)
	mux.HandleFunc("GET /api/studio/artifacts/{id}", a.handleStudioDownload)
}

var _ = strconv.Atoi
