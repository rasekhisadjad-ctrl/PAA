package main

import (
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
)

func serviceKey(method, path string) string {
	return strings.ToUpper(strings.TrimSpace(method)) + " " + normalizeEndpoint(path)
}
func previewSourceServices(path string) ([]Endpoint, error) {
	var services []Endpoint
	if isDOCX(path) {
		if labeled, err := inspectLabeledDOCXOperations(path); err == nil && len(labeled) > 0 {
			services = sourceServicesToEndpoints(labeled)
		} else if primary, err := detectDOCXPrimaryOperations(path); err == nil && len(primary) > 0 {
			services = primary
		}
		if len(services) == 0 {
			structured, _, err := inspectSourceDOCX(path)
			if err == nil && len(structured) > 0 {
				services = sourceServicesToEndpoints(structured)
			}
		}
	}
	if len(services) == 0 {
		text, err := extractAPIDocText(path)
		if err != nil {
			return nil, err
		}
		services = detectScopedDocumentServices(text)
	}
	// An endpoint with an unknown method cannot safely be selected by itself.
	unique := map[string]bool{}
	out := make([]Endpoint, 0, len(services))
	for _, svc := range services {
		if svc.Method == "" || svc.Path == "" {
			continue
		}
		key := serviceKey(svc.Method, svc.Path)
		if unique[key] {
			continue
		}
		unique[key] = true
		out = append(out, svc)
	}
	return out, nil
}
func displayRunTitle(run AnalysisRun, businesses []BusinessNode) string {
	if run.SelectedServiceTitle != "" {
		return run.SelectedServiceTitle
	}
	for _, b := range businesses {
		if b.ID == run.BusinessID && b.Name != "" {
			return b.Name
		}
	}
	return "تحلیل بدون عنوان"
}
func (a *App) handleServicePreview(w http.ResponseWriter, r *http.Request, u *User) {
	bid, _ := strconv.Atoi(r.PathValue("id"))
	a.store.mu.RLock()
	b := a.store.businessByIDLocked(bid)
	if b == nil || !a.store.hasTeamAccessLocked(u.ID, u.Role, b.TeamID) {
		a.store.mu.RUnlock()
		jsonError(w, 404, "بیزنس پیدا نشد")
		return
	}
	src := a.store.currentSourceLocked(bid, "API_DOC")
	codePath := ""
	if c := a.store.currentSourceLocked(bid, "BACKEND_CODE"); c != nil {
		codePath = c.Path
	}
	title := b.Name
	var sourcePath, filename string
	var version int
	var swaggerPath string
	if sw := a.store.currentSwaggerLocked(b.TeamID); sw != nil {
		swaggerPath = sw.Path
	}
	if src != nil {
		sourcePath = src.Path
		filename = src.Filename
		version = src.VersionNo
	}
	a.store.mu.RUnlock()
	if sourcePath == "" && swaggerPath != "" {
		snap, err := parseSwaggerFileMode(swaggerPath, true)
		if err != nil {
			jsonError(w, 422, "فایل Swagger فعال قابل پردازش نیست.")
			return
		}
		services, sections := swaggerScopePreview(snap)
		jsonWrite(w, 200, map[string]any{"services": services, "sections": sections, "status": "READY", "sourceKind": "SWAGGER", "count": len(services)})
		return
	}
	if sourcePath == "" && codePath != "" {
		data, e := os.ReadFile(codePath)
		if e != nil {
			jsonError(w, 422, "Cannot read source")
			return
		}
		rows := []map[string]string{}
		for _, ep := range codeEndpoints(string(data)) {
			rows = append(rows, map[string]string{"key": serviceKey(ep.Method, ep.Path), "method": ep.Method, "endpoint": ep.Path, "title": ep.Method + " " + ep.Path})
		}
		jsonWrite(w, 200, map[string]any{"services": rows, "sections": []any{}, "sourceKind": "BACKEND_CODE", "count": len(rows)})
		return
	}
	if sourcePath == "" {
		jsonWrite(w, 200, map[string]any{"services": []any{}, "status": "NO_SOURCE"})
		return
	}
	services, err := previewSourceServices(sourcePath)
	if err != nil {
		jsonError(w, 422, "پیش‌استخراج ساختاری مستند ممکن نیست: "+err.Error())
		return
	}
	out := make([]map[string]any, 0, len(services))
	for _, ep := range services {
		title := strings.TrimSpace(ep.BusinessName)
		if title == "" {
			title = fmt.Sprintf("%s %s", ep.Method, ep.Path)
		}
		out = append(out, map[string]any{"key": serviceKey(ep.Method, ep.Path), "title": title, "method": ep.Method, "endpoint": ep.Path})
	}
	sections := []map[string]any{}
	var defaultSection string
	if isDOCX(sourcePath) {
		ops, _ := inspectLabeledDOCXOperations(sourcePath)
		defaultSection = documentSectionKey(title, ops)
		seen := map[string]bool{}
		for _, op := range ops {
			if seen[op.SectionKey] {
				continue
			}
			seen[op.SectionKey] = true
			sections = append(sections, map[string]any{"key": op.SectionKey, "title": op.Section, "count": len(documentSectionOperations(ops, op.SectionKey))})
		}
	}
	jsonWrite(w, 200, map[string]any{"services": out, "sections": sections, "defaultSection": defaultSection, "status": "READY", "filename": filename, "sourceVersion": version, "count": len(out)})
}

