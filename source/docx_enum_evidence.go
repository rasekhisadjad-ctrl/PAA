package main

import (
	"regexp"
	"strings"
)

var docxEnumHeading = regexp.MustCompile(`^([A-Z][A-Za-z0-9_]*)(?:\s*[—–-]\s*(?:از نوع\s+)?(?i:Flags))?$`)
var docxEnumCode = regexp.MustCompile(`^[+\-−]?[0-9۰-۹٠-٩]+$`)

const enumPresentationVersion = "2.0.40"

func mergeTitledDOCXEnums(enums []any, path string) []any {
	blocks, err := readDOCXBlocks(path)
	if err != nil {
		return enums
	}
	var name string
	var codes, values, descriptions int
	var active map[string]any
	for _, block := range blocks {
		if block.TableRow == 0 {
			active = nil
			name = ""
			if match := docxEnumHeading.FindStringSubmatch(block.Text); len(match) > 0 {
				name = match[1]
			}
			continue
		}
		row := block.Cells
		codesAt, valuesAt, descriptionsAt := -1, -1, -1
		for i, cell := range row {
			switch strings.ToLower(cell) {
			case "مقدار عددی", "numeric value":
				codesAt = i
			case "نام فنی", "technical name":
				valuesAt = i
			case "شرح", "توضیحات", "description":
				descriptionsAt = i
			}
		}
		if codesAt >= 0 && valuesAt >= 0 && descriptionsAt >= 0 {
			active = nil
			if name != "" {
				codes, values, descriptions = codesAt, valuesAt, descriptionsAt
				active = map[string]any{"name": name, "fieldRefs": []string{}, "values": []any{}, "source": "DOCX_TABLE", "note": "مقادیر مستندشده در جدول Enum منبع"}
			}
			name = ""
			continue
		}
		if active == nil || len(row) <= max(codes, values, descriptions) {
			continue
		}
		code, value := row[codes], row[values]
		if !docxEnumCode.MatchString(code) || !sourceFieldNameRE.MatchString(value) {
			active = nil
			continue
		}
		previous := asSlice(active["values"])
		duplicate := false
		for _, item := range previous {
			if pstr(anyMap(item), "code") == code && pstr(anyMap(item), "value") == value {
				duplicate = true
				break
			}
		}
		if duplicate {
			continue
		}
		if len(previous) == 0 {
			found := false
			for i, item := range enums {
				existing := anyMap(item)
				if strings.EqualFold(pstr(existing, "name"), pstr(active, "name")) {
					active["fieldRefs"] = existing["fieldRefs"]
					enums[i] = active
					found = true
					break
				}
			}
			if !found {
				enums = append(enums, active)
			}
		}
		active["values"] = append(previous, map[string]any{"value": value, "code": code, "description": row[descriptions]})
	}
	return enums
}

func linkDOCXEnumFields(a map[string]any) {
	for _, entry := range asSlice(a["enums"]) {
		enum := anyMap(entry)
		name := pstr(enum, "name")
		if name == "" {
			continue
		}
		marker := regexp.MustCompile(`(?i)(^|[^A-Za-z0-9_])` + regexp.QuoteMeta(name) + `($|[^A-Za-z0-9_])`)
		refs := stringSlice(enum["fieldRefs"])
		for _, sv := range asSlice(a["services"]) {
			service := anyMap(sv)
			for _, key := range []string{"requestFields", "responseFields"} {
				for _, item := range asSlice(service[key]) {
					field := anyMap(item)
					technical := pstr(field, "technicalName")
					src := anyMap(field["sourceTableEvidence"])
					if technical == "" || !marker.MatchString(pstr(src, "sourceType")+" "+pstr(src, "description")+" "+pstr(src, "validation")) {
						continue
					}
					if !containsRef(refs, technical) {
						refs = append(refs, technical)
					}
				}
			}
		}
		enum["fieldRefs"] = refs
	}
}
