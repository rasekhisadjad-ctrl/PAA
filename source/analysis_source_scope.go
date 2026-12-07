package main

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

const swaggerTagPrefix = "swagger-tag:"
const swaggerUntaggedKey = "swagger-untagged:"

func swaggerSectionKey(key string) bool {
	return key == swaggerUntaggedKey || strings.HasPrefix(key, swaggerTagPrefix)
}

func swaggerOperationTitle(ep Endpoint) string {
	for _, value := range []string{ep.BusinessName, ep.OperationID, ep.Method + " " + ep.Path} {
		if value = strings.TrimSpace(value); value != "" {
			return value
		}
	}
	return ""
}

func swaggerScopeOperations(ops []Endpoint, key string) []Endpoint {
	var selected []Endpoint
	for _, ep := range ops {
		if isMetadataServicePath(ep.Path) {
			continue
		}
		match := key == serviceKey(ep.Method, ep.Path)
		switch {
		case key == swaggerUntaggedKey:
			match = len(ep.Tags) == 0
		case strings.HasPrefix(key, swaggerTagPrefix):
			for _, tag := range ep.Tags {
				if swaggerTagPrefix+tag == key {
					match = true
					break
				}
			}
		}
		if match {
			ep.BusinessName = swaggerOperationTitle(ep)
			selected = append(selected, ep)
		}
	}
	return selected
}

func swaggerScopePreview(snap SwaggerSnapshot) ([]map[string]any, []map[string]any) {
	services := make([]map[string]any, 0)
	sections := make([]map[string]any, 0)
	counts := map[string]int{}
	titles := map[string]string{}
	for _, ep := range snap.Endpoints {
		if isMetadataServicePath(ep.Path) {
			continue
		}
		groups := []string{}
		for _, tag := range ep.Tags {
			key := swaggerTagPrefix + tag
			titles[key] = tag
			groups = append(groups, key)
		}
		if len(groups) == 0 {
			titles[swaggerUntaggedKey] = "بدون دسته‌بندی"
			groups = append(groups, swaggerUntaggedKey)
		}
		seen := map[string]bool{}
		for _, key := range groups {
			if !seen[key] {
				counts[key]++
				seen[key] = true
			}
		}
		services = append(services, map[string]any{"key": serviceKey(ep.Method, ep.Path), "title": swaggerOperationTitle(ep), "method": ep.Method, "endpoint": ep.Path, "sections": groups})
	}
	for key, title := range titles {
		sections = append(sections, map[string]any{"key": key, "title": title, "count": counts[key]})
	}
	sort.Slice(sections, func(i, j int) bool { return pstr(sections[i], "key") < pstr(sections[j], "key") })
	return services, sections
}

func swaggerOnlyEvidence(ops []Endpoint) string {
	var result strings.Builder
	result.WriteString("Evidence is limited to the selected Swagger operations. Business behavior or UI not documented here is unverified.\n")
	for _, op := range ops {
		fmt.Fprintf(&result, "%s %s | %s | %s\n", op.Method, op.Path, op.BusinessName, op.Description)
	}
	return result.String()
}

func swaggerPersianLabel(field map[string]any) string {
	for _, key := range []string{"x-title-fa", "x-persian-name", "x-label-fa", "title", "description"} {
		value := strings.TrimSpace(asString(field[key]))
		if strings.ContainsFunc(value, func(r rune) bool { return unicode.In(r, unicode.Arabic) && unicode.IsLetter(r) }) {
			return value
		}
	}
	return ""
}

