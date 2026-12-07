package main

import (
	"fmt"
	"regexp"
	"strings"
)

var explicitRequiredNote = regexp.MustCompile("(?i)^([a-z][a-z0-9_.\\[\\]-]*) (?:is required|must be (?:provided|present|specified))(?: on every [A-Za-z0-9 /-]+ request)?[.!]?$")
var explicitBlankNote = regexp.MustCompile("(?i)^([a-z][a-z0-9_.\\[\\]-]*) must not be (?:empty|blank)[.!]?$")

func technicalReportPersian(a map[string]any) bool {
	if pstr(a, "documentLanguage") == "en" {
		return false
	}
	if hasDoc, ok := a["hasAPIDoc"].(bool); ok {
		return !hasDoc
	}
	return pstr(a, "sourceKind") == "SWAGGER" || pstr(a, "sourceKind") == "BACKEND_CODE"
}

func formalTechnicalNotes(a map[string]any, text string) string {
	if !technicalReportPersian(a) {
		return text
	}
	lines := fieldNoteLines(text)
	for i, line := range lines {
		label, value, ok := strings.Cut(line, ": ")
		if !ok {
			value = line
			label = ""
		}
		switch {
		case explicitRequiredNote.MatchString(value):
			value = explicitRequiredNote.ReplaceAllString(value, "ارسال فیلد «${1}» الزامی است.")
		case explicitBlankNote.MatchString(value):
			value = explicitBlankNote.ReplaceAllString(value, "فیلد «${1}» نباید خالی باشد.")
		}
		if label != "" {
			value = label + ": " + value
		}
		lines[i] = value
	}
	return strings.Join(lines, "\n")
}

func swaggerValidationNotes(a, f map[string]any) string {
	schema := anyMap(f["swaggerConstraints"])
	var notes []string
	english := pstr(a, "documentLanguage") == "en"
	for _, rule := range []struct{ key, fa, en string }{
		{"minLength", "حداقل طول: %s نویسه", "Minimum length: %s characters"},
		{"maxLength", "حداکثر طول: %s نویسه", "Maximum length: %s characters"},
		{"minimum", "حداقل مقدار: %s", "Minimum: %s"},
		{"maximum", "حداکثر مقدار: %s", "Maximum: %s"},
		{"minItems", "حداقل تعداد اقلام: %s", "Minimum items: %s"},
		{"maxItems", "حداکثر تعداد اقلام: %s", "Maximum items: %s"},
		{"pattern", "الگوی مجاز: «%s»", "Allowed pattern: `%s`"},
	} {
		if value := pstr(schema, rule.key); value != "" {
			format := rule.fa
			if english {
				format = rule.en
			}
			notes = append(notes, fmt.Sprintf(format, value))
		}
	}
	return strings.Join(notes, "\n")
}

func captureSwaggerConstraints(field, schema map[string]any) {
	constraints := map[string]any{}
	for _, name := range []string{"minLength", "maxLength", "minimum", "maximum", "minItems", "maxItems", "pattern"} {
		if schema[name] != nil {
			constraints[name] = schema[name]
		}
	}
	// The boundary value alone is not inclusive for an exclusive bound.
	if asBool(schema["exclusiveMinimum"]) {
		delete(constraints, "minimum")
	}
	if asBool(schema["exclusiveMaximum"]) {
		delete(constraints, "maximum")
	}
	if len(constraints) > 0 {
		field["swaggerConstraints"] = constraints
	}
}