// Keep selected service evidence, its heading and nearby rules; do not send
// unrelated operations' descriptions to the semantic engine. Full-source
// extraction remains authoritative for the selected technical contract.
func serviceScopedEvidenceText(text string, ep Endpoint) string {
	lines := strings.Split(text, "\n")
	names := []string{normalizeEndpoint(ep.Path), strings.TrimPrefix(ep.Path, "/CMS/rest"), ep.BusinessName}
	hit := -1
	for i, line := range lines {
		for _, term := range names[:2] {
			if len(term) > 4 && strings.Contains(strings.ReplaceAll(line, " ", ""), strings.ReplaceAll(term, " ", "")) {
				hit = i
				break
			}
		}
		if hit >= 0 {
			break
		}
	}
	if hit < 0 {
		return strings.Join([]string{ep.BusinessName, ep.Method + " " + ep.Path}, "\n")
	}
	start := hit - 12
	if start < 0 {
		start = 0
	}
	end := hit + 145
	if end > len(lines) {
		end = len(lines)
	}
	return ep.BusinessName + "\n" + ep.Method + " " + ep.Path + "\n" + strings.Join(lines[start:end], "\n")
}

// Isolate an actual Heading1 section for a chosen operation, preventing other
// use cases from leaking into semantic prompts. Method matters for shared routes.
func serviceScopedDOCXText(path string, chosen Endpoint) (string, error) {
	blocks, err := readDOCXBlocks(path)
	if err != nil {
		return "", err
	}
	type section struct {
		name   string
		blocks []sourceBlock
	}
	var sections []section
	for _, block := range blocks {
		if block.Cells == nil && (strings.EqualFold(block.ParagraphStyle, "Heading1") || strings.EqualFold(block.ParagraphStyle, "Heading 1")) {
			sections = append(sections, section{name: sourceClean(block.Text)})
		}
		if len(sections) > 0 {
			sections[len(sections)-1].blocks = append(sections[len(sections)-1].blocks, block)
		}
	}
	for _, sec := range sections {
		hasPath, hasMethod := false, false
		for _, block := range sec.blocks {
			if len(block.Cells) < 2 {
				continue
			}
			for i, val := range block.Cells {
				if serviceKey(chosen.Method, sourcePath(val)) == serviceKey(chosen.Method, chosen.Path) {
					hasPath = true
				}
				if i == 1 && strings.EqualFold(strings.TrimSpace(val), chosen.Method) {
					hasMethod = true
				}
			}
		}
		if !hasPath || !hasMethod {
			continue
		}
		lines := []string{sec.name}
		for _, block := range sec.blocks {
			if block.Cells != nil {
				lines = append(lines, strings.Join(block.Cells, " | "))
			} else if block.Text != "" {
				lines = append(lines, block.Text)
			}
		}
		return strings.Join(lines, "\n"), nil
	}
	return "", fmt.Errorf("بخش مستقل سرویس در Word پیدا نشد")
}
