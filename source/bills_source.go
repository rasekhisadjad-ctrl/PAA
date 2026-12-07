package main

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

var wordHeadingLevel = regexp.MustCompile(`(?i)^(?:dt)?heading\s*([123])$`)
var sectionOperationReference = regexp.MustCompile(`سرویس\s+([0-9۰-۹]+\.[0-9۰-۹]+\.[0-9۰-۹]+)`)

// A split URL/Method table uses four consecutive one-cell rows, with the
// values on separate rows. Its nearest level-three heading is the title.
func inspectLabeledDOCXOperations(path string) ([]sourceService, error) {
	blocks, err := readDOCXBlocks(path)
	if err != nil {
		return nil, err
	}
	var out []sourceService
	var group, section, heading string
	sectionIndex, operationIndex := 0, 0
	var prose []string
	current := -1
	mode := ""
	for i, block := range blocks {
		row := block.Cells
		if row == nil {
			if level := wordHeadingLevel.FindStringSubmatch(block.ParagraphStyle); len(level) > 0 {
				switch level[1] {
				case "1":
					group, section, heading = block.Text, "", ""
					sectionIndex = 0
				case "2":
					section, heading = block.Text, ""
					sectionIndex++
					operationIndex = 0
				case "3":
					heading = block.Text
					prose = nil
				}
				current, mode = -1, ""
			} else if heading != "" && current < 0 {
				prose = append(prose, block.Text)
			}
			continue
		}
		if len(row) == 1 && strings.EqualFold(strings.TrimRight(row[0], ": "), "url") && i+3 < len(blocks) && heading != "" && section != "" {
			next, methodLabel, methodValue := blocks[i+1].Cells, blocks[i+2].Cells, blocks[i+3].Cells
			if len(next) != 1 || len(methodLabel) != 1 || len(methodValue) != 1 || !strings.EqualFold(strings.TrimRight(methodLabel[0], ": "), "method") {
				continue
			}
			method := strings.ToUpper(methodValue[0])
			switch method {
			case "GET", "POST", "PUT", "PATCH", "DELETE":
			default:
				continue
			}
			u, err := url.Parse(next[0])
			if err != nil {
				continue
			}
			route := strings.TrimPrefix(u.Path, "/swagger-ui")
			if !strings.HasPrefix(route, "/") || isMetadataServicePath(route) {
				continue
			}
			operationIndex++
			out = append(out, sourceService{Path: route, Method: method, Name: heading, Index: block.TableRow,
				Section: section, SectionKey: "section:" + group + "/" + section, Reference: fmt.Sprintf("1.%d.%d", sectionIndex, operationIndex), Prose: strings.Join(prose, " ")})
			current, mode = len(out)-1, ""
			continue
		}
		if current < 0 || len(row) == 0 {
			continue
		}
		header := strings.ToLower(strings.Join(row, " "))
		if len(row) == 1 || row[0] == row[1] {
			switch {
			case strings.Contains(header, "request"):
				mode = "request"
			case strings.Contains(header, "response"):
				mode = "response"
			}
			continue
		}
		if mode == "" || len(row) < 5 || !sourceFieldNameRE.MatchString(row[2]) || row[1] == "عنوان در فرم UI" || (row[0] != "" && !sourceIndexRE.MatchString(row[0])) {
			continue
		}
		f := sourceField{Name: row[2], Label: row[1], Type: row[3], Description: row[len(row)-1], Row: block.TableRow}
		if mode == "request" && len(row) >= 7 {
			f.Default = row[4]
			required := row[len(row)-2]
			f.Required, f.RequiredKnown = required == "بله", required == "بله" || required == "خیر" || required == "-"
			if len(row) >= 8 {
				f.Validation = row[5]
			}
			out[current].Input = append(out[current].Input, f)
		} else if mode == "response" {
			out[current].Output = append(out[current].Output, f)
		}
	}
	return out, nil
}

