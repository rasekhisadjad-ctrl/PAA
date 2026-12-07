package main

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
)

// Reconcile the published request against an exact, pinned operation. Swagger
// stays in the model for comparisons and consumers of the technical contract.
func reconcileDocumentRequests(a map[string]any, ops []sourceService) {
	byOperation := make(map[string]sourceService)
	duplicate := make(map[string]bool)
	for _, op := range ops {
		if len(op.Input) == 0 || op.Method == "" {
			continue
		}
		key := sourcePublicationKey(op.Method, op.Path)
		if prior, exists := byOperation[key]; exists && sourceFieldNames(prior.Input) != sourceFieldNames(op.Input) {
			duplicate[key] = true
		}
		if _, exists := byOperation[key]; !exists {
			byOperation[key] = op
		}
	}
	for _, raw := range asSlice(a["services"]) {
		svc := anyMap(raw)
		if asBool(svc["assistantDocumentEdit"]) {
			continue
		}
		key := sourcePublicationKey(pstr(svc, "sourceMethod"), pstr(svc, "sourceEndpoint"))
		if key == "" {
			contract := anyMap(svc["effectiveContract"])
			key = sourcePublicationKey(pstr(contract, "method"), pstr(contract, "endpoint"))
		}
		op, exists := byOperation[key]
		if !exists || duplicate[key] {
			continue
		}
		if op.Prose != "" {
			svc["documentedPurpose"] = op.Prose
		}
		var names []string
		reviewedOmissions := map[string]bool{}
		for _, raw := range asSlice(a["conflicts"]) {
			c := anyMap(raw)
			if pstr(c, "targetRef") != pstr(svc, "serviceId") || pstr(c, "reviewSource") != sourceSwagger || pstr(c, "category") != "FIELDS_NOT_VERIFIED_IN_SWAGGER" || sourceFieldSide(c) != "requestFields" {
				continue
			}
			for _, n := range strings.Split(pstr(c, "apiDocValue"), ",") {
				reviewedOmissions[strings.ToLower(strings.TrimSpace(n))] = true
			}
		}
		fields := asSlice(svc["requestFields"])
		var restored int
		for _, f := range op.Input {
			if reviewedOmissions[strings.ToLower(f.Name)] {
				continue
			}
			names = append(names, f.Name)
			match := publishedRequestMatch(fields, f.Name)
			if match >= 0 {
				// Carry explicit table evidence to the exact matched field, including
				// path parameters and a uniquely nested leaf that uses the documented name.
				target := anyMap(fields[match])
				doc := anyMap(target["documentContract"])
				if len(doc) == 0 {
					target["documentContract"] = publishedSourceField(f)
				}
				continue
			}
			fields = append(fields, map[string]any{
				"technicalName": f.Name, "businessLabel": f.Label, "evidenceSource": "API_DOC_ONLY",
				"sourceValidationStatus": "PENDING_SWAGGER_VERIFICATION", "documentContract": publishedSourceField(f),
			})
			restored++
		}
		svc["requestFields"] = fields
		svc["publishedRequestNames"] = names
		svc["requestPublicationAudit"] = map[string]any{"documented": len(op.Input), "published": len(publishedRequestFields(svc)), "technical": len(fields), "restored": restored}
	}
}
func sourcePublicationKey(method, path string) string {
	if method == "" || path == "" {
		return ""
	}
	return strings.ToUpper(method) + " " + normalizedDocEndpoint(canonicalDocumentRoute(path))
}
func publishedSourceField(f sourceField) map[string]any {
	return map[string]any{"dataType": apiDocFieldType(f.Type), "sourceType": f.Type, "description": f.Description,
		"defaultValue": f.Default, "requiredKnown": f.RequiredKnown, "required": f.Required, "validation": f.Validation, "location": f.Location}
}
func publishedRequestMatch(fields []any, name string) int {
	folded := strings.ToLower(name)
	leaf := -1
	for i, raw := range fields {
		field := anyMap(raw)
		full := strings.ToLower(pstr(field, "technicalName"))
		if full == folded {
			return i
		}
		if strings.HasSuffix(full, "."+folded) {
			if leaf >= 0 {
				leaf = -2
			} else if leaf == -1 {
				leaf = i
			}
		}
	}
	if leaf < 0 {
		return -1
	}
	return leaf
}
func publishedRequestFields(svc map[string]any) []any {
	fields := asSlice(svc["requestFields"])
	names, scoped := svc["publishedRequestNames"]
	if !scoped {
		return fields
	}
	used := make(map[int]bool)
	out := make([]any, 0, len(stringSlice(names)))
	for _, name := range stringSlice(names) {
		if i := publishedRequestMatch(fields, name); i >= 0 && !used[i] {
			used[i] = true
			out = append(out, fields[i])
		}
	}
	for i, raw := range fields {
		f := anyMap(raw)
		if !used[i] && (asBool(f["assistantDocumentEdit"]) || pstr(f, "sourceValidationStatus") == "USER_CONFIRMED_API_DOC") {
			out = append(out, raw)
		}
	}
	return out
}

