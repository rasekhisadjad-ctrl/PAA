package main

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// Quoted examples can contain punctuation and non-Persian data verbatim.
var fieldNoteTokens = regexp.MustCompile("`[^`\\r\\n]*`|\"[^\"\\r\\n]*\"|«[^»\\r\\n]*»|[؛\\r\\n]+")
var foreignSwaggerPhrase = regexp.MustCompile(`(?i)(?:契约|契約)[\t ]+Swagger\b`)
var strayHan = regexp.MustCompile(`\p{Han}+`)
var repeatedFieldNotePrefix = regexp.MustCompile(`^(شرط|اعتبارسنجی):\s*(شرط|اعتبارسنجی):\s*`)

func fieldNoteLines(text string) []string {
	persian := isPersianText(text)
	var lines []string
	var line strings.Builder
	seen := map[string]bool{}
	previousNoValidation := false
	writeProse := func(prose string) {
		if persian {
			prose = foreignSwaggerPhrase.ReplaceAllString(prose, "سوئگر")
			prose = strings.NewReplacer("契约", "قرارداد", "契約", "قرارداد").Replace(prose)
			prose = strayHan.ReplaceAllString(prose, "«عبارت نیازمند بازبینی»")
		}
		line.WriteString(prose)
	}
	finishLine := func() {
		note := strings.TrimSpace(line.String())
		// Prefer the most specific label when two producers add a label.
		for repeatedFieldNotePrefix.MatchString(note) {
			note = repeatedFieldNotePrefix.ReplaceAllString(note, "${2}: ")
		}
		key := fieldNotePlaceholderKey(note)
		noValidation := key == "بدون اعتبارسنجی" || key == "بدون اعتبار سنجی" || key == "فاقد اعتبارسنجی" || key == "فاقد اعتبار سنجی"
		bodyFiller := previousNoValidation && key == "مقدار بدنه اثر ندارد"
		if note != "" {
			previousNoValidation = noValidation
		}
		if note != "" && !seen[note] && !noValidation && !bodyFiller {
			lines = append(lines, note)
			seen[note] = true
		}
		line.Reset()
	}
	start := 0
	for _, span := range fieldNoteTokens.FindAllStringIndex(text, -1) {
		writeProse(text[start:span[0]])
		token := text[span[0]:span[1]]
		first, _ := utf8.DecodeRuneInString(token)
		switch first {
		case '`', '"', '«':
			line.WriteString(token)
		default:
			finishLine()
		}
		start = span[1]
	}
	writeProse(text[start:])
	finishLine()
	return lines
}

var fieldNotePersian = strings.NewReplacer("ي", "ی", "ك", "ک", "‌", " ")

func fieldNotePlaceholderKey(note string) string {
	note = strings.Join(strings.Fields(fieldNotePersian.Replace(note)), " ")
	if label, value, ok := strings.Cut(note, ":"); ok {
		switch strings.TrimSpace(label) {
		case "اعتبارسنجی", "اعتبار سنجی", "توضیح فیلد", "شرط":
			note = strings.TrimSpace(value)
		}
	}
	return strings.TrimRight(note, ".؛،; ")
}

func htmlFieldNote(content string) string {
	return `<div class="field-rule-line" dir="rtl" style="display:list-item;list-style:disc inside;text-align:right;line-height:1.55;margin:.12em 0;overflow-wrap:anywhere">` + content + `</div>`
}

// Older rules can lack serviceRefs. A name shared with another service cannot
// identify the owner of such a rule, so it remains in the analysis evidence.
func fieldNoteSharedName(analysis map[string]any, serviceID, name string) bool {
	if serviceID == "" {
		return false
	}
	for _, raw := range asSlice(analysis["services"]) {
		service := anyMap(raw)
		if pstr(service, "serviceId") == serviceID {
			continue
		}
		for _, direction := range []string{"requestFields", "responseFields"} {
			for _, entry := range asSlice(service[direction]) {
				if strings.EqualFold(pstr(anyMap(entry), "technicalName"), name) {
					return true
				}
			}
		}
	}
	return false
}