func documentSectionKey(name string, ops []sourceService) string {
	normalize := func(s string) string {
		s = strings.ToLower(strings.Join(strings.Fields(strings.ReplaceAll(s, "‌", " ")), " "))
		return strings.TrimSpace(strings.TrimSuffix(s, " thirdparty"))
	}
	key := ""
	for _, op := range ops {
		if op.SectionKey == "" || normalize(op.Section) != normalize(name) {
			continue
		}
		if key != "" && key != op.SectionKey {
			return ""
		}
		key = op.SectionKey
	}
	return key
}

func documentSectionOperations(ops []sourceService, key string) []sourceService {
	var selected []sourceService
	for _, op := range ops {
		if op.SectionKey == key {
			selected = append(selected, op)
		}
	}
	return selected
}

func labeledOperationProse(ops []sourceService) []string {
	var parts []string
	for _, op := range ops {
		var lines []string
		lines = append(lines, op.Section, op.Name, op.Method+" "+op.Path, op.Prose)
		for _, fields := range [][]sourceField{op.Input, op.Output} {
			for _, f := range fields {
				lines = append(lines, strings.Join([]string{f.Name, f.Label, f.Type, f.Description}, " | "))
			}
		}
		parts = append(parts, strings.Join(lines, "\n"))
	}
	return parts
}

func attachLabeledOperationDetails(model map[string]any, ops []sourceService) {
	if len(ops) == 0 || ops[0].SectionKey == "" {
		return
	}
	byKey, byRef := map[string]sourceService{}, map[string]sourceService{}
	searchesPerSection := map[string]int{}
	for _, op := range ops {
		byKey[serviceKey(op.Method, op.Path)] = op
		byRef[op.SectionKey+"/"+op.Reference] = op
		if isDocumentedSearchTitle(op.Name) {
			searchesPerSection[op.SectionKey]++
		}
	}
	for _, raw := range asSlice(model["services"]) {
		s := anyMap(raw)
		op, ok := byKey[modelServiceKey(s)]
		if !ok {
			continue
		}
		s["businessName"] = op.Name
		if isDocumentedSearchTitle(op.Name) {
			var actions []string
			// A results-grid action must be documented under the same section.
			// Restrict it to the service group rooted at the search route.
			for _, action := range ops {
				if action.SectionKey == op.SectionKey && action.Path != op.Path &&
					(strings.HasPrefix(action.Path, op.Path+"/") || searchesPerSection[op.SectionKey] == 1) &&
					(strings.Contains(action.Prose, "عملیات") || strings.Contains(action.Prose, "انتهای گرید نتایج")) {
					actions = append(actions, action.Name+" — "+action.Prose)
				}
			}
			s["documentedGridActions"] = actions
			s["documentedSearch"] = true
		}
		for _, side := range []string{"requestFields", "responseFields"} {
			for _, item := range asSlice(s[side]) {
				f := anyMap(item)
				dc := anyMap(f["documentContract"])
				desc := pstr(dc, "description")
				if ref := sectionOperationReference.FindStringSubmatch(desc); len(ref) > 0 {
					if lookup, ok := byRef[op.SectionKey+"/"+ref[1]]; ok {
						desc = strings.Replace(desc, ref[0], "«"+lookup.Name+"» ("+lookup.Method+" "+lookup.Path+")", 1)
						dc["description"] = desc
					}
				}
				if pstr(dc, "label") != "" {
					f["businessLabel"] = dc["label"]
				}
			}
		}
	}
}

func isDocumentedSearchTitle(title string) bool {
	title = strings.NewReplacer(" ", "", "‌", "").Replace(title)
	return strings.Contains(title, "جستوجو") || strings.Contains(title, "جستجو")
}

func applyAnalysisPagination(model map[string]any) {
	for _, raw := range asSlice(model["services"]) {
		s := anyMap(raw)
		if isDocumentedSearchTitle(pstr(s, "businessName")) {
			s["documentedSearch"] = true
		}
		for _, item := range asSlice(s["requestFields"]) {
			f := anyMap(item)
			if name, _ := paginationDisplayField(s, f); name != "" {
				f["analysisFieldName"] = name
			}
		}
	}
}

func reportFieldName(f map[string]any) string {
	if name := pstr(f, "analysisFieldName"); name != "" {
		return name
	}
	return pstr(f, "technicalName")
}

