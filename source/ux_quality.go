package main

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"image"
	"image/color"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Output enhancement is deliberately independent of the tested analysis engine.
// Extract only evidenced enum/config identifiers, never invent their values.
var enumMention = regexp.MustCompile(`(?i)(?:enums?\.)?[A-Za-z][A-Za-z0-9_]*(?:Enum|TypeEnum)\b`)
var configMention = regexp.MustCompile(`\b[A-Z][A-Za-z0-9]*(?:_[A-Za-z0-9]+){2,}\b`)

func annotateOutputEvidence(a map[string]any, sourceText, sourcePath string) {
	seen := map[string]bool{}
	var enums, configs []any
	for _, match := range enumMention.FindAllString(sourceText, -1) {
		key := strings.TrimPrefix(match, "enums.")
		if seen["enum:"+key] {
			continue
		}
		seen["enum:"+key] = true
		fields := []string{}
		for _, s := range asSlice(a["services"]) {
			for _, fv := range append(asSlice(anyMap(s)["requestFields"]), asSlice(anyMap(s)["responseFields"])...) {
				f := anyMap(fv)
				src := fmt.Sprint(f["documentContract"], " ", f["effectiveContract"])
				if strings.Contains(strings.ToLower(src), strings.ToLower(key)) {
					fields = append(fields, pstr(f, "technicalName"))
				}
			}
		}
		enums = append(enums, map[string]any{"name": key, "fieldRefs": fields, "values": []any{}, "source": "API_DOC", "note": "شناسه از مستند استخراج شده؛ مقادیر تنها با شاهد صریح معتبرند."})
	}
	for _, match := range configMention.FindAllString(sourceText, -1) {
		if !strings.Contains(strings.ToLower(match), "support") && !strings.Contains(strings.ToLower(match), "config") && !strings.Contains(strings.ToLower(match), "enable") {
			continue
		}
		if seen["config:"+match] {
			continue
		}
		seen["config:"+match] = true
		configs = append(configs, map[string]any{"name": match, "description": "کلید تنظیم شناسایی‌شده در مستند", "condition": "برای مقدار، وضعیت پیش‌فرض و اثر بر UI به شرح مستند مبدأ مراجعه شود.", "source": "API_DOC"})
	}
	// Structured Word tables are a stronger source than nearby free text.
	for _, table := range readDOCXTables(sourcePath) {
		if len(table) < 2 {
			continue
		}
		header := strings.ToLower(strings.Join(table[0], " "))
		if strings.Contains(header, "enum") && (strings.Contains(header, "مقادیر") || strings.Contains(header, "value")) {
			grouped := map[string]map[string]any{}
			previousName, previousField := "", ""
			for _, row := range table[1:] {
				if len(row) < 5 {
					continue
				}
				name := strings.TrimSpace(row[1])
				if name == "" {
					name = previousName
				} else {
					previousName = name
				}
				field := strings.TrimSpace(row[2])
				if field == "" {
					field = previousField
				} else {
					previousField = field
				}
				if name == "" || name == "نام enum" || strings.TrimSpace(row[3]) == "" {
					continue
				}
				x := grouped[name]
				if x == nil {
					x = map[string]any{"name": name, "fieldRefs": []any{field}, "values": []any{}, "source": "DOCX_TABLE", "note": "مقادیر مستندشده در جدول Enum منبع"}
					grouped[name] = x
				}
				code := strings.TrimSpace(row[4])
				if len(row) == 5 && docxEnumCode.MatchString(strings.TrimSpace(row[3])) {
					code = strings.TrimSpace(row[3])
				}
				x["values"] = append(asSlice(x["values"]), map[string]any{"value": strings.TrimSpace(row[3]), "code": code, "description": func() string {
					if len(row) > 5 {
						return strings.TrimSpace(row[5])
					}
					if docxEnumCode.MatchString(strings.TrimSpace(row[3])) {
						return strings.TrimSpace(row[4])
					}
					return ""
				}()})
			}
			names := make([]string, 0, len(grouped))
			for name := range grouped {
				names = append(names, name)
			}
			sort.Strings(names)
			for _, name := range names {
				v := grouped[name]
				found := false
				for i, e := range enums {
					if strings.EqualFold(pstr(anyMap(e), "name"), name) {
						enums[i] = v
						found = true
						break
					}
				}
				if !found {
					enums = append(enums, v)
				}
			}
		}
		if strings.Contains(header, "کانفیگ") && len(table[0]) >= 4 {
			for _, row := range table[1:] {
				if len(row) < 4 {
					continue
				}
				key := normalizeConfigKey(row[1])
				if key == "" || strings.Contains(row[1], "نام کانفیگ") {
					continue
				}
				obj := map[string]any{"name": key, "description": strings.TrimSpace(row[2]), "condition": strings.TrimSpace(row[3]), "source": "DOCX_TABLE"}
				found := false
				for i, c := range configs {
					if strings.EqualFold(pstr(anyMap(c), "name"), key) {
						configs[i] = obj
						found = true
						break
					}
				}
				if !found {
					configs = append(configs, obj)
				}
			}
		}
	}
	a["enums"] = mergeTitledDOCXEnums(enums, sourcePath)
	a["configs"] = configs
}

func readDOCXTables(path string) [][][]string {
	z, err := zip.OpenReader(path)
	if err != nil {
		return nil
	}
	defer z.Close()
	var r io.ReadCloser
	for _, f := range z.File {
		if f.Name == "word/document.xml" {
			r, err = f.Open()
			break
		}
	}
	if r == nil || err != nil {
		return nil
	}
	defer r.Close()
	d := xml.NewDecoder(r)
	tables := [][][]string{}
	var table [][]string
	var row []string
	cell := ""
	depthTable, depthRow, depthCell, depthT := 0, 0, 0, 0
	for {
		tok, e := d.Token()
		if e != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "tbl":
				depthTable++
				if depthTable == 1 {
					table = nil
				}
			case "tr":
				if depthTable == 1 {
					depthRow++
					row = nil
				}
			case "tc":
				if depthTable == 1 && depthRow > 0 {
					depthCell++
					cell = ""
				}
			case "t":
				if depthCell > 0 {
					depthT++
				}
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "t":
				if depthT > 0 {
					depthT--
				}
			case "p":
				if depthCell > 0 {
					cell += " "
				}
			case "tc":
				if depthCell > 0 {
					depthCell--
					if depthCell == 0 {
						row = append(row, strings.TrimSpace(cell))
					}
				}
			case "tr":
				if depthRow > 0 {
					depthRow--
					if depthRow == 0 {
						table = append(table, row)
					}
				}
			case "tbl":
				if depthTable > 0 {
					depthTable--
					if depthTable == 0 {
						tables = append(tables, table)
					}
				}
			}
		case xml.CharData:
			if depthT > 0 && depthCell > 0 {
				cell += string(t)
			}
		}
	}
	return tables
}

func sourceImageEvidence(docPath string, uiPaths []string, dir string) []any {
	dest := filepath.Join(dir, "media")
	_ = os.MkdirAll(dest, 0755)
	var files []any
	put := func(data []byte, ext, source string) {
		if len(files) >= 40 || len(data) == 0 || len(data) > 4<<20 {
			return
		}
		ext = strings.ToLower(ext)
		if ext != ".png" && ext != ".jpg" && ext != ".jpeg" && ext != ".webp" {
			return
		}
		if strings.Contains(source, "جاسازی") && (ext == ".jpg" || ext == ".jpeg" || ext == ".png") {
			if dim, _, e := image.DecodeConfig(bytes.NewReader(data)); e == nil {
				// Word cover-page ornaments and company logos are not UI screenshots.
				if dim.Width < 260 || dim.Height < 100 || float64(dim.Height)/float64(dim.Width) > 1.25 {
					return
				}
				if ext == ".png" && dim.ColorModel != color.RGBAModel && dim.ColorModel != color.GrayModel {
					// Sample sparse alpha values: skip transparent decorative images.
					decoded, _, decodeErr := image.Decode(bytes.NewReader(data))
					if decodeErr == nil {
						bounds := decoded.Bounds()
						transparent, sampled := 0, 0
						for y := bounds.Min.Y; y < bounds.Max.Y; y += max(1, bounds.Dy()/24) {
							for x := bounds.Min.X; x < bounds.Max.X; x += max(1, bounds.Dx()/24) {
								_, _, _, alpha := decoded.At(x, y).RGBA()
								if alpha < 50000 {
									transparent++
								}
								sampled++
							}
						}
						if sampled > 0 && transparent*20 > sampled {
							return
						}
					}
				}
			}
		}
		name := fmt.Sprintf("evidence-%02d%s", len(files)+1, ext)
		if os.WriteFile(filepath.Join(dest, name), data, 0644) == nil {
			files = append(files, map[string]any{"path": "media/" + name, "source": source})
		}
	}
	for _, p := range uiPaths {
		if b, err := os.ReadFile(p); err == nil {
			put(b, filepath.Ext(p), "تصویر UI بارگذاری‌شده")
		}
	}
	if z, err := zip.OpenReader(docPath); err == nil {
		defer z.Close()
		for _, f := range z.File {
			if !strings.HasPrefix(f.Name, "word/media/") {
				continue
			}
			if f.UncompressedSize64 > 4<<20 {
				continue
			}
			rd, e := f.Open()
			if e != nil {
				continue
			}
			b, e := io.ReadAll(io.LimitReader(rd, 4<<20))
			_ = rd.Close()
			if e == nil {
				before := len(files)
				put(b, filepath.Ext(f.Name), "تصویر جاسازی‌شده در API Doc")
				if len(files) > before {
					anyMap(files[len(files)-1])["originalMediaFile"] = filepath.Base(f.Name)
				}
			}
		}
	}
	return files
}

