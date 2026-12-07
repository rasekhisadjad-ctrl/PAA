package main

import (
	"archive/zip"
	"encoding/xml"
	"fmt"
	"io"
	"regexp"
	"strings"
	"unicode"
)

// Source-side business contract is retained SEPARATELY from effective Swagger.
// It is never promoted into a verified OpenAPI contract without confirmation.
type sourceField struct {
	Name, Label, Type, Description string
	Default, Validation            string
	Location                       string
	Required                       bool
	RequiredKnown                  bool
	Row                            int
}
type sourceService struct {
	Path, Method, Name                    string
	Section, SectionKey, Reference, Prose string
	Input, Output                         []sourceField
	Index                                 int
}
type sourceBlock struct {
	Text           string
	Cells          []string
	TableRow       int
	ParagraphStyle string
}

func sourceClean(s string) string {
	s = strings.NewReplacer("\u200b", "", "\u200e", "", "\u200f", "", "\u202a", "", "\u202b", "", "\u202c", "", "\ufeff", "", "\u00ad", "").Replace(s)
	return strings.TrimSpace(strings.Join(strings.Fields(s), " "))
}
func readDOCXBlocks(path string) ([]sourceBlock, error) {
	z, err := zip.OpenReader(path)
	if err != nil {
		return nil, err
	}
	defer z.Close()
	var file *zip.File
	for _, f := range z.File {
		if f.Name == "word/document.xml" {
			file = f
			break
		}
	}
	if file == nil {
		return nil, fmt.Errorf("document.xml یافت نشد")
	}
	rd, err := file.Open()
	if err != nil {
		return nil, err
	}
	defer rd.Close()
	dec := xml.NewDecoder(rd)
	var blocks []sourceBlock
	var paragraph strings.Builder
	var cell strings.Builder
	var cells []string
	inCell, inP, inText, inInstr := false, false, false, false
	paragraphStyle := ""
	tableRow := 0
	for {
		tok, e := dec.Token()
		if e == io.EOF {
			break
		}
		if e != nil {
			return nil, e
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "tr":
				cells = nil
				tableRow++
			case "tc":
				inCell = true
				cell.Reset()
			case "p":
				inP = true
				paragraphStyle = ""
				paragraph.Reset()
			case "pStyle":
				if inP {
					for _, attr := range t.Attr {
						if attr.Name.Local == "val" {
							paragraphStyle = attr.Value
							break
						}
					}
				}
			case "t":
				inText = true
			case "instrText":
				inInstr = true
			case "tab":
				if inP {
					paragraph.WriteByte(' ')
				}
			case "br":
				if inP {
					paragraph.WriteString(" ")
				}
			}
		case xml.CharData:
			if inP && inText && !inInstr {
				paragraph.Write([]byte(t))
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "t":
				inText = false
			case "instrText":
				inInstr = false
			case "p":
				p := sourceClean(paragraph.String())
				if p != "" {
					if inCell {
						if cell.Len() > 0 {
							cell.WriteByte(' ')
						}
						cell.WriteString(p)
					} else {
						blocks = append(blocks, sourceBlock{Text: p, ParagraphStyle: paragraphStyle})
					}
				}
				paragraph.Reset()
				inP = false
			case "tc":
				cells = append(cells, sourceClean(cell.String()))
				inCell = false
			case "tr":
				if len(cells) > 0 {
					blocks = append(blocks, sourceBlock{Cells: append([]string{}, cells...), TableRow: tableRow})
				}
				cells = nil
			}
		}
	}
	return blocks, nil
}

var sourceIndexRE = regexp.MustCompile(`^[0-9۰-۹]{1,3}$`)
var sourceFieldNameRE = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*(?:\[\])?$`)
var sourceParameterNameRE = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_-]*(?:\[\])?(?:\.[a-zA-Z_][a-zA-Z0-9_-]*(?:\[\])?)*$`)
var sourcePathRE = regexp.MustCompile(`(?i)/cms/rest/([a-z0-9_{}./\-]+)`)

