package main

import (
	"encoding/json"
	"maps"
	"net/url"
	"slices"
	"strings"
)

type swaggerFieldCoverage struct {
	requestMedia    map[string]bool
	unknown         map[string]bool
	alternatives    map[string]bool
	branches        map[string]bool
	bounded         bool
	unknownScenario bool
}

func newSwaggerFieldCoverage() *swaggerFieldCoverage {
	return &swaggerFieldCoverage{requestMedia: map[string]bool{}, unknown: map[string]bool{}, alternatives: map[string]bool{}, branches: map[string]bool{}}
}

func (other *swaggerFieldCoverage) canCompare(field string, current *swaggerFieldCoverage, missing bool) bool {
	if missing && other.bounded {
		return false
	}
	for end := len(field); end > 0; end = strings.LastIndexAny(field[:end], "./[") {
		scope := field[:end]
		if (current.branches[scope] && !other.branches[scope]) || (current.requestMedia[scope] && !other.requestMedia[scope]) {
			return false
		}
		if (missing && other.unknown[scope]) || ((missing || end == len(field)) && other.alternatives[scope] && !current.alternatives[scope]) {
			return false
		}
	}
	return true
}

func swaggerLocalReference(doc map[string]any, ref string) map[string]any {
	if !strings.HasPrefix(ref, "#/") {
		return nil
	}
	pointer, err := url.PathUnescape(ref[2:])
	if err != nil {
		return nil
	}
	value := doc
	for _, part := range strings.Split(pointer, "/") {
		part = strings.ReplaceAll(strings.ReplaceAll(part, "~1", "/"), "~0", "~")
		value, _ = value[part].(map[string]any)
		if value == nil {
			return nil
		}
	}
	return value
}

func swaggerResolveObject(doc map[string]any, raw any) map[string]any {
	value := anyMap(raw)
	for depth := 0; depth < 16; depth++ {
		ref := pstr(value, "$ref")
		if ref == "" {
			return value
		}
		value = swaggerLocalReference(doc, ref)
	}
	return nil
}

func swaggerOperationParameters(doc map[string]any, inherited, direct any) ([]any, bool) {
	parameters := map[string]any{}
	complete := true
	for _, level := range []any{inherited, direct} {
		for _, raw := range asSlice(level) {
			p := swaggerResolveObject(doc, raw)
			location, name := pstr(p, "in"), pstr(p, "name")
			switch location {
			case "path", "query", "cookie", "header":
			default:
				complete = false
				continue
			}
			if name == "" {
				complete = false
				continue
			}
			if location == "header" {
				name = strings.ToLower(name)
			}
			parameters[location+"/"+name] = p
		}
	}
	result := make([]any, 0, len(parameters))
	for _, key := range slices.Sorted(maps.Keys(parameters)) {
		result = append(result, parameters[key])
	}
	return result, complete
}

// Identify alternatives by discriminator, reference or explicitly declared title.
func swaggerScenarioID(doc, discriminator map[string]any, raw any) string {
	node := anyMap(raw)
	if ref := pstr(node, "$ref"); ref != "" {
		mapping := anyMap(discriminator["mapping"])
		match := ""
		for name := range mapping {
			if pstr(mapping, name) == ref && (match == "" || name < match) {
				match = name
			}
		}
		if match != "" {
			return match
		}
	}
	schema := swaggerResolveObject(doc, node)
	property := pstr(discriminator, "propertyName")
	if property != "" {
		value := swaggerResolveObject(doc, anyMap(schema["properties"])[property])
		if name := pstr(value, "const"); name != "" {
			return name
		}
		if enum := asSlice(value["enum"]); len(enum) == 1 {
			if name, ok := enum[0].(string); ok {
				return name
			}
		}
	}
	if ref := pstr(node, "$ref"); ref != "" {
		return ref
	}
	return pstr(schema, "title")
}

func swaggerQueryEncoding(pm map[string]any) (schema any, metadata map[string]any) {
	if content := anyMap(pm["content"]); len(content) == 1 {
		for media, declaration := range content {
			return anyMap(declaration)["schema"], map[string]any{"queryMediaType": media}
		}
	}
	style := pstr(pm, "style")
	if style == "" {
		style = "form"
	}
	explode, explicit := pm["explode"].(bool)
	if !explicit {
		explode = style == "form"
	}
	return pm["schema"], map[string]any{"queryStyle": style, "queryExplode": explode, "queryAllowReserved": pm["allowReserved"] == true}
}

func swaggerChangedQueryEncoding(before, after string) bool {
	var x, y map[string]any
	if json.Unmarshal([]byte(before), &x) != nil || json.Unmarshal([]byte(after), &y) != nil {
		return false
	}
	structured := func(schema map[string]any) bool {
		return schema["type"] == "object" || schema["type"] == "array"
	}
	if structured(x) != structured(y) {
		return true
	}
	for _, key := range []string{"queryStyle", "queryExplode", "queryMediaType", "queryAllowReserved"} {
		if x[key] != y[key] {
			return true
		}
	}
	return false
}

func swaggerRequestFieldCandidates(fields map[string]string) map[string][]string {
	candidates := map[string][]string{}
	for field := range fields {
		parts := strings.Split(field, "/")
		if len(parts) == 3 && parts[0] == "request" && parts[1] != "body" && !strings.ContainsAny(parts[2], ".[") {
			candidates[parts[2]] = append(candidates[parts[2]], field)
		}
		if len(parts) == 4 && strings.HasPrefix(field, "request/body/application/json.") {
			name := strings.TrimPrefix(field, "request/body/application/json.")
			if !strings.ContainsAny(name, ".[") {
				candidates[name] = append(candidates[name], field)
			}
		}
	}
	return candidates
}