func aggregateFieldArray(v any) []any {
	out := []any{}
	for _, x := range asSlice(v) {
		m := anyMap(x)
		if pstr(m, "technicalName") == "" {
			continue
		}
		out = append(out, m)
	}
	return out
}
func ensureAggregateService(a map[string]any, candidate map[string]any) error {
	ref := pstr(candidate, "aggregateId")
	if ref == "" {
		return fmt.Errorf("شناسه Aggregate تعریف نشده است")
	}
	if !strings.EqualFold(pstr(candidate, "status"), "APPROVED") {
		return fmt.Errorf("ابتدا Aggregate را تایید کنید")
	}
	services := asSlice(a["services"])
	for _, v := range services {
		if pstr(anyMap(v), "serviceId") == ref {
			return nil
		}
	}
	sources := stringSlice(candidate["serviceRefs"])
	if len(sources) < 2 {
		return fmt.Errorf("Aggregate باید دست‌کم دو سرویس معتبر داشته باشد")
	}
	valid := map[string]bool{}
	for _, v := range services {
		valid[pstr(anyMap(v), "serviceId")] = true
	}
	for _, s := range sources {
		if !valid[s] {
			return fmt.Errorf("سرویس مبنا %s در تحلیل موجود نیست", s)
		}
	}
	name := pstr(candidate, "name")
	if name == "" {
		name = "سرویس تجمیعی " + ref
	}
	agg := map[string]any{"serviceId": ref, "businessName": name, "technicalName": ref, "usageType": "AGGREGATE", "parentOf": sources, "effectiveContract": map[string]any{"method": "POST", "endpoint": "پیشنهادی – نیازمند طراحی Backend", "operationId": ref}, "requestFields": aggregateFieldArray(candidate["request"]), "responseFields": aggregateFieldArray(candidate["response"]), "constraints": asSlice(candidate["constraints"]), "documentationStatus": "PROPOSED_NOT_IMPLEMENTED"}
	a["services"] = append(services, agg)
	for _, v := range services {
		s := anyMap(v)
		if containsRef(sources, pstr(s, "serviceId")) {
			refs := stringSlice(s["parentAggregateRefs"])
			exists := false
			for _, v := range refs {
				if v == ref {
					exists = true
				}
			}
			if !exists {
				s["parentAggregateRefs"] = append(refs, ref)
			}
		}
	}
	a["analysisSummary"] = summaryFromAnalysis(a)
	return nil
}
func aggregateCandidateIssue(a, candidate map[string]any) string {
	valid := map[string]bool{}
	servicesWithInputs := map[string]bool{}
	for _, item := range asSlice(a["services"]) {
		service := anyMap(item)
		if !strings.EqualFold(pstr(service, "usageType"), "AGGREGATE") && pstr(service, "serviceId") != "" {
			valid[pstr(service, "serviceId")] = true
			servicesWithInputs[pstr(service, "serviceId")] = len(aggregateFieldArray(service["requestFields"])) != 0
		}
	}
	if len(valid) < 2 {
		return "در دامنهٔ این تحلیل دست‌کم دو سرویس مستقل وجود ندارد."
	}
	selected := map[string]bool{}
	for _, ref := range stringSlice(candidate["serviceRefs"]) {
		if !valid[ref] {
			return "یکی از سرویس‌های مبنای پیشنهاد در این تحلیل وجود ندارد."
		}
		selected[ref] = true
	}
	if len(selected) < 2 {
		return "حداقل دو سرویس مبنای متفاوت انتخاب کنید."
	}
	var gaps []string
	if unresolved := stringSlice(candidate["unresolvedContractRefs"]); len(unresolved) > 0 {
		gaps = append(gaps, "ارجاع بدون تطبیق قطعی: "+strings.Join(unresolved, "، "))
	}
	if len(aggregateFieldArray(candidate["request"])) == 0 && pstr(candidate, "noInputReason") == "" {
		for ref := range selected {
			if servicesWithInputs[ref] {
				gaps = append(gaps, "ورودی فراخواننده یا دلیل مستند بی‌نیازی از ورودی را ثبت کنید")
				break
			}
		}
	}
	if len(aggregateFieldArray(candidate["response"])) == 0 {
		gaps = append(gaps, "حداقل یک فیلد خروجی مستند برای پیشنهاد ثبت کنید")
	}
	if len(gaps) > 0 {
		return strings.Join(gaps, " / ") + "."
	}
	return ""
}

func applyAggregateApproval(a map[string]any, index int, replacement map[string]any) error {
	aggs := asSlice(a["aggregateCandidates"])
	if index < 0 || index >= len(aggs) {
		return fmt.Errorf("پیشنهاد تجمیع پیدا نشد")
	}
	m := map[string]any{}
	for k, v := range anyMap(aggs[index]) {
		m[k] = v
	}
	if replacement != nil {
		for _, key := range []string{"name", "serviceRefs", "request", "response", "constraints", "reason", "noInputReason"} {
			if v, ok := replacement[key]; ok {
				m[key] = v
			}
		}
	}
	if replacement != nil {
		for _, key := range []string{"request", "response"} {
			if _, edited := replacement[key]; edited {
				delete(m, key+"ResolvedFromRefs")
				delete(m, key+"FieldRefs")
			}
		}
	}
	enrichAggregateCandidate(a, m)

	if issue := aggregateCandidateIssue(a, m); issue != "" {
		return errors.New(issue)
	}
	m["status"] = "APPROVED"
	delete(m, "contractIssue")
	if err := ensureAggregateService(a, m); err != nil {
		return err
	}
	aggs[index] = m
	a["aggregateCandidates"] = aggs
	return nil
}

func (a *App) handleAggregateApprove(w http.ResponseWriter, r *http.Request, u *User) {
	a.presentationMu.Lock()
	defer a.presentationMu.Unlock()
	runID, _ := strconv.Atoi(r.PathValue("id"))
	idx, _ := strconv.Atoi(r.PathValue("idx"))
	a.store.mu.Lock()
	run := a.store.runByIDLocked(runID)
	if run == nil || !a.store.hasTeamAccessLocked(u.ID, u.Role, run.TeamID) {
		a.store.mu.Unlock()
		jsonError(w, 404, "تحلیل پیدا نشد")
		return
	}
	if run.Analysis == nil {
		a.store.mu.Unlock()
		jsonError(w, 409, "خروجی تحلیل آماده نیست")
		return
	}
	if singleAnalysisService(run.SelectedServiceKey) {
		a.store.mu.Unlock()
		jsonError(w, 409, "پیشنهاد تجمیع برای تحلیل تک‌سرویس قابل تأیید نیست.")
		return
	}
	if err := applyAggregateApproval(run.Analysis, idx, nil); err != nil {
		a.store.mu.Unlock()
		jsonError(w, 409, err.Error())
		return
	}
	recordAnalysisRevision(run, "تأیید پیشنهاد تجمیع سرویس‌ها")
	for i := range a.store.state.Reviews {
		d := &a.store.state.Reviews[i]
		if d.RunID == runID && d.Category == "ARCHITECTURE" && asInt(d.Context["aggregateIndex"]) == idx {
			d.Status = "RESOLVED"
			d.SelectedOption = "APPROVE"
			d.ResolvedBy = u.ID
			d.ResolvedAt = nowISO()
		}
	}
	analysis := assistantClone(run.Analysis)
	snapshot := *run
	snapshot.Analysis = analysis
	open := a.sddOpenReviewsLocked(runID)
	dir := run.DocumentationDir
	_ = a.store.saveLocked()
	a.store.mu.Unlock()
	if dir != "" {
		if err := refreshOutputDocs(analysis, dir, runID); err != nil {
			jsonError(w, 500, "تصمیم ذخیره شد؛ بازسازی خروجی ناموفق بود")
			return
		}
		files, _, err := sddScopedFiles(snapshot, open)
		if err == nil {
			err = sddWriteAnalysis(dir, files)
		}
		if err != nil {
			jsonError(w, 500, "تصمیم ذخیره شد؛ بازسازی SDD ناموفق بود")
			return
		}
	}
	jsonWrite(w, 200, map[string]any{"ok": true})
}
func refreshOutputDocs(a map[string]any, dir string, runID int) error {
	canonicalizeServiceModel(a, registryFromModel(a))
	applyAnalysisPagination(a)
	mergeSwaggerDocumentEnums(a)
	// Render source HTML/Word before invalidating cached PDF/ZIP exports.
	// A render failure must never delete the last valid documents.
	if e := renderDocumentation(a, dir); e != nil {
		return e
	}
	for _, p := range []string{filepath.Join(dir, documentationBaseName(runID)+".pdf"), filepath.Join(dir, "all-documents.zip")} {
		_ = os.Remove(p)
	}
	list, _ := filepath.Glob(filepath.Join(dir, "*-service.pdf"))
	for _, p := range list {
		_ = os.Remove(p)
	}
	if err := renderAllExports(a, dir, runID); err != nil {
		return err
	}
	// Old numbered pages are now invalid after deduplication; avoid ghost cards.
	for _, ext := range []string{"html", "pdf", "docx", "md"} {
		files, _ := filepath.Glob(filepath.Join(dir, "*-service."+ext))
		for _, file := range files {
			stem := strings.TrimSuffix(filepath.Base(file), "-service."+ext)
			n, e := strconv.Atoi(stem)
			if e == nil && n > len(asSlice(a["services"])) {
				_ = os.Remove(file)
			}
		}
	}
	return nil
}