var configWordBoundary = regexp.MustCompile(`\s+`)

func normalizeConfigKey(key string) string {
	return configWordBoundary.ReplaceAllString(sourceClean(key), "")
}
func containsTechnicalToken(text, token string) bool {
	if token == "" {
		return false
	}
	pattern := `(?i)(^|[^A-Z0-9_])` + regexp.QuoteMeta(token) + `($|[^A-Z0-9_])`
	return regexp.MustCompile(pattern).MatchString(text)
}

// A field owns a configuration only when the source table names the field,
// the field gives the configuration key, or it repeats the config's label.
func bindDocumentConfigs(a map[string]any) {
	for _, raw := range asSlice(a["services"]) {
		svc := anyMap(raw)
		ref := pstr(svc, "serviceId")
		title := strings.TrimPrefix(sourceClean(pstr(svc, "businessName")), "سرویس ")
		for _, fRaw := range publishedRequestFields(svc) {
			f := anyMap(fRaw)
			delete(f, "documentConfigRefs")
			doc, table := anyMap(f["documentContract"]), anyMap(f["sourceTableEvidence"])
			source := sourceClean(pstr(doc, "description") + " " + pstr(doc, "validation") + " " + pstr(table, "description") + " " + pstr(table, "validation"))
			if source == "" && len(doc) == 0 && len(table) == 0 {
				continue
			}
			name := pstr(f, "technicalName")
			label := strings.TrimSpace(pstr(f, "businessLabel"))
			var refs []any
			for _, cfgRaw := range asSlice(a["configs"]) {
				cfg := anyMap(cfgRaw)
				key := normalizeConfigKey(pstr(cfg, "name"))
				if key == "" || pstr(cfg, "source") != "DOCX_TABLE" {
					continue
				}
				description := sourceClean(pstr(cfg, "description"))
				condition := sourceClean(pstr(cfg, "condition"))
				labelMatch := len([]rune(description)) >= 9 && strings.Contains(source, description)
				direct := containsTechnicalToken(source, key) || containsTechnicalToken(condition, name)
				// For a business-specific condition, a matching field label plus the
				// named operation in the condition ties the definition to this field.
				serviceMatch := len([]rune(title)) >= 12 && (strings.Contains(condition, title) || strings.Contains(condition, strings.TrimSuffix(title, " اعتباری")))
				businessLabelMatch := len([]rune(label)) >= 5 && strings.Contains(condition, label) && (serviceMatch || strings.Contains(source, label))
				if !direct && !labelMatch && !businessLabelMatch {
					continue
				}
				refs = append(refs, map[string]any{"name": key, "description": description, "condition": condition, "serviceRef": ref})
			}
			if len(refs) > 0 {
				f["documentConfigRefs"] = refs
			}
		}
	}
}
func fieldConfigDescription(f map[string]any) []string {
	var lines []string
	for _, raw := range asSlice(f["documentConfigRefs"]) {
		c := anyMap(raw)
		line := fmt.Sprintf("کانفیگ %s", pstr(c, "name"))
		if condition := pstr(c, "condition"); condition != "" {
			line += " — " + condition
		}
		lines = append(lines, line)
	}
	return lines
}

func documentedEnumName(name string) string {
	parts := strings.SplitN(name, ".", 2)
	if len(parts) == 2 && (strings.EqualFold(parts[0], "Enums") || strings.EqualFold(parts[0], "Enum")) {
		name = parts[1]
	}
	return "Enums." + normalizeConfigKey(name)
}

var confluenceTableTag = regexp.MustCompile(`<(table|th|td|h1|h2)(\s[^<>]*)?>`)

func inlineConfluenceDocument(raw string) string {
	return confluenceTableTag.ReplaceAllStringFunc(raw, func(tag string) string {
		parts := confluenceTableTag.FindStringSubmatch(tag)
		if strings.Contains(parts[2], `style="`) {
			return tag
		}
		var css string
		switch parts[1] {
		case "table":
			css = "width:100%;border-collapse:collapse;table-layout:fixed;margin:8px 0 20px;direction:rtl"
		case "th":
			css = "background-color:#006839;color:#FFFFFF;font-weight:700;border:1px solid #D6E4DC;padding:8px;text-align:center;vertical-align:middle"
		case "td":
			css = "border:1px solid #D6E4DC;padding:8px;text-align:center;vertical-align:middle;overflow-wrap:anywhere;white-space:pre-line"
		case "h1":
			css = "color:#006839;text-align:right"
		case "h2":
			css = "color:#006839;text-align:right;border-bottom:1px solid #F0851F"
		}
		return strings.TrimSuffix(tag, ">") + ` style="` + css + `">`
	})
}