func gridActionDescription(s map[string]any) string {
	actions := stringSlice(s["documentedGridActions"])
	if len(actions) == 0 {
		return "عملیاتی برای این گرید در مستند ذکر نشده است."
	}
	return strings.Join(actions, "\n")
}

func applyScopedEnumEvidence(model map[string]any, sw SwaggerSnapshot) {
	var related []any
	for _, raw := range asSlice(model["enums"]) {
		e := anyMap(raw)
		name := pstr(e, "name")
		if name == "" {
			continue
		}
		marker := regexp.MustCompile(`(?i)(^|[^A-Za-z0-9_-])` + regexp.QuoteMeta(name) + `($|[^A-Za-z0-9_-])`)
		var refs []string
		for _, sv := range asSlice(model["services"]) {
			s := anyMap(sv)
			for _, key := range []string{"requestFields", "responseFields"} {
				for _, fv := range asSlice(s[key]) {
					f := anyMap(fv)
					dc := anyMap(f["documentContract"])
					if !marker.MatchString(pstr(dc, "description") + " " + pstr(dc, "sourceType") + " " + pstr(dc, "validation")) {
						continue
					}
					dc["enumName"] = name
					ref := pstr(s, "serviceId") + "." + pstr(f, "technicalName")
					if !containsRef(refs, ref) {
						refs = append(refs, ref)
					}
				}
			}
		}
		if len(refs) == 0 {
			continue
		}
		e["fieldRefs"] = refs
		var routes []string
		for _, ep := range sw.Endpoints {
			if strings.EqualFold(ep.Method, "GET") && strings.HasSuffix(normalizeEndpoint(ep.Path), "/enums/"+strings.ToLower(name)) {
				routes = append(routes, ep.Method+" "+ep.Path)
			}
		}
		e["lookupRoutes"] = routes
		related = append(related, e)
	}
	model["enums"] = related
	model["enumReferencesScoped"] = true
}

func singleAnalysisService(key string) bool {
	return key != "" && !strings.HasPrefix(key, "section:") && !swaggerSectionKey(key)
}

func reportFieldExplanation(a, f map[string]any, service ...map[string]any) string {
	dc := anyMap(f["documentContract"])
	var parts []string
	if text := pstr(dc, "description"); text != "" {
		parts = append(parts, text)
		if validation := strings.Join(fieldNoteLines(pstr(dc, "validation")), "\n"); validation != "" && validation != text {
			parts = append(parts, "اعتبارسنجی: "+validation)
		}
	} else if fallback := cleanedFieldRule(a, f, service...); fallback != "" {
		parts = append(parts, fallback)
	}
	if swaggerRequired, ok := anyMap(f["effectiveContract"])["required"]; ok && !asBool(f["reviewedRequired"]) &&
		pstr(f, "evidenceSource") != "API_DOC_ONLY" && asBool(dc["requiredKnown"]) && asBool(swaggerRequired) != asBool(dc["required"]) {
		parts = append(parts, "در مستند "+reportRequiredLabel(asBool(dc["required"]))+" و در Swagger "+reportRequiredLabel(asBool(swaggerRequired))+" است.")
	}
	if asBool(f["swaggerNestedShape"]) {
		parts = append(parts, "ساختار تودرتوی این فیلد در نسخهٔ مبنای Swagger تعریف شده است.")
	}

	if technicalReportPersian(a) || pstr(a, "documentLanguage") == "en" {
		parts = append(parts, swaggerValidationNotes(a, f))
	}
	return formalTechnicalNotes(a, strings.Join(fieldNoteLines(strings.Join(parts, "\n")), "\n"))
}

func reportEnumRoutes(a, s map[string]any) []string {
	var out []string
	for _, v := range asSlice(a["enums"]) {
		e := anyMap(v)
		if s != nil {
			matched := false
			for _, ref := range stringSlice(e["fieldRefs"]) {
				if strings.HasPrefix(ref, pstr(s, "serviceId")+".") {
					matched = true
					break
				}
			}
			if !matched {
				continue
			}
		}
		for _, route := range stringSlice(e["lookupRoutes"]) {
			if !containsRef(out, route) {
				out = append(out, route)
			}
		}
	}
	return out
}