func (a *App) handleDocumentExport(w http.ResponseWriter, r *http.Request) {
	u, ok := a.store.authenticateToken(r.URL.Query().Get("token"))
	if !ok {
		jsonError(w, 401, "نشست نامعتبر")
		return
	}
	id, _ := strconv.Atoi(r.PathValue("id"))
	a.ensureRunPresentation(id, u)
	a.ensureV160Documentation(id, u)
	seq, _ := strconv.Atoi(r.PathValue("seq"))
	format := strings.ToLower(r.PathValue("format"))
	if format != "html" && format != "docx" && format != "pdf" && format != "md" {
		jsonError(w, 400, "فرمت خروجی پشتیبانی نمی‌شود")
		return
	}
	if r.URL.Query().Has("exportStyle") {
		if seq < 1 {
			jsonError(w, 404, "مستند سرویس پیدا نشد")
			return
		}
		a.serveStyledAnalysis(w, r, u, id, seq, format)
		return
	}
	a.store.mu.RLock()
	rr := a.store.runByIDLocked(id)
	if rr == nil || !a.store.hasTeamAccessLocked(u.ID, u.Role, rr.TeamID) {
		a.store.mu.RUnlock()
		jsonError(w, 404, "مستند موجود نیست")
		return
	}
	dir := rr.DocumentationDir
	analysis := rr.Analysis
	a.store.mu.RUnlock()
	if dir == "" || analysis == nil {
		jsonError(w, 409, "خروجی مستندات آماده نیست")
		return
	}
	services := asSlice(analysis["services"])
	if seq < 1 || seq > len(services) {
		jsonError(w, 404, "مستند سرویس موجود نیست")
		return
	}
	stem := fmt.Sprintf("%02d-service", seq)
	path := filepath.Join(dir, stem+"."+format)
	if format == "md" {
		if err := writeDeveloperMarkdown(analysis, dir, id); err != nil {
			jsonError(w, 500, err.Error())
			return
		}
	}
	if format == "docx" {
		if err := writeDOCXService(path, analysis, anyMap(services[seq-1]), dir); err != nil {
			jsonError(w, 500, err.Error())
			return
		}
	}
	if format == "pdf" {
		if st, e := os.Stat(path); e != nil || st.Size() < 1000 {
			if err := renderPDFWithBrowser(filepath.Join(dir, stem+".html"), path); err != nil {
				jsonError(w, 500, "تولید PDF نیازمند نصب مرورگر Chromium یا Edge است: "+err.Error())
				return
			}
		}
	}
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": analysisServiceFilename(services, seq) + "." + format}))
	http.ServeFile(w, r, path)
}
func (a *App) handleAllDocuments(w http.ResponseWriter, r *http.Request) {
	u, ok := a.store.authenticateToken(r.URL.Query().Get("token"))
	if !ok {
		jsonError(w, 401, "نشست نامعتبر")
		return
	}
	id, _ := strconv.Atoi(r.PathValue("id"))
	a.ensureRunPresentation(id, u)
	a.ensureV160Documentation(id, u)
	a.serveStyledAnalysis(w, r, u, id, 0, "zip")
}