func swaggerCanMoveParameter(before, after string) bool {
	var x, y map[string]any
	if json.Unmarshal([]byte(before), &x) != nil || json.Unmarshal([]byte(after), &y) != nil {
		return false
	}
	switch x["type"] {
	case "string", "integer", "number", "boolean":
	default:
		return false
	}
	// A location change can also change requiredness. Other constraints
	// must agree before treating the two declarations as the same field.
	for _, key := range []string{"required", "queryStyle", "queryExplode", "queryMediaType", "queryAllowReserved"} {
		delete(x, key)
		delete(y, key)
	}
	b, _ := json.Marshal(x)
	a, _ := json.Marshal(y)
	return string(b) == string(a)
}

func swaggerRequestLocation(field string) string {
	switch strings.SplitN(field, "/", 3)[1] {
	case "query":
		return "پارامتر Query String"
	case "path":
		return "پارامتر مسیر"
	case "header":
		return "هدر درخواست"
	case "cookie":
		return "کوکی"
	default:
		return "بدنهٔ درخواست"
	}
}

func swaggerHasSchemaEvidence(schema map[string]any) bool {
	for _, key := range []string{"type", "properties", "items", "additionalProperties", "allOf", "oneOf", "anyOf", "enum", "const"} {
		if schema[key] != nil {
			return true
		}
	}
	return false
}

func swaggerEmptyRequestObject(schema map[string]any) bool {
	object := pstr(schema, "type") == "object" || schema["properties"] != nil
	return object && len(anyMap(schema["properties"])) == 0 &&
		schema["additionalProperties"] == nil && schema["allOf"] == nil && schema["oneOf"] == nil &&
		schema["anyOf"] == nil && schema["enum"] == nil && schema["const"] == nil
}

func diffSwaggerOperation(before, after map[string]any, operation string, old, next map[string]any) ([]SwaggerMonitorFieldChange, bool) {
	oldCoverage, newCoverage := newSwaggerFieldCoverage(), newSwaggerFieldCoverage()
	oldTitles, newTitles := map[string]string{}, map[string]string{}
	oldFields := flattenSwaggerFieldsBounded(before, old, oldCoverage, oldTitles)
	newFields := flattenSwaggerFieldsBounded(after, next, newCoverage, newTitles)

	method, _, _ := strings.Cut(operation, " ")
	bodyRelevant := old["requestBody"] != nil || next["requestBody"] != nil || method == "POST" || method == "PUT" || method == "PATCH"
	incomplete := oldCoverage.incomplete(bodyRelevant) || newCoverage.incomplete(bodyRelevant) || !maps.Equal(oldCoverage.branches, newCoverage.branches) || !maps.Equal(oldCoverage.requestMedia, newCoverage.requestMedia)

	fields := make(map[string]bool, len(oldFields)+len(newFields))
	for field := range oldFields {
		fields[field] = true
	}
	for field := range newFields {
		fields[field] = true
	}
	var changes []SwaggerMonitorFieldChange
	// Match moves only when the name identifies one compatible declaration on
	// each side. The same name in different locations can represent distinct data.
	oldCandidates, newCandidates := swaggerRequestFieldCandidates(oldFields), swaggerRequestFieldCandidates(newFields)
	for _, name := range slices.Sorted(maps.Keys(oldCandidates)) {
		from, to := oldCandidates[name], newCandidates[name]
		if len(from) != 1 || len(to) != 1 || from[0] == to[0] {
			continue
		}
		x, y := from[0], to[0]
		if !newCoverage.canCompare(x, oldCoverage, true) || !oldCoverage.canCompare(y, newCoverage, true) ||
			!swaggerCanMoveParameter(oldFields[x], newFields[y]) {
			continue
		}
		changes = append(changes, SwaggerMonitorFieldChange{
			Operation: operation, Kind: "PARAMETER_LOCATION_CHANGED", Breaking: true, Location: "request",
			Field: y, FieldName: name, FieldTitleFa: newTitles[y],
			Before: swaggerRequestLocation(x), After: swaggerRequestLocation(y),
		})
		delete(fields, x)
		delete(fields, y)
	}
	for _, field := range slices.Sorted(maps.Keys(fields)) {
		x, oldOK := oldFields[field]
		y, newOK := newFields[field]
		if (x == y && oldOK == newOK) || !oldCoverage.canCompare(field, newCoverage, !oldOK) ||
			!newCoverage.canCompare(field, oldCoverage, !newOK) {
			continue
		}
		title := newTitles[field]
		if title == "" {
			title = oldTitles[field]
		}
		location, _, _ := strings.Cut(field, "/")
		change := SwaggerMonitorFieldChange{
			Operation: operation, Field: field, FieldName: swaggerFieldName(field),
			FieldTitleFa: title, Before: x, After: y, Location: location,
		}
		switch {
		case !oldOK:
			change.Kind = "FIELD_ADDED"
			change.Breaking = location == "request" && strings.Contains(y, `"required":true`)
		case !newOK:
			change.Kind = "FIELD_REMOVED"
			change.Breaking = location == "response" || strings.HasPrefix(field, "request/path/")
		case strings.HasPrefix(field, "request/query/") && swaggerChangedQueryEncoding(x, y):
			change.Kind = "QUERY_SERIALIZATION_CHANGED"
			change.Breaking = true
		default:
			change.Kind = "FIELD_CHANGED"
			change.Breaking = true
		}
		changes = append(changes, change)
	}
	return changes, incomplete
}

func (c *swaggerFieldCoverage) incomplete(bodyRelevant bool) bool {
	return c.bounded || c.unknownScenario || len(c.unknown) > 1 ||
		(len(c.unknown) == 1 && (bodyRelevant || !c.unknown["request/body"]))
}