func addArchiveFile(z *zip.Writer, name, path string) error {
	in, err := os.Open(path)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := z.Create(name)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	return err
}

func publishedEnumValue(v map[string]any) string {
	if code := pstr(v, "code"); docxEnumCode.MatchString(code) {
		return code
	}
	return pstr(v, "value")
}

func styleConfluenceService(raw string, links swaggerTargets, styles ...string) string {
	raw = linkReportEndpoints(raw, links)
	css := strings.ReplaceAll(embeddedReportFont(), "html,body,body *,pre,code,kbd,input,select,textarea,button", ".paa-confluence-doc,.paa-confluence-doc *")
	if len(styles) > 0 && styles[0] == "system" {
		css += `
		.paa-system-service{color-scheme:dark;background:#071221}
		.paa-system-service body,.paa-system-service .paa-confluence-doc{background:#071221!important;color:#e1eef9!important}
		.paa-system-service .paa-confluence-doc :is(h1,h2,h3,a){color:#83ecf5!important}
		.paa-system-service .paa-confluence-doc :is(h2,.topline){border-color:#36cfe7!important}
		.paa-system-service .paa-confluence-doc th{background:#153552!important;color:#e1eef9!important}
		.paa-system-service .paa-confluence-doc :is(td,th){border-color:#2b455f!important}
		.paa-system-service .paa-confluence-doc :is(tbody tr:nth-child(even),pre){background:#11243e!important}
		@media print{.paa-system-service .paa-confluence-doc{print-color-adjust:exact;-webkit-print-color-adjust:exact}}
		`
		raw = strings.Replace(raw, "<html ", `<html class="paa-system-service" `, 1)
		if !strings.Contains(raw, `class="paa-system-service"`) {
			raw = strings.Replace(raw, "<html>", `<html class="paa-system-service">`, 1)
		}
	}
	return strings.Replace(raw, "</head>", "<style>"+css+"</style></head>", 1)
}

func sourceSwaggerEnum(field, schema, parameter map[string]any) {
	values := asSlice(schema["enum"])
	if len(values) == 0 {
		values = asSlice(parameter["enum"])
	}
	if len(values) == 0 {
		return
	}
	field["enumValues"] = values
	ref := pstr(parameter, "$ref")
	if strings.HasPrefix(ref, "#/components/schemas/") || strings.HasPrefix(ref, "#/definitions/") {
		token := ref[strings.LastIndexByte(ref, '/')+1:]
		name := strings.ReplaceAll(strings.ReplaceAll(token, "~1", "/"), "~0", "~")
		if sourceFieldNameRE.MatchString(name) {
			anyMap(field["effectiveContract"])["enumName"] = name
		}
	}
}

func mergeSwaggerDocumentEnums(a map[string]any) {
	enums := asSlice(a["enums"])
	byName := map[string]map[string]any{}
	for _, raw := range enums {
		e := anyMap(raw)
		byName[strings.ToLower(pstr(e, "name"))] = e
	}
	for _, raw := range asSlice(a["services"]) {
		svc := anyMap(raw)
		if pstr(svc, "serviceId") == "" {
			continue
		}
		for _, fields := range [][]any{publishedRequestFields(svc), asSlice(svc["responseFields"])} {
			for _, row := range fields {
				f := anyMap(row)
				name := pstr(anyMap(f["effectiveContract"]), "enumName")
				values := asSlice(f["enumValues"])
				if name == "" || len(values) == 0 {
					continue
				}
				e := byName[strings.ToLower(name)]
				if e == nil {
					items := make([]any, 0, len(values))
					for _, v := range values {
						items = append(items, map[string]any{"value": fmt.Sprint(v)})
					}
					e = map[string]any{"name": name, "source": "SWAGGER", "values": items}
					byName[strings.ToLower(name)] = e
					enums = append(enums, e)
				}
				refs := stringSlice(e["fieldRefs"])
				ref := pstr(svc, "serviceId") + "." + pstr(f, "technicalName")
				if !containsRef(refs, ref) {
					e["fieldRefs"] = append(refs, ref)
				}
			}
		}
	}
	if len(enums) > 0 {
		a["enums"] = enums
	}
}

func serviceRefIsKnown(a map[string]any, ref string) bool {
	for _, raw := range asSlice(a["services"]) {
		if ref == pstr(anyMap(raw), "serviceId") {
			return true
		}
	}
	return false
}