func legacyBuildServiceDOCXBody(a map[string]any, s map[string]any) string {
	var b strings.Builder
	c := anyMap(s["effectiveContract"])
	// Distinct cover page mirrors the user-supplied Business Analysis template.
	for i := 0; i < 5; i++ {
		b.WriteString(docxP(" ", "", true, false))
	}
	b.WriteString(docxP("مستند تحلیل بیزنسی سرویس", "", true, true))
	b.WriteString(docxTitle(pstr(s, "businessName", "technicalName")))
	b.WriteString(docxP("دستیار تحلیل محصول — خروجی مبتنی بر شواهد", "", true, false))
	b.WriteString(docxTable([]string{"مشخصات سند", "مقدار"}, [][]string{{"شناسه سرویس", pstr(s, "serviceId")}, {"روش اجرا", pstr(c, "method")}, {"منبع سوئگر فنی", "Swagger"}, {"منبع شواهد بیزنسی", "API Doc"}}))
	b.WriteString(docxP("وضعیت: قابل بازبینی توسط تحلیلگر؛ نمونه‌های JSON صرفاً آزمایشی‌اند.", "", true, false))
	b.WriteString(`<w:p><w:r><w:br w:type="page"/></w:r></w:p>`)
	b.WriteString(docxP("مرجع سوئگر: Swagger | شواهد بیزنسی: API Doc", "", true, false))
	b.WriteString(docxP("مشخصات سرویس", "Heading1", false, false))
	b.WriteString(docxTable([]string{"عنوان", "مقدار"}, [][]string{{"عنوان فارسی", pstr(s, "businessName")}, {"شناسه سرویس", pstr(s, "serviceId")}, {"متد", pstr(c, "method")}, {"Endpoint", pstr(c, "endpoint")}, {"OperationId", pstr(c, "operationId")}}))
	for _, section := range []struct{ title, key string }{{"پارامترهای ورودی و شروط", "requestFields"}, {"پارامترهای خروجی و شروط", "responseFields"}} {
		b.WriteString(docxP(section.title, "Heading1", false, false))
		b.WriteString(docxEnhancedFieldTable(asSlice(s[section.key]), a))
	}
	b.WriteString(docxP("سناریوها و اعتبارسنجی", "Heading1", false, false))
	ref := pstr(s, "serviceId")
	for _, v := range asSlice(a["scenarios"]) {
		m := anyMap(v)
		if containsRef(m["serviceRefs"], ref) {
			b.WriteString(docxP(pstr(m, "name")+" ـ "+pstr(m, "description"), "", false, false))
		}
	}
	b.WriteString(docxP("Enum های مرتبط", "Heading1", false, false))
	if rows := docEnumRows(a, s); len(rows) > 0 {
		b.WriteString(enumReportDOCX(rows))
	} else {
		b.WriteString(docxP("مقدار Enum قابل تأیید در شواهد یافت نشد.", "", false, false))
	}
	b.WriteString(docxP("Config های مستندشده در بیزنس (نیازمند تطبیق با سرویس)", "Heading1", false, false))
	configRows := [][]string{}
	for _, v := range asSlice(a["configs"]) {
		m := anyMap(v)
		configRows = append(configRows, []string{pstr(m, "name"), pstr(m, "description"), pstr(m, "condition")})
	}
	b.WriteString(docxTable([]string{"نام Config", "توضیح", "منطق پیاده‌سازی"}, configRows))
	b.WriteString(docxP("قوانین کسب‌وکار و کنترل‌های UI", "Heading1", false, false))
	for _, v := range asSlice(a["businessRules"]) {
		m := anyMap(v)
		if containsRef(m["serviceRefs"], ref) {
			b.WriteString(docxP(pstr(m, "ruleType")+" | "+pstr(m, "statement"), "", false, false))
		}
	}
	for _, v := range asSlice(a["uiFields"]) {
		m := anyMap(v)
		if pstr(m, "serviceRef") == ref {
			b.WriteString(docxP("فیلد "+pstr(m, "technicalName")+"، کنترل "+pstr(m, "controlType"), "", false, false))
		}
	}
	b.WriteString(docxP("وابستگی و نگاشت فیلدها", "Heading1", false, false))
	relationRows := [][]string{}
	for _, v := range asSlice(a["fieldMappings"]) {
		m := anyMap(v)
		from := anyMap(m["source"])
		to := anyMap(m["target"])
		if pstr(from, "serviceRef") == ref || pstr(to, "serviceRef") == ref {
			relationRows = append(relationRows, []string{pstr(from, "serviceRef") + "." + pstr(from, "fieldRef"), pstr(to, "serviceRef") + "." + pstr(to, "fieldRef"), pstr(m, "mappingType")})
		}
	}
	for _, v := range asSlice(a["dependencies"]) {
		m := anyMap(v)
		from := anyMap(m["from"])
		to := anyMap(m["to"])
		if pstr(from, "serviceRef") == ref || pstr(to, "serviceRef") == ref {
			relationRows = append(relationRows, []string{pstr(from, "serviceRef"), pstr(to, "serviceRef"), "وابستگی " + pstr(m, "type")})
		}
	}
	if len(relationRows) > 0 {
		b.WriteString(docxTable([]string{"مبدأ", "مقصد", "نوع رابطه"}, relationRows))
	} else {
		b.WriteString(docxP("رابطه مستندشده‌ای شناسایی نشد.", "", false, false))
	}
	b.WriteString(docxP("مغایرت‌ها و وضعیت تصمیم تحلیلگر", "Heading1", false, false))
	conflictItems := []any{}
	for _, v := range visibleAnalysisConflicts(a) {
		m := anyMap(v)
		if strings.HasPrefix(pstr(m, "targetRef"), ref) {
			conflictItems = append(conflictItems, m)
		}
	}
	if len(conflictItems) > 0 {
		b.WriteString(docxTable([]string{"دسته", "مرجع", "API Doc", "Swagger", "سوئگر", "حل", "توضیح", "تصمیم تحلیلگر"}, conflictRows(conflictItems)))
	} else {
		b.WriteString(docxP("مغایرت مستندشده‌ای برای این سرویس ثبت نشده است.", "", false, false))
	}
	if len(stringSlice(s["parentAggregateRefs"])) > 0 {
		b.WriteString(docxP("سرویس Aggregate والد: "+strings.Join(stringSlice(s["parentAggregateRefs"]), "، "), "Heading1", false, false))
	}
	if pstr(s, "usageType") == "AGGREGATE" {
		b.WriteString(docxP("سوئگر تجمیعی پیشنهادی؛ هنوز به‌عنوان Endpoint Backend در Swagger منتشر نشده است.", "", false, false))
	}
	b.WriteString(docxP("تصاویر رابط کاربری", "Heading1", false, false))
	if len(selectedServiceImages(a, s)) == 0 {
		b.WriteString(docxP("تصویر قابل انتساب قطعی به این سرویس در مستند یافت نشد.", "", false, false))
	}
	b.WriteString(docxP("نمونه درخواست آزمایشی (JSON)", "Heading1", false, false))
	b.WriteString(docxJSONBlock(mockJSONString(documentedInputFields(s))))
	b.WriteString(docxP("نمونه پاسخ موفق آزمایشی (JSON)", "Heading1", false, false))
	b.WriteString(docxResponseSample(s, true))
	b.WriteString(docxP("نمونه پاسخ ناموفق آزمایشی (JSON)", "Heading1", false, false))
	b.WriteString(docxResponseSample(s, false))
	b.WriteString(docxP("توجه: نمونه داده‌ها صرفاً ساختار سوئگر را نشان می‌دهند و نتیجه اجرای واقعی سرویس نیستند.", "", false, false))
	return b.String()
}
func docxEnhancedFieldTable(items []any, a map[string]any, outputService ...map[string]any) string {
	rows := [][]string{}
	for _, v := range items {
		m := anyMap(v)
		ec := anyMap(m["effectiveContract"])
		dc := anyMap(m["documentContract"])
		typ := pstr(ec, "dataType")
		if typ == "" {
			typ = pstr(dc, "dataType", "sourceType")
		}
		required := docRequired(m)
		rows = append(rows, []string{reportFieldName(m), pstr(m, "businessLabel"), typ, required, fieldEnumName(a, m), reportFieldExplanation(a, m, outputService...)})
	}
	if len(outputService) > 0 && asBool(outputService[0]["documentedSearch"]) {
		rows = append(rows, []string{"", "عملیات", "", "", "", gridActionDescription(outputService[0])})
	}
	return docxTable([]string{"فیلد", "عنوان فارسی", "نوع", "الزامی", "مقادیر (Enum)", "توضیحات، اعتبارسنجی و شروط"}, rows)
}
func mockValue(f map[string]any) any {
	typ := strings.ToLower(pstr(anyMap(f["effectiveContract"]), "dataType"))
	if typ == "" {
		typ = strings.ToLower(pstr(anyMap(f["documentContract"]), "dataType"))
	}
	switch {
	case strings.Contains(typ, "bool"):
		return false
	case strings.Contains(typ, "int"), strings.Contains(typ, "number"), strings.Contains(typ, "double"), strings.Contains(typ, "long"):
		return 1
	case strings.Contains(typ, "array"), strings.Contains(typ, "[]"):
		return []any{}
	case strings.Contains(typ, "object"):
		return map[string]any{}
	default:
		name := strings.ToLower(pstr(f, "technicalName"))
		switch {
		case strings.Contains(name, "cardpan") || strings.HasSuffix(name, "pan"):
			return "4111111111111111" // Test-only number, not a customer's card.
		case strings.Contains(name, "customernumber"), strings.Contains(name, "customerno"):
			return "12345678"
		case strings.Contains(name, "mobile"):
			return "09120000000"
		case strings.Contains(name, "email"):
			return "demo@example.invalid"
		case strings.Contains(name, "expiredate"):
			return "1406/12"
		case strings.Contains(name, "date"):
			return "1405/07/18"
		case strings.Contains(name, "description"), strings.Contains(name, "desc"):
			return "شرح آزمایشی"
		default:
			return "نمونه-آزمایشی"
		}
	}
}

// A flattened DTO field (e.g. "applicant.address.city" or "items[].code")
// must appear as a nested JSON value; dotted keys are not valid JSON schema paths.
func setMockPath(obj map[string]any, name string, value any) {
	parts := strings.Split(strings.Trim(name, "."), ".")
	if len(parts) == 0 || len(parts[0]) == 0 {
		return
	}
	first := parts[0]
	array := strings.HasSuffix(first, "[]")
	key := strings.TrimSuffix(first, "[]")
	if len(parts) == 1 {
		if array {
			if value == nil {
				obj[key] = []any{}
			} else {
				obj[key] = []any{value}
			}
		} else {
			obj[key] = value
		}
		return
	}
	if array {
		sample := map[string]any{}
		if arr, ok := obj[key].([]any); ok && len(arr) > 0 {
			sample = anyMap(arr[0])
		}
		setMockPath(sample, strings.Join(parts[1:], "."), value)
		obj[key] = []any{sample}
		return
	}
	next := anyMap(obj[key])
	if next == nil {
		next = map[string]any{}
	}
	setMockPath(next, strings.Join(parts[1:], "."), value)
	obj[key] = next
}
func mockJSONString(fields []any) string {
	v := map[string]any{}
	for _, x := range fields {
		f := anyMap(x)
		if n := reportFieldName(f); n != "" {
			setMockPath(v, n, mockValue(f))
		}
	}
	b, _ := json.MarshalIndent(v, "", "  ")
	return string(b)
}

const responseSampleUnavailable = "ساختار قابل استناد برای تولید این نمونه در منبع تحلیل ثبت نشده است."

func displayResponseSample(s map[string]any, success bool) string {
	if sample := mockResponseJSON(s, success); sample != "" {
		return sample
	}
	return responseSampleUnavailable
}

func docxResponseSample(s map[string]any, success bool) string {
	if sample := mockResponseJSON(s, success); sample != "" {
		return docxJSONBlock(sample)
	}
	return docxP(responseSampleUnavailable, "", false, false)
}