func sourcePath(text string) string {
	text = sourceClean(text)
	text = strings.ReplaceAll(text, " ", "")
	text = strings.TrimSpace(text)
	m := sourcePathRE.FindStringSubmatch(text)
	if len(m) < 2 {
		return ""
	}
	return "/" + strings.Trim(m[1], "/")
}
func inspectSourceDOCX(path string) ([]sourceService, []string, error) {
	if ops, err := inspectLabeledDOCXOperations(path); err == nil && len(ops) > 0 {
		return ops, labeledOperationProse(ops), nil
	}
	blocks, err := readDOCXBlocks(path)
	if err != nil {
		return nil, nil, err
	}
	var services []sourceService
	var prose []string
	lastHeading := ""
	current := -1
	mode := ""
	for _, block := range blocks {
		if block.Cells == nil {
			line := sourceClean(block.Text)
			if line == "" {
				continue
			}
			// Ignore navigation fields, repeated footers, page numbers and TOC entries.
			if strings.Contains(line, "PAGEREF") || strings.Contains(line, "TOC ") {
				continue
			}
			if strings.Contains(line, "پارامترهای ورودی") {
				mode = "request"
				continue
			}
			if strings.Contains(line, "پارامترهای خروجی") {
				mode = "response"
				if strings.Contains(strings.ToLower(line), "header") || strings.Contains(line, "هدر") {
					mode = "response_header"
				}
				continue
			}
			// A Word Heading 1 is the authoritative title for the NEXT endpoint.
			// Titles such as "چاپ سند" or "دریافت لیست شعب" do not start with "سرویس".
			// Do not inherit the preceding heading into a new service.
			isHeading := strings.EqualFold(block.ParagraphStyle, "Heading1") || strings.EqualFold(block.ParagraphStyle, "Heading 1")
			if isHeading && len([]rune(line)) < 160 {
				if strings.Contains(strings.ToLower(line), "enum") || strings.Contains(line, "کانفیگ") || strings.Contains(line, "اطلاعات تکمیلی") {
					lastHeading = ""
					current = -1
					mode = ""
				} else {
					lastHeading = line
				}
			} else if !isHeading && lastHeading == "" && strings.HasPrefix(line, "سرویس ") && !strings.Contains(strings.ToLower(line), "enum") && len([]rune(line)) < 130 {
				// Fallback for non-styled documents; a heading with a style wins.
				lastHeading = line
			}
			if current >= 0 && mode == "" && !isHeading && len([]rune(line)) >= 16 && len([]rune(line)) < 1100 && services[current].Prose == "" {
				services[current].Prose = line
			}
			if len([]rune(line)) >= 16 && len([]rune(line)) < 1100 {
				prose = append(prose, line)
			}
			continue
		}
		cells := block.Cells
		if len(cells) >= 2 {
			label := sourceClean(cells[0])
			value := sourceClean(cells[1])
			if label == "آدرس" || (strings.Contains(label, "آدرس") && strings.Contains(value, "/CMS/")) {
				path := sourcePath(value)
				if path != "" && !strings.Contains(strings.ToLower(path), "/enums") {
					services = append(services, sourceService{Path: path, Name: lastHeading, Index: block.TableRow})
					current = len(services) - 1
					mode = ""
				}
				continue
			}
			if current >= 0 && (strings.Contains(label, "متد") || label == "" || strings.EqualFold(label, "Method")) {
				// In several actual source DOCX files, the method row has a blank first cell.
				method := strings.ToUpper(value)
				switch method {
				case "GET", "POST", "PUT", "PATCH", "DELETE":
					services[current].Method = method
					continue
				}
			}
		}
		if current < 0 || len(cells) < 4 {
			continue
		}
		if !sourceIndexRE.MatchString(sourceClean(cells[0])) {
			continue
		}
		name := sourceClean(cells[2])
		if !sourceParameterNameRE.MatchString(name) {
			continue
		}
		f := sourceField{Name: name, Label: sourceClean(cells[1]), Type: sourceClean(cells[3]), Row: block.TableRow}
		if mode == "response_header" {
			f.Location = "RESPONSE_HEADER"
		}
		if len(cells) >= 7 {
			f.Description = sourceClean(cells[6])
			required := sourceClean(cells[5])
			if required == "بله" || required == "خیر" {
				f.RequiredKnown = true
				f.Required = required == "بله"
			}
		}
		if len(cells) >= 5 && f.Description == "" {
			f.Description = sourceClean(cells[4])
		}
		if mode == "request" {
			services[current].Input = append(services[current].Input, f)
		} else if mode == "response" || mode == "response_header" {
			services[current].Output = append(services[current].Output, f)
		}
	}
	// Stable de-duplication avoids repeated rows from long documents.
	for i := range services {
		for _, which := range []string{"in", "out"} {
			arr := services[i].Input
			if which == "out" {
				arr = services[i].Output
			}
			unique := make([]sourceField, 0, len(arr))
			seen := map[string]bool{}
			for _, f := range arr {
				if !seen[f.Name] {
					seen[f.Name] = true
					unique = append(unique, f)
				}
			}
			if which == "in" {
				services[i].Input = unique
			} else {
				services[i].Output = unique
			}
		}
	}
	return services, prose, nil
}
func isDOCX(path string) bool { return strings.HasSuffix(strings.ToLower(path), ".docx") }