func firstScopeValue(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func analysisServiceFilename(services []any, seq int) string {
	stem := func(service map[string]any) string {
		contract := anyMap(service["effectiveContract"])
		name := firstScopeValue(pstr(contract, "operationId"), pstr(service, "businessName"), pstr(contract, "method")+" "+pstr(contract, "endpoint"))
		name = strings.Map(func(r rune) rune {
			if unicode.IsLetter(r) || unicode.IsNumber(r) || r == '-' || r == '_' {
				return r
			}
			return '-'
		}, name)
		name = strings.Trim(name, "-_")
		if name == "" {
			name = "service"
		}
		if chars := []rune(name); len(chars) > 70 {
			name = string(chars[:70])
		}
		switch strings.ToUpper(name) {
		case "CON", "PRN", "AUX", "NUL", "COM0", "COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9", "LPT0", "LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9":
			name = "api-" + name
		}
		return name
	}
	if seq < 1 || seq > len(services) {
		return "service"
	}
	// Reserve every real name first, then suffix duplicates without colliding
	// with an operation whose actual name already ends in the same number.
	used, reserved := map[string]bool{}, map[string]bool{}
	for _, raw := range services {
		reserved[strings.ToLower(stem(anyMap(raw)))] = true
	}
	for i, raw := range services {
		base := stem(anyMap(raw))
		name := base
		if used[strings.ToLower(name)] {
			for n := 2; ; n++ {
				name = fmt.Sprintf("%s-%d", base, n)
				key := strings.ToLower(name)
				if !reserved[key] && !used[key] {
					break
				}
			}
		}
		used[strings.ToLower(name)] = true
		if i+1 == seq {
			return name
		}
	}
	return "service"
}

func mergeSwaggerPathParameters(path, operation, root map[string]any) map[string]any {
	if len(asSlice(path["parameters"])) == 0 {
		return operation
	}
	fields := map[string]int{}
	var params []any
	for _, container := range []map[string]any{path, operation} {
		for _, value := range asSlice(container["parameters"]) {
			param := derefMap(anyMap(value), root)
			key := pstr(param, "in") + "\x00" + pstr(param, "name")
			if i, ok := fields[key]; ok {
				params[i] = param
			} else {
				fields[key] = len(params)
				params = append(params, param)
			}
		}
	}
	merged := make(map[string]any, len(operation)+1)
	for key, value := range operation {
		merged[key] = value
	}
	merged["parameters"] = params
	return merged
}

var explicitDocumentOperation = regexp.MustCompile(`(?im)^\s*(GET|POST|PUT|PATCH|DELETE|HEAD|OPTIONS)[ \t]+(/[^\s<>"']+)[ \t]*$`)

func detectScopedDocumentServices(text string) []Endpoint {
	if ops := detectDocServices(text); len(ops) > 0 {
		return ops
	}
	var ops []Endpoint
	seen := map[string]bool{}
	for _, m := range explicitDocumentOperation.FindAllStringSubmatch(text, -1) {
		path := cleanEndpoint(m[2])
		key := serviceKey(m[1], path)
		if path == "" || seen[key] || isMetadataServicePath(path) {
			continue
		}
		seen[key] = true
		ops = append(ops, Endpoint{Method: strings.ToUpper(m[1]), Path: path})
	}
	return ops
}

// The Swagger-only report describes the envelope and the immediate payload.
// For list responses, also show each direct item field. Deeper model shapes
// are retained in the pinned Swagger contract.
func projectSwaggerOnlyResponse(service map[string]any) {
	fields := asSlice(service["responseFields"])
	keep := map[string]bool{}
	for _, raw := range fields {
		field := anyMap(raw)
		name := pstr(field, "technicalName")
		path := name
		head, tail, hasChild := strings.Cut(name, ".")
		if hasChild && strings.EqualFold(head, "resultData") {
			path = tail
		}
		parts := strings.Split(path, ".")
		if len(parts) == 1 || (len(parts) == 2 && strings.HasSuffix(parts[0], "[]")) {
			keep[name] = true
		}
	}
	projected := make([]any, 0, len(keep))
	nested := map[string]bool{}
	for _, raw := range fields {
		name := pstr(anyMap(raw), "technicalName")
		if keep[name] {
			continue
		}
		for parent := name; strings.Contains(parent, "."); {
			parent = parent[:strings.LastIndex(parent, ".")]
			if key := strings.TrimSuffix(parent, "[]"); keep[key] {
				nested[key] = true
				break
			}
		}
	}
	for _, raw := range fields {
		field := anyMap(raw)
		name := pstr(field, "technicalName")
		if !keep[name] {
			continue
		}
		if nested[name] {
			copy := make(map[string]any, len(field)+1)
			for key, value := range field {
				copy[key] = value
			}
			copy["swaggerNestedShape"] = true
			field = copy
		}
		projected = append(projected, field)
	}
	service["swaggerOnlyResponse"] = true
	service["responseFields"] = projected
}