func mockResponseJSON(s map[string]any, success bool) string {
	if asBool(s["swaggerOnlyResponse"]) {
		var confirmed []any
		if success {
			for _, raw := range asSlice(s["responseFields"]) {
				if pstr(anyMap(anyMap(raw)["effectiveContract"]), "dataType") != "" {
					confirmed = append(confirmed, raw)
				}
			}
		}
		if len(confirmed) == 0 {
			return ""
		}
		return mockJSONString(confirmed)
	}
	v := map[string]any{"isSuccess": success, "rsCode": "CMS_200", "message": "نمونه پاسخ آزمایشی", "errorList": []any{}, "resultData": map[string]any{}}
	if success {
		data := map[string]any{}
		for _, x := range asSlice(s["responseFields"]) {
			f := anyMap(x)
			n := pstr(f, "technicalName")
			if n != "" && n != "resultData" && n != "isSuccess" && n != "rsCode" && n != "message" && n != "errorList" {
				n = strings.TrimPrefix(n, "resultData.")
				setMockPath(data, n, mockValue(f))
			}
		}
		v["resultData"] = data
	} else {
		v["rsCode"] = "CMS_400"
		v["message"] = "خطای اعتبارسنجی آزمایشی"
		v["resultData"] = nil
	}
	b, _ := json.MarshalIndent(v, "", "  ")
	return string(b)
}
func fieldLogicSummary(a, f map[string]any, service ...map[string]any) string {
	name := strings.TrimSpace(pstr(f, "technicalName"))
	if name == "" {
		return ""
	}
	items := []string{}
	seen := map[string]bool{}
	add := func(label, value string) {
		value = strings.TrimSpace(strings.ReplaceAll(value, "\n", " "))
		if value == "" || strings.EqualFold(value, "unknown") || strings.EqualFold(value, "null") || strings.EqualFold(value, "unspecified") || strings.EqualFold(value, "not_specified") {
			return
		}
		if len([]rune(value)) > 260 {
			return
		} // General service narratives do not belong in a field cell.
		item := label + value
		if !seen[item] {
			items = append(items, item)
			seen[item] = true
		}
	}
	dc := anyMap(f["documentContract"])
	if v := pstr(dc, "validation"); v != "" {
		add("اعتبارسنجی: ", v)
	}
	if v := pstr(dc, "defaultValue"); v != "" {
		add("مقدار پیش‌فرض: ", v)
	}
	if v := pstr(dc, "enum", "enumName"); v != "" {
		add("Enum: ", v)
	}
	if v := pstr(dc, "config"); v != "" {
		add("Config: ", v)
	}
	src := anyMap(f["sourceTableEvidence"])
	if v := pstr(src, "validation"); v != "" {
		add("اعتبارسنجی: ", v)
	}
	if v := pstr(src, "description"); v != "" {
		add("توضیح فیلد: ", v)
	}
	for _, v := range asSlice(a["enums"]) {
		e := anyMap(v)
		for _, ref := range stringSlice(e["fieldRefs"]) {
			if ref == name || strings.HasSuffix(ref, "."+name) {
				add("Enum: ", pstr(e, "name"))
				break
			}
		}
	}
	for _, v := range asSlice(a["uiFields"]) {
		ui := anyMap(v)
		if pstr(ui, "technicalName") != name {
			continue
		}
		ctrl := strings.ToUpper(pstr(ui, "controlType"))
		if ctrl != "" && ctrl != "UNKNOWN" && ctrl != "UNSPECIFIED" && ctrl != "N/A" {
			add("کنترل رابط کاربری: ", pstr(ui, "controlType"))
		}
	}
	// Business rules must explicitly name this exact technical field; shared long
	// narratives are excluded, preventing the same paragraph on every table row.
	boundary := regexp.MustCompile(`(?i)(^|[^a-z0-9_])` + regexp.QuoteMeta(name) + `([^a-z0-9_]|$)`)
	var serviceID string
	if len(service) > 0 {
		serviceID = pstr(service[0], "serviceId")
	}
	for _, raw := range asSlice(a["businessRules"]) {
		rule := anyMap(raw)
		statement := pstr(rule, "statement")
		if !boundary.MatchString(statement) {
			continue
		}
		if serviceID != "" {
			refs := stringSlice(rule["serviceRefs"])
			if (len(refs) > 0 && !containsRef(refs, serviceID)) ||
				(len(refs) == 0 && fieldNoteSharedName(a, serviceID, name)) {
				continue
			}
		}
		add("شرط: ", statement)
	}
	return strings.Join(items, "؛ ") // Empty means there is no documented control.
}
func docxTitle(v string) string {
	return `<w:p><w:pPr><w:bidi/><w:jc w:val="center"/><w:spacing w:before="550" w:after="550"/></w:pPr><w:r><w:rPr><w:b/><w:rtl/><w:color w:val="067252"/><w:sz w:val="36"/><w:szCs w:val="36"/><w:rFonts w:ascii="Vazirmatn" w:hAnsi="Vazirmatn" w:cs="Vazirmatn"/></w:rPr><w:t>` + xmlEsc(v) + `</w:t></w:r></w:p>`
}
func docxJSONBlock(v string) string {
	var b strings.Builder
	for _, line := range strings.Split(v, "\n") {
		b.WriteString(`<w:p><w:pPr><w:bidi w:val="0"/><w:jc w:val="left"/><w:spacing w:after="0"/></w:pPr><w:r><w:rPr><w:rtl w:val="0"/><w:rFonts w:ascii="Consolas" w:hAnsi="Consolas"/><w:sz w:val="18"/></w:rPr><w:t xml:space="preserve">` + xmlEsc(line) + `</w:t></w:r></w:p>`)
	}
	return b.String()
}

// Only images explicitly associated with this service may be embedded.
// Unassigned images remain on disk as source evidence, never copied to an
// unrelated service's report.
func selectedServiceImages(a map[string]any, svc map[string]any) []any {
	ref := pstr(svc, "serviceId")
	out := []any{}
	for _, v := range asSlice(a["uiEvidenceImages"]) {
		m := anyMap(v)
		if containsRef(m["serviceRefs"], ref) {
			out = append(out, m)
		}
	}
	return out
}

type reportMedia struct {
	data []byte
	name string
	w, h int
}

func collectReportMedia(a map[string]any, dir string) []reportMedia {
	var media []reportMedia
	for _, v := range asSlice(a["uiEvidenceImages"]) {
		if len(media) >= 8 {
			break
		}
		m := anyMap(v)
		p := pstr(m, "path")
		if !strings.HasPrefix(p, "media/") {
			continue
		}
		ext := strings.ToLower(filepath.Ext(p))
		if ext != ".jpg" && ext != ".jpeg" && ext != ".png" {
			continue
		}
		raw, e := os.ReadFile(filepath.Join(dir, filepath.FromSlash(p)))
		if e != nil {
			continue
		}
		dim, _, e := image.DecodeConfig(bytes.NewReader(raw))
		if e != nil || dim.Width <= 0 || dim.Height <= 0 {
			continue
		}
		w := float64(4950000)
		h := w * float64(dim.Height) / float64(dim.Width)
		if h > 6000000 {
			h = 6000000
			w = h * float64(dim.Width) / float64(dim.Height)
		}
		media = append(media, reportMedia{raw, fmt.Sprintf("report-image%d%s", len(media)+1, ext), int(w), int(h)})
	}
	return media
}
func docxInlineImage(relID string, width, height int, num int) string {
	return fmt.Sprintf(`<w:p><w:pPr><w:jc w:val="center"/><w:bidi/></w:pPr><w:r><w:drawing><wp:inline xmlns:wp="http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing"><wp:extent cx="%d" cy="%d"/><wp:docPr id="%d" name="شاهد رابط کاربری"/><a:graphic xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/picture"><pic:pic xmlns:pic="http://schemas.openxmlformats.org/drawingml/2006/picture"><pic:nvPicPr><pic:cNvPr id="%d" name="شاهد رابط کاربری"/><pic:cNvPicPr/></pic:nvPicPr><pic:blipFill><a:blip xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" r:embed="%s"/><a:stretch><a:fillRect/></a:stretch></pic:blipFill><pic:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="%d" cy="%d"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom></pic:spPr></pic:pic></a:graphicData></a:graphic></wp:inline></w:drawing></w:r></w:p>`, width, height, num, num, relID, width, height)
}
func writeDOCXService(path string, a, svc map[string]any, dir string) error {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	write := func(name string, data []byte) error {
		w, e := zw.Create(name)
		if e != nil {
			return e
		}
		_, e = w.Write(data)
		return e
	}
	images := []struct {
		data      []byte
		name, typ string
		w, h      int
		uploaded  bool
	}{}
	for _, v := range selectedServiceImages(a, svc) {
		if len(images) >= 8 {
			break
		}
		m := anyMap(v)
		p := pstr(m, "path")
		if !strings.HasPrefix(p, "media/") {
			continue
		}
		ext := strings.ToLower(filepath.Ext(p))
		if ext != ".jpg" && ext != ".jpeg" && ext != ".png" {
			continue
		}
		raw, e := os.ReadFile(filepath.Join(dir, filepath.FromSlash(p)))
		if e != nil {
			continue
		}
		dim, _, e := image.DecodeConfig(bytes.NewReader(raw))
		if e != nil || dim.Width <= 0 || dim.Height <= 0 {
			continue
		}
		w := float64(4950000)
		h := w * float64(dim.Height) / float64(dim.Width)
		if h > 6000000 {
			h = 6000000
			w = h * float64(dim.Width) / float64(dim.Height)
		}
		name := fmt.Sprintf("image%d%s", len(images)+1, ext)
		typ := "image/jpeg"
		if ext == ".png" {
			typ = "image/png"
		}
		images = append(images, struct {
			data      []byte
			name, typ string
			w, h      int
			uploaded  bool
		}{raw, name, typ, int(w), int(h), strings.Contains(pstr(m, "source"), "بارگذاری‌شده") && !asBool(m["currentUI"])})
	}
	content := `<?xml version="1.0" encoding="UTF-8"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Default Extension="jpeg" ContentType="image/jpeg"/><Default Extension="jpg" ContentType="image/jpeg"/><Default Extension="png" ContentType="image/png"/><Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/><Override PartName="/word/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.styles+xml"/></Types>`
	write("[Content_Types].xml", []byte(content))
	write("_rels/.rels", []byte(`<?xml version="1.0"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/></Relationships>`))
	rels := `<?xml version="1.0"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`
	body := buildServiceDOCXBody(a, svc)
	var sourceImages, uiImages strings.Builder
	for i, im := range images {
		id := fmt.Sprintf("rId%d", i+10)
		rels += fmt.Sprintf(`<Relationship Id="%s" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="media/%s"/>`, id, im.name)
		piece := docxInlineImage(id, im.w, im.h, i+1)
		if im.uploaded {
			uiImages.WriteString(piece)
		} else {
			sourceImages.WriteString(piece)
		}
		write("word/media/"+im.name, im.data)
	}
	if strings.Contains(body, "<!--PAA_SOURCE_IMAGES-->") || strings.Contains(body, "<!--PAA_UI_IMAGES-->") {
		body = strings.Replace(body, "<!--PAA_SOURCE_IMAGES-->", sourceImages.String(), 1)
		body = strings.Replace(body, "<!--PAA_UI_IMAGES-->", uiImages.String(), 1)
	} else {
		body += sourceImages.String() + uiImages.String()
	}
	rels += `</Relationships>`
	write("word/_rels/document.xml.rels", []byte(rels))
	write("word/styles.xml", []byte(docxStyles()))
	xmlDoc := `<?xml version="1.0" encoding="UTF-8"?><w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>` + body + `<w:sectPr><w:pgSz w:w="11906" w:h="16838"/><w:pgMar w:top="850" w:right="850" w:bottom="850" w:left="850"/><w:bidi/></w:sectPr></w:body></w:document>`
	write("word/document.xml", []byte(xmlDoc))
	if e := zw.Close(); e != nil {
		return e
	}
	return os.WriteFile(path, buf.Bytes(), 0644)
}
func orderedKeys(x map[string]any) []string {
	o := []string{}
	for k := range x {
		o = append(o, k)
	}
	sort.Strings(o)
	return o
}