func apiDocFieldType(t string) string {
	t = strings.ToLower(sourceClean(t))
	switch {
	case strings.Contains(t, "bool"):
		return "boolean"
	case strings.Contains(t, "int"), strings.Contains(t, "long"):
		return "integer"
	case strings.Contains(t, "double"), strings.Contains(t, "float"), strings.Contains(t, "decimal"), strings.Contains(t, "number"):
		return "number"
	case strings.Contains(t, "array"), strings.Contains(t, "[]"):
		return "array"
	case strings.Contains(t, "object"):
		return "object"
	case strings.Contains(t, "string"):
		return "string"
	}
	return ""
}
func attachSourceEvidence(base map[string]any, src []sourceService, businessID int) {
	services := asSlice(base["services"])
	byOperation := map[string]sourceService{}
	byPath := map[string][]sourceService{}
	for _, s := range src {
		path := normalizeEndpoint(s.Path)
		key := strings.ToUpper(strings.TrimSpace(s.Method)) + " " + path
		if _, exists := byOperation[key]; !exists {
			byOperation[key] = s // keep the first complete source table; later duplicates are audited separately
		}
		byPath[path] = append(byPath[path], s)
	}
	ui := asSlice(base["uiFields"])
	maps := asSlice(base["fieldMappings"])
	conflicts := asSlice(base["conflicts"])
	trace := asSlice(base["traceability"])
	deps := asSlice(base["dependencies"])
	for _, v := range services {
		svc := anyMap(v)
		c := anyMap(svc["effectiveContract"])
		// The source document decides which evidence belongs to which service.
		// Swagger may change a method, but must NEVER transfer another method's
		// input/output fields onto that source operation.
		sourceMethod := strings.ToUpper(pstr(svc, "sourceMethod"))
		sourcePath := normalizeEndpoint(pstr(svc, "sourceEndpoint"))
		doc, ok := byOperation[sourceMethod+" "+sourcePath]
		if !ok && sourceMethod == "" {
			if candidates := byPath[sourcePath]; len(candidates) == 1 {
				doc, ok = candidates[0], true
			}
		}
		if !ok && sourcePath == "" {
			effectiveMethod := strings.ToUpper(pstr(c, "method"))
			path := normalizeEndpoint(pstr(c, "endpoint"))
			doc, ok = byOperation[effectiveMethod+" "+path]
			if !ok && len(byPath[path]) == 1 {
				doc, ok = byPath[path][0], true
			}
		}
		if !ok {
			continue
		}
		ref := pstr(svc, "serviceId")
		if doc.Name != "" {
			svc["businessName"] = doc.Name
			svc["documentedOperationTitle"] = doc.Name
		}
		for _, pair := range []struct {
			key     string
			fields  []sourceField
			request bool
		}{{"requestFields", doc.Input, true}, {"responseFields", doc.Output, false}} {
			current := asSlice(svc[pair.key])
			byName := map[string]map[string]any{}
			for _, x := range current {
				m := anyMap(x)
				byName[pstr(m, "technicalName")] = m
			}
			missingInSwagger := []string{}
			missingResponseHeaders := []string{}
			for _, f := range pair.fields {
				if f.Name == "" {
					continue
				}
				docC := map[string]any{"dataType": apiDocFieldType(f.Type), "sourceType": f.Type, "required": f.Required, "requiredKnown": f.RequiredKnown, "location": f.Location, "label": f.Label, "description": f.Description, "defaultValue": f.Default, "validation": f.Validation}
				field, existing := byName[f.Name]
				if !existing {
					for path, candidate := range byName {
						if strings.EqualFold(path, f.Name) {
							field, existing = candidate, true
							break
						}
					}
				}
				if !existing && pair.request && pathTemplateContainsField(pstr(c, "endpoint"), f.Name) {
					// The path template proves the name/location, not a typed schema.
					field = map[string]any{"technicalName": strings.TrimSpace(f.Name), "businessLabel": f.Label,
						"effectiveContract":      map[string]any{"dataType": "", "required": true},
						"requestBehavior":        map[string]any{"parameterLocation": "PATH", "send": true},
						"evidenceSource":         "SWAGGER_PATH_TEMPLATE",
						"sourceValidationStatus": "PATH_NAME_VERIFIED_TYPE_PENDING"}
					current = append(current, field)
					byName[f.Name] = field
					existing = true
				}
				if !existing {
					// API Docs often flatten resultData.id to "id". Match only a
					// unique nested leaf; ambiguous names must remain unverified.
					count := 0
					for path, candidate := range byName {
						if strings.HasSuffix(path, "."+f.Name) || strings.HasSuffix(path, "[]."+f.Name) {
							field = candidate
							count++
						}
					}
					existing = count == 1
				}
				if !existing && !pair.request {
					// Unambiguous leaf match for flattened resultData and array items.
					count := 0
					var matched map[string]any
					for path, candidate := range byName {
						parts := strings.Split(strings.ReplaceAll(path, "[]", ""), ".")
						if strings.EqualFold(parts[len(parts)-1], f.Name) {
							matched = candidate
							count++
						}
					}
					if count == 1 {
						field, existing = matched, true
					}
				}
				if existing {
					field["businessLabel"] = f.Label
					field["documentContract"] = docC
					fromExample := pstr(field, "evidenceSource") == "SWAGGER_EXAMPLE"
					if fromExample {
						field["evidenceSource"] = "SWAGGER_EXAMPLE_AND_API_DOC"
					} else {
						field["evidenceSource"] = "SWAGGER_AND_API_DOC"
					}
					ec := anyMap(field["effectiveContract"])
					if f.RequiredKnown && f.Required != asBool(ec["required"]) && pair.request {
						conflicts = append(conflicts, map[string]any{"conflictId": fmt.Sprintf("CNF-%03d", len(conflicts)+1), "category": "REQUIRED", "targetRef": ref + "." + f.Name, "fieldSide": pair.key, "apiDocValue": f.Required, "swaggerValue": ec["required"], "effectiveValue": ec["required"], "severity": "MEDIUM", "resolution": "USE_SWAGGER", "documentationCommentRequired": true, "humanReviewRequired": false, "comment": "الزامی بودن فیلد در API Doc و Swagger متفاوت است؛ Swagger مرجع فنی باقی می‌ماند."})
					}
					dt := apiDocFieldType(f.Type)
					if dt != "" && pstr(ec, "dataType") != "" && dt != pstr(ec, "dataType") && !(dt == "integer" && pstr(ec, "dataType") == "number") {
						conflicts = append(conflicts, map[string]any{"conflictId": fmt.Sprintf("CNF-%03d", len(conflicts)+1), "category": "FIELD_TYPE", "targetRef": ref + "." + f.Name, "fieldSide": pair.key, "apiDocValue": dt, "swaggerValue": ec["dataType"], "effectiveValue": ec["dataType"], "severity": "MEDIUM", "resolution": "USE_SWAGGER", "documentationCommentRequired": true, "humanReviewRequired": false, "comment": "نوع داده در API Doc و Swagger مغایرت دارد؛ نوع Swagger مرجع فنی است."})
					}
				} else {
					// Show documentary-only fields, but do not assert any Swagger contract.
					field = map[string]any{"technicalName": f.Name, "businessLabel": f.Label, "documentContract": docC, "evidenceSource": "API_DOC_ONLY", "sourceValidationStatus": "PENDING_SWAGGER_VERIFICATION", "effectiveContract": map[string]any{}}
					current = append(current, field)
					if !pair.request && f.Location == "RESPONSE_HEADER" {
						missingResponseHeaders = append(missingResponseHeaders, f.Name)
					} else {
						missingInSwagger = append(missingInSwagger, f.Name)
					}
				}
				// A source table explicitly naming a lookup endpoint establishes an
				// option-population dependency without any speculative runtime flow.
				if pair.request && strings.Contains(f.Type, "/") {
					referenced := sourcePathFromField(f.Type)
					for _, candidate := range services {
						cs := anyMap(candidate)
						cc := anyMap(cs["effectiveContract"])
						if referenced != "" && normalizeEndpoint(pstr(cc, "endpoint")) == normalizeEndpoint(referenced) && strings.EqualFold(pstr(cc, "method"), "GET") {
							deps = append(deps, map[string]any{
								"from": map[string]any{"serviceRef": pstr(cs, "serviceId")},
								"to":   map[string]any{"serviceRef": ref, "fieldRef": f.Name},
								"type": "LOOKUP_VALUES", "confidence": 0.99, "classification": "FACT",
								"evidence": []any{map[string]any{"source": "API_DOC", "tableRow": f.Row, "text": f.Type}},
							})
							break
						}
					}
				}
				if pair.request && f.Label != "" && !strings.EqualFold(f.Label, f.Name) && f.Label != "-" {
					ui = append(ui, map[string]any{"technicalName": f.Name, "businessLabel": f.Label, "roles": []any{"UI_FIELD", "REQUEST_FIELD"}, "controlType": "UNKNOWN", "serviceRef": ref, "visible": nil, "confidence": 0.85, "evidence": []any{map[string]any{"source": "API_DOC", "tableRow": f.Row}}})
					maps = append(maps, map[string]any{"source": map[string]any{"uiModelRef": ref, "fieldRef": f.Name}, "target": map[string]any{"serviceRef": ref, "fieldRef": f.Name}, "mappingType": "UI_TO_REQUEST", "confidence": 0.95, "decision": "SOURCE_EXPLICIT", "evidence": []any{map[string]any{"source": "API_DOC", "tableRow": f.Row}}})
				}
			}
			if len(missingResponseHeaders) > 0 {
				base["analysisWarnings"] = append(asSlice(base["analysisWarnings"]), fmt.Sprintf("هدرهای پاسخ سرویس «%s» فقط در مستند مبدأ آمده‌اند؛ به تصمیم انسانی ارسال نشدند: %s", pstr(svc, "businessName"), strings.Join(missingResponseHeaders, ", ")))
			}
			if len(missingInSwagger) > 0 {
				conflicts = append(conflicts, map[string]any{
					"conflictId": fmt.Sprintf("CNF-%03d", len(conflicts)+1), "category": "FIELDS_NOT_VERIFIED_IN_SWAGGER", "targetRef": ref, "fieldSide": pair.key,
					"apiDocValue": strings.Join(missingInSwagger, ", "), "swaggerValue": "NOT_SPECIFIED", "effectiveValue": "NOT_SPECIFIED",
					"severity": "MEDIUM", "resolution": "NEEDS_HUMAN_DECISION", "documentationCommentRequired": true, "humanReviewRequired": true,
					"comment": fmt.Sprintf("در %s تعداد %d فیلد فقط در مستند دیده شده‌اند و در سوئگر استخراج‌شده اثبات نشده‌اند. فیلدها برای بازبینی حفظ شده‌اند.", map[bool]string{true: "ورودی", false: "خروجی"}[pair.request], len(missingInSwagger)),
				})
			}
			svc[pair.key] = current
		}
		trace = append(trace, map[string]any{"classification": "FACT", "statement": doc.Name + " — " + doc.Method + " " + doc.Path, "confidence": 1.0, "evidence": []any{map[string]any{"source": "API_DOC", "tableRow": doc.Index}}})
	}
	base["uiFields"] = ui
	base["fieldMappings"] = maps
	base["conflicts"] = conflicts
	base["traceability"] = trace
	base["dependencies"] = deps
	mergeSemantic(base, map[string]any{}, businessID)
}
func evidenceFromProse(prose []string, base map[string]any, businessID int) {
	if len(prose) == 0 {
		return
	}
	services := asSlice(base["services"])
	find := func(path string) []any {
		for _, v := range services {
			m := anyMap(v)
			if strings.Contains(strings.ToLower(pstr(anyMap(m["effectiveContract"]), "endpoint")), strings.ToLower(path)) {
				return []any{m["serviceId"]}
			}
		}
		return []any{}
	}
	addScenario := func(name, statement, sub string, refs []any) {
		if strings.TrimSpace(statement) == "" {
			return
		}
		appendSemanticBatch(base, map[string]any{"scenarios": []any{map[string]any{
			"name": name, "description": statement, "serviceRefs": refs, "confidence": 0.98, "classification": "FACT", "scenarioType": "SOURCE_EXPLICIT_ALTERNATIVE",
			"evidence": []any{map[string]any{"source": "API_DOC", "excerpt": statement, "documentedAlternative": sub}},
		}}}, businessID)
	}
	addRule := func(stmt string) {
		appendSemanticBatch(base, map[string]any{"businessRules": []any{map[string]any{
			"statement": stmt, "ruleType": "DOCUMENTED_BEHAVIOR", "status": "EVIDENCED", "confidence": 0.98,
			"evidence": []any{map[string]any{"source": "API_DOC", "excerpt": stmt}},
		}}}, businessID)
	}
	for i, line := range prose {
		text := sourceClean(line)
		if len([]rune(text)) > 520 {
			continue
		}
		request := find("/requests/secondary/cards")
		switch {
		case strings.Contains(text, "قابلیت دریافت با شماره کارت قبلی"):
			addScenario("ثبت با شماره کارت قبلی", text, "شماره کارت قبلی", request)
			addScenario("ثبت با شماره کارت جدید", text, "شماره کارت جدید", request)
		case strings.Contains(text, "اعتبارسنجی برای کارت های نقدی") || strings.Contains(text, "اعتبارسنجی برای کارت‌های نقدی"):
			addScenario("ارسال کد تأیید برای کارت نقدی", text, "ارسال کد", find("send-confirmation-code"))
			addScenario("اعتبارسنجی کد تأیید کارت نقدی", text, "اعتبارسنجی", find("confirmation-code/validate"))
		case strings.Contains(text, "دریافت کارمزد به صورت نقدی"):
			for _, label := range []string{"نقدی", "برداشت از سپرده", "سرفصل تبلیغات", "عدم دریافت هزینه"} {
				addScenario("پرداخت کارمزد: "+label, text, label, request)
			}
			addRule(text)
		case strings.Contains(text, "اعمال تحفیف در دریافت کارمزد") || strings.Contains(text, "اعمال تخفیف در دریافت کارمزد"):
			addScenario("اعمال تخفیف کارمزد", text, "تخفیف", request)
		case strings.Contains(text, "در صورت مفقود شدن") && strings.Contains(text, "کارت المثنی"):
			for _, label := range []string{"مفقود شدن", "آسیب دیدن", "دزدیده شدن"} {
				addScenario("صدور المثنی به علت "+label, text, label, request)
			}
		case strings.HasPrefix(text, "اگر کانفیگ"):
			// DOCX paragraph boundaries may separate the flag from its effect.
			condition := text
			if i+1 < len(prose) && strings.Contains(prose[i+1], "فعال باشد") {
				condition += "؛ " + sourceClean(prose[i+1])
			}
			addRule(condition)
		case strings.Contains(text, "براساس این سرویس") && strings.Contains(text, "درخواست المثنی"):
			addRule(text)
		}
	}
}

var fieldServiceRE = regexp.MustCompile(`(?i)/(?:card|customer)/[a-z0-9_/-]+`)

func sourcePathFromField(text string) string {
	c := strings.ReplaceAll(sourceClean(text), " ", "")
	if m := fieldServiceRE.FindString(c); m != "" {
		return m
	}
	return ""
}
func normalizePersianWhitespace(s string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) && r != '\n' {
			return ' '
		}
		return r
	}, s))
}

func pathTemplateContainsField(endpoint, field string) bool {
	endpoint = strings.ToLower(endpoint)
	return strings.Contains(endpoint, "{"+strings.ToLower(strings.TrimSpace(field))+"}")
}