// Embedded screenshots keep each HTML report complete even when saved alone,
// without relying on protected media URLs or network sessions.
func evidenceImageSrc(rel, baseDir string) string {
	if baseDir == "" || !strings.HasPrefix(rel, "media/") {
		return rel
	}
	b, err := os.ReadFile(filepath.Join(baseDir, filepath.FromSlash(rel)))
	if err != nil || len(b) > 4<<20 {
		return rel
	}
	mime := "image/png"
	switch strings.ToLower(filepath.Ext(rel)) {
	case ".jpg", ".jpeg":
		mime = "image/jpeg"
	case ".webp":
		mime = "image/webp"
	}
	return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(b)
}
func legacyServicePageHTMLQuality(a map[string]any, s map[string]any, baseDirs ...string) string {
	baseDir := ""
	if len(baseDirs) > 0 {
		baseDir = baseDirs[0]
	}

	var b strings.Builder
	c := anyMap(s["effectiveContract"])
	ref := pstr(s, "serviceId")
	b.WriteString(`<!doctype html><html lang="fa" dir="rtl"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>` + htmlEscape(pstr(s, "businessName", "technicalName")) + `</title><style>
 @page{size:A4;margin:15mm 14mm}*{box-sizing:border-box}body{direction:rtl;text-align:right;margin:0;background:#f7f8f4;color:#263b37;font:16px/2 "B Nazanin","B_Nazanin","Nazanin","Noto Naskh Arabic",Tahoma,sans-serif}main{max-width:1100px;padding:34px 42px;margin:auto;background:white}section{margin:28px 0;break-inside:auto}h1{font-size:26px;color:#006e50}h2{font-size:18px;color:#007252;border-bottom:2px solid #6bd4b2;padding-bottom:7px}h3{font-size:14px;color:#176853}.cover{min-height:500px;padding:95px 25px 40px;text-align:center;page-break-after:always;border-right:10px solid #159c72;background:linear-gradient(135deg,#f0fff7,#fcfbf2)}.cover h1{text-align:center}.cover p{font-size:15px;color:#57766d}table{border-collapse:collapse;width:100%;margin:13px 0 23px;table-layout:fixed}td,th{text-align:center;vertical-align:middle;border:1px solid #bed5cb;padding:8px 6px;overflow-wrap:anywhere;font-size:11px}th{background:#007452;color:white;font-weight:700}tbody tr:nth-child(even){background:#e9f7f0}bdi,code,pre{direction:ltr;unicode-bidi:isolate}code{font-family:Consolas,monospace;font-size:11px;overflow-wrap:anywhere}pre{direction:ltr;text-align:left;unicode-bidi:isolate;background:#142c36;color:#dcf5e7;border-radius:10px;padding:17px;white-space:pre-wrap;overflow-wrap:anywhere;font:12px/1.6 Consolas,monospace}.tag{background:#e6faf1;border:1px solid #95cbb7;border-radius:20px;padding:2px 9px;font-size:11px;color:#176a50;display:inline-block;margin:3px}.warning{padding:12px;background:#fff8e7;border-right:4px solid #dea12e;border-radius:8px}.item{padding:10px 15px;border:1px solid #d9e7e0;border-radius:10px;margin:10px 0;background:#fbfdfa}.muted{color:#61746d}.figures{display:grid;grid-template-columns:repeat(auto-fit,minmax(260px,1fr));gap:14px}.figures figure{margin:0;border:1px solid #cce0d5;padding:10px;border-radius:8px;break-inside:avoid}.figures img{display:block;width:100%;height:auto;object-fit:contain;max-height:460px}.figures figcaption{font-size:11px;text-align:center}.break{page-break-before:always}.sample-note{color:#a56412;font-weight:700}footer{margin-top:45px;border-top:1px solid #ccdcd2;padding-top:15px;color:#66776c;font-size:10px}@media print{body{background:white}main{max-width:none;margin:0;padding:0}.cover{min-height:85vh}table tr,figure,.item{break-inside:avoid}}
 </style></head><body><main><header class="cover"><div class="muted">دستیار تحلیل محصول | استاندارد مستندات تحلیل سرویس</div><h1>` + htmlEscape(pstr(s, "businessName", "technicalName")) + `</h1><p>مستند مستقل سرویس · نسخه مبتنی بر تحلیل شواهد</p><p><bdi>` + htmlEscape(pstr(c, "method")) + `</bdi> &nbsp; <bdi>` + htmlEscape(pstr(c, "endpoint")) + `</bdi></p><p>شناسه سرویس: <bdi>` + htmlEscape(ref) + `</bdi></p></header>`)
	b.WriteString(`<section><h2>۱. شرح و مشخصات کلی سرویس</h2><p>این صفحه شامل سوئگر ورودی و خروجی، رفتار UI، کنترل‌های وابسته، قواعد، سناریوها، Enum، Config، تصاویر شواهد و نمونه‌های ساختگی است. ملاک سوئگر فنی Swagger و سایر بخش‌ها مبتنی بر مستند مبدأ هستند.</p><table><tr><th>عنوان فارسی</th><th>شناسه سرویس</th><th>متد</th><th>آدرس سرویس</th><th>OperationId</th></tr><tr><td>` + htmlEscape(pstr(s, "businessName")) + `</td><td><bdi>` + htmlEscape(ref) + `</bdi></td><td><bdi>` + htmlEscape(pstr(c, "method")) + `</bdi></td><td><bdi>` + htmlEscape(pstr(c, "endpoint")) + `</bdi></td><td><bdi>` + htmlEscape(pstr(c, "operationId")) + `</bdi></td></tr></table>`)
	if pstr(s, "usageType") == "AGGREGATE" {
		b.WriteString(`<div class="warning">این سوئگر یک پیشنهاد طراحی تجمیعی است و تا پیاده‌سازی و انتشار رسمی در Swagger، سوئگر Backend تأییدشده محسوب نمی‌شود.</div>`)
	}
	if len(stringSlice(s["parentAggregateRefs"])) > 0 {
		b.WriteString(`<p><strong>سرویس والد تجمیعی (Parent Aggregate):</strong> `)
		for _, id := range stringSlice(s["parentAggregateRefs"]) {
			b.WriteString(`<span class="tag"><bdi>` + htmlEscape(id) + `</bdi></span>`)
		}
		b.WriteString(`</p>`)
	}
	if len(stringSlice(s["parentOf"])) > 0 {
		b.WriteString(`<p>سرویس‌های زیرمجموعه: <bdi>` + htmlEscape(strings.Join(stringSlice(s["parentOf"]), "، ")) + `</bdi></p>`)
	}
	b.WriteString(`</section><section><h2>۲. پارامترهای ورودی و کنترل‌ها</h2>` + confInputTableHTML(a, s) + `</section>`)
	b.WriteString(`<section><h2>۳. پارامترهای خروجی و سوئگر خروجی</h2>` + serviceEvidenceFields(a, asSlice(s["responseFields"]), s) + `</section>`)
	b.WriteString(`<section><h2>۴. سناریوها و شروط اعتبارسنجی</h2>`)
	count := 0
	for _, v := range asSlice(a["scenarios"]) {
		m := anyMap(v)
		if !containsRef(m["serviceRefs"], ref) {
			continue
		}
		count++
		b.WriteString(`<div class="item"><b>` + htmlEscape(pstr(m, "name")) + `</b><p>` + htmlEscape(pstr(m, "description")) + `</p>`)
		for _, cv := range asSlice(m["constraints"]) {
			cm := anyMap(cv)
			b.WriteString(`<p>شرط: ` + htmlEscape(pstr(cm, "type")) + ` | فیلدها: <bdi>` + htmlEscape(strings.Join(stringSlice(cm["fieldRefs"]), ", ")) + `</bdi> | ` + htmlEscape(pstr(cm, "message")) + `</p>`)
		}
		b.WriteString(`</div>`)
	}
	if count == 0 {
		b.WriteString(`<div class="warning">سناریوی قابل انتساب به این سرویس از شواهد ثبت نشده است؛ مورد نیازمند بازبینی است.</div>`)
	}
	for _, v := range asSlice(a["businessRules"]) {
		m := anyMap(v)
		if containsRef(m["serviceRefs"], ref) || strings.Contains(strings.ToLower(pstr(m, "statement")), strings.ToLower(pstr(c, "operationId"))) {
			b.WriteString(`<div class="item"><b>` + htmlEscape(pstr(m, "ruleType")) + `</b> · ` + htmlEscape(pstr(m, "statement")) + `</div>`)
		}
	}
	b.WriteString(`</section><section><h2>۵. Enum های مرتبط</h2>`)
	if rows := docEnumRows(a, s); len(rows) > 0 {
		b.WriteString(enumReportHTML(rows))
	} else {
		b.WriteString(`<p class="muted">مقدار Enum در شواهد مبدأ ثبت نشده است.</p>`)
	}
	b.WriteString(`</section><section><h2>۶. Config های بیزنس و تأثیرات آن‌ها</h2><p class="muted">این فهرست در سطح بیزنس استخراج شده است؛ ارتباط هر Config با سرویس حاضر باید از مستند مبدأ احراز شود.</p>`)
	if len(asSlice(a["configs"])) == 0 {
		b.WriteString(`<p class="muted">کلید Config مستندشده‌ای تشخیص داده نشده است.</p>`)
	} else {
		b.WriteString(`<table><tr><th>نام Config</th><th>شرح</th><th>شرط / اثر اجرایی</th></tr>`)
		for _, v := range asSlice(a["configs"]) {
			m := anyMap(v)
			b.WriteString(`<tr><td><bdi>` + htmlEscape(pstr(m, "name")) + `</bdi></td><td>` + htmlEscape(pstr(m, "description")) + `</td><td>` + htmlEscape(pstr(m, "condition")) + `</td></tr>`)
		}
		b.WriteString(`</table>`)
	}
	b.WriteString(`</section><section><h2>۷. وابستگی‌ها و نگاشت اطلاعات</h2>`)
	match := 0
	for _, v := range asSlice(a["fieldMappings"]) {
		m := anyMap(v)
		src := anyMap(m["source"])
		dst := anyMap(m["target"])
		if pstr(src, "serviceRef") != ref && pstr(dst, "serviceRef") != ref {
			continue
		}
		match++
		b.WriteString(`<div class="item"><bdi>` + htmlEscape(pstr(src, "serviceRef")+"."+pstr(src, "fieldRef")) + `</bdi> ← <bdi>` + htmlEscape(pstr(dst, "serviceRef")+"."+pstr(dst, "fieldRef")) + `</bdi><br>` + htmlEscape(pstr(m, "mappingType")) + `</div>`)
	}
	for _, v := range asSlice(a["dependencies"]) {
		m := anyMap(v)
		from := anyMap(m["from"])
		to := anyMap(m["to"])
		if pstr(from, "serviceRef") != ref && pstr(to, "serviceRef") != ref {
			continue
		}
		match++
		b.WriteString(`<div class="item">وابستگی: <bdi>` + htmlEscape(pstr(from, "serviceRef")) + `</bdi> ← <bdi>` + htmlEscape(pstr(to, "serviceRef")) + `</bdi> · ` + htmlEscape(pstr(m, "type")) + `</div>`)
	}
	if match == 0 {
		b.WriteString(`<p class="muted">وابستگی/نگاشت قابل انتساب ثبت نشده است.</p>`)
	}
	b.WriteString(`</section><section><h2>۸. مغایرت‌های مستند و Swagger</h2>`)
	relevant := []any{}
	for _, v := range visibleAnalysisConflicts(a) {
		m := anyMap(v)
		if strings.HasPrefix(pstr(m, "targetRef"), ref) {
			relevant = append(relevant, m)
		}
	}
	if len(relevant) > 0 {
		b.WriteString(conflictsHTML(relevant))
	} else {
		b.WriteString(`<p>مغایرت ثبت‌شده‌ای برای این سرویس وجود ندارد.</p>`)
	}
	b.WriteString(`</section><section><h2>۹. تصاویر رابط کاربری و مستندات UI/UX</h2>`)
	if len(selectedServiceImages(a, s)) == 0 {
		b.WriteString(`<p class="warning">تصویر دارای انتساب معتبر به این سرویس یافت نشد؛ تصاویر سایر سرویس‌ها عمداً درج نشده‌اند.</p>`)
	} else {
		b.WriteString(`<div class="figures">`)
		for _, v := range selectedServiceImages(a, s) {
			m := anyMap(v)
			p := pstr(m, "path")
			if !strings.HasPrefix(p, "media/") {
				continue
			}
			b.WriteString(`<figure><img src="` + htmlEscape(evidenceImageSrc(p, baseDir)) + `" alt="شاهد رابط کاربری"><figcaption>` + htmlEscape(pstr(m, "source")) + `</figcaption></figure>`)
		}
		b.WriteString(`</div>`)
	}
	b.WriteString(`</section><section><h2>۱۰. نمونه درخواست و پاسخ‌های آزمایشی</h2><p class="sample-note">تمام مقادیر زیر مجازی هستند و نباید به‌عنوان نمونه پاسخ واقعی سیستم معرفی شوند.</p><h3>درخواست</h3><pre>` + htmlEscape(mockJSONString(documentedInputFields(s))) + `</pre><h3>پاسخ موفق (فرض ساختار سوئگری)</h3><pre>` + htmlEscape(displayResponseSample(s, true)) + `</pre><h3>پاسخ ناموفق (فرض ساختار سوئگری)</h3><pre>` + htmlEscape(displayResponseSample(s, false)) + `</pre></section>`)
	b.WriteString(`<footer>مستند تحلیل خودکار بر پایه داده‌های موجود | تطبیق نهایی قواعد و نمونه‌ها پیش از توسعه ضروری است.</footer></main></body></html>`)
	return resolveServiceNamesHTML(a, b.String())
}

// Each independent condition stays in its own RTL row; Latin identifiers are
// rendered as text, never as markup supplied by an external document.
func htmlFieldRules(summary string) string {
	if strings.TrimSpace(summary) == "" {
		return ""
	}
	var b strings.Builder
	for _, piece := range fieldNoteLines(summary) {
		b.WriteString(htmlFieldNote(htmlEscape(piece)))
	}
	return b.String()
}
func serviceEvidenceFields(a map[string]any, fields []any, outputService ...map[string]any) string {
	showActions := len(outputService) > 0 && asBool(outputService[0]["documentedSearch"])
	if len(fields) == 0 && !showActions {
		return ""
	}
	var b strings.Builder
	b.WriteString(`<table><thead><tr><th>ردیف</th><th>عنوان فارسی</th><th>نام فنی در تحلیل</th><th>نوع / مقدار پیش‌فرض</th><th>اجباری</th><th>مقادیر (Enum)</th><th>توضیحات، اعتبارسنجی و شروط</th></tr></thead><tbody>`)
	for i, v := range fields {
		f := anyMap(v)
		ec := anyMap(f["effectiveContract"])
		dc := anyMap(f["documentContract"])
		typ := pstr(ec, "dataType")
		if typ == "" {
			typ = pstr(dc, "dataType", "sourceType")
		}
		required := docRequired(f)
		b.WriteString(fmt.Sprintf(`<tr><td>%d</td><td>%s</td><td><bdi>%s</bdi></td><td><bdi>%s</bdi></td><td>%s</td><td>%s</td><td>%s</td></tr>`, i+1, htmlEscape(pstr(f, "businessLabel")), htmlEscape(reportFieldName(f)), htmlEscape(typ), required, htmlEscape(fieldEnumName(a, f)), htmlFieldRules(reportFieldExplanation(a, f, outputService...))))
	}
	if showActions {
		b.WriteString(`<tr><td></td><td>عملیات</td><td colspan="5" style="white-space:pre-line">` + htmlEscape(gridActionDescription(outputService[0])) + `</td></tr>`)
	}
	b.WriteString(`</tbody></table>`)
	return b.String()
}

// Existing completed v1.5.10 runs gain upgraded documents without re-running
// the model, changing the original deterministic analysis or requiring API use.
func (a *App) ensureRunPresentation(id int, u *User) {
	a.presentationMu.Lock()
	defer a.presentationMu.Unlock()
	a.store.mu.RLock()
	run := a.store.runByIDLocked(id)
	if run == nil || !a.store.hasTeamAccessLocked(u.ID, u.Role, run.TeamID) || run.Analysis == nil {
		a.store.mu.RUnlock()
		return
	}
	source := a.store.sourceByIDLocked(run.APIDocSourceID)
	if source == nil {
		a.store.mu.RUnlock()
		return
	}
	originalAuthor := ""
	for _, account := range a.store.state.Users {
		if account.ID == run.UserID {
			originalAuthor = persianFullName(account.FullName)
			break
		}
	}
	docTitle := sourceDocumentUseCaseTitle(source.Path)
	if pstr(run.Analysis, "documentationPresentationVersion") == enumPresentationVersion && pstr(run.Analysis, "generatedByFullName") == originalAuthor && pstr(run.Analysis, "sourceUseCaseTitle") == docTitle {
		a.store.mu.RUnlock()
		return
	}
	path := source.Path
	dir := run.DocumentationDir
	var media []string
	for _, v := range a.store.state.Sources {
		if v.BusinessID == run.BusinessID && v.SourceType == "UI_IMAGE" && v.IsCurrent {
			media = append(media, v.Path)
		}
	}
	a.store.mu.RUnlock()
	if dir == "" {
		return
	}
	txt, err := extractAPIDocText(path)
	if err != nil {
		return
	}
	images := sourceImageEvidence(path, media, dir)
	a.store.mu.Lock()
	rr := a.store.runByIDLocked(id)
	if rr == nil || rr.Analysis == nil {
		a.store.mu.Unlock()
		return
	}
	if pstr(rr.Analysis, "documentationPresentationVersion") == enumPresentationVersion && pstr(rr.Analysis, "generatedByFullName") == originalAuthor && pstr(rr.Analysis, "sourceUseCaseTitle") == docTitle {
		a.store.mu.Unlock()
		return
	}
	// Upgrade old analyses deterministically: remove sample operations and
	// replace endpoint labels with the Persian operation headings in source.
	if primary, err := previewSourceServices(path); err == nil && len(primary) > 0 && !strings.HasPrefix(rr.SelectedServiceKey, "section:") {
		if rr.SelectedServiceKey != "" {
			chosen := []Endpoint{}
			for _, ep := range primary {
				if serviceKey(ep.Method, ep.Path) == rr.SelectedServiceKey {
					chosen = append(chosen, ep)
				}
			}
			primary = chosen
		}
		canonicalizeServiceModel(rr.Analysis, primary)
		rr.Analysis["authoritativeSourceOperations"] = sourceOperationRegistry(primary)
	}
	annotateOutputEvidence(rr.Analysis, txt, path)
	applySourceTableRules(rr.Analysis, path)
	if rows, _, e := inspectSourceDOCX(path); e == nil {
		reconcileDocumentRequests(rr.Analysis, rows)
	}
	linkDOCXEnumFields(rr.Analysis)
	mergeSwaggerDocumentEnums(rr.Analysis)
	bindDocumentConfigs(rr.Analysis)
	rr.Analysis["sourceUseCaseTitle"] = docTitle
	rr.Analysis["documentTitle"] = docTitle
	rr.Analysis["generatedByFullName"] = originalAuthor
	rr.Analysis["uiEvidenceImages"] = assignDOCXImageOwners(path, images, rr.Analysis)
	rr.Analysis["documentationPresentationVersion"] = enumPresentationVersion
	recordAnalysisRevision(rr, "آماده‌سازی خودکار نسخهٔ مستند")
	analysis := rr.Analysis
	_ = a.store.saveLocked()
	a.store.mu.Unlock()
	_ = refreshOutputDocs(analysis, dir, id)
}

var hiddenDocSeparators = strings.NewReplacer("\u200b", "", "\u200c", "", "\u200e", "", "\u200f", "", " ", "", "\n", "")

func normalizedDocEndpoint(endpoint string) string {
	x := strings.ToLower(hiddenDocSeparators.Replace(endpoint))
	if i := strings.Index(x, "/cms/rest/"); i >= 0 {
		x = x[i+len("/cms/rest"):]
	} else if i := strings.Index(x, "/rest/"); i >= 0 {
		x = x[i+len("/rest"):]
	}
	if idx := strings.Index(x, "?"); idx >= 0 {
		x = x[:idx]
	}
	return strings.TrimSuffix(x, "/")
}

// Attach cell-level rules to the matching API service, never to an unrelated
// service with an identically named field. Swagger contract remains unchanged.
func applySourceTableRules(a map[string]any, docPath string) {
	tables := readDOCXTables(docPath)
	current := ""
	currentMethod := ""
	inOut := ""
	for _, table := range tables {
		if len(table) >= 2 && len(table[0]) >= 2 && strings.Contains(table[0][0], "آدرس") {
			current = normalizedDocEndpoint(table[0][1])
			currentMethod = ""
			if len(table[1]) >= 2 {
				method := strings.ToUpper(strings.TrimSpace(table[1][1]))
				switch method {
				case "GET", "POST", "PUT", "PATCH", "DELETE":
					currentMethod = method
				}
			}
			inOut = ""
			continue
		}
		if len(table) >= 3 && len(table[0]) >= 2 && sourceClean(table[0][0]) == "مشخصه" {
			current, currentMethod = "", ""
			for _, row := range table[1:] {
				if len(row) < 2 {
					continue
				}
				switch sourceClean(row[0]) {
				case "مسیر":
					current = normalizedDocEndpoint(sourceClean(row[1]))
				case "روش درخواست":
					currentMethod = strings.ToUpper(sourceClean(row[1]))
				}
			}
			continue
		}
		if current == "" || len(table) < 2 {
			continue
		}
		header := strings.Join(table[0], "|")
		if !strings.Contains(header, "معادل در Swagger") && !strings.Contains(header, "معادل|") && !strings.Contains(header, "معادل در") {
			continue
		}
		if strings.Contains(header, "نوع Header") || (len(table[0]) == 5 && !strings.Contains(header, "validation")) {
			inOut = "responseFields"
		} else {
			inOut = "requestFields"
		}
		if len(table[0]) < 3 {
			continue
		}
		for _, sv := range asSlice(a["services"]) {
			service := anyMap(sv)
			contract := anyMap(service["effectiveContract"])
			servicePath := pstr(service, "sourceEndpoint")
			if servicePath == "" {
				servicePath = pstr(contract, "endpoint")
			}
			serviceMethod := pstr(service, "sourceMethod")
			if serviceMethod == "" {
				serviceMethod = pstr(contract, "method")
			}
			sp := normalizedDocEndpoint(servicePath)
			if sp == "" || current == "" || sp != current || (currentMethod != "" && !strings.EqualFold(currentMethod, serviceMethod)) {
				continue
			}
			for _, row := range table[1:] {
				if len(row) < 3 {
					continue
				}
				technical := strings.TrimSpace(hiddenDocSeparators.Replace(row[2]))
				if technical == "" {
					continue
				}
				for _, fv := range asSlice(service[inOut]) {
					f := anyMap(fv)
					if !strings.EqualFold(hiddenDocSeparators.Replace(pstr(f, "technicalName")), technical) {
						continue
					}
					detail := map[string]any{"label": strings.TrimSpace(row[1]), "sourceType": func() string {
						if len(row) > 3 {
							return strings.TrimSpace(row[3])
						}
						return ""
					}()}
					if inOut == "requestFields" {
						if len(row) > 4 {
							detail["validation"] = strings.TrimSpace(row[4])
						}
						if len(row) > 5 {
							detail["requiredLabel"] = strings.TrimSpace(row[5])
						}
						if len(row) > 6 {
							detail["description"] = strings.TrimSpace(row[6])
						} else if len(row) == 6 && strings.Contains(header, "فیلد اجباری") {
							delete(detail, "validation")
							detail["requiredLabel"] = strings.TrimSpace(row[4])
							detail["description"] = strings.TrimSpace(row[5])
						}
					} else {
						if len(row) > 4 {
							detail["description"] = strings.TrimSpace(row[4])
						}
					}
					f["sourceTableEvidence"] = detail
					break
				}
			}
		}
	}
}
