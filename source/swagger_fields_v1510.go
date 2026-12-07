package main

import (
	"sort"
	"strings"
)

// No unbounded recursive DTO expansion: cyclic schemas, deeply nested graphs,
// and huge catalogs must not cause stack overflows or runaway memory usage.
const maxSchemaDepth = 5
const maxFlattenedFields = 900

func flattenSchemaFieldsComplete(schema, root map[string]any, loc string, _ bool) []map[string]any {
	out := make([]map[string]any, 0, 32)
	var walk func(m map[string]any, prefix string, depth int, conditional bool, stack map[string]bool)
	walk = func(m map[string]any, prefix string, depth int, conditional bool, stack map[string]bool) {
		if depth > maxSchemaDepth || len(out) >= maxFlattenedFields || len(m) == 0 {
			return
		}
		ref := asString(m["$ref"])
		if ref != "" {
			if stack[ref] {
				return
			}
			ns := make(map[string]bool, len(stack)+1)
			for k, v := range stack {
				ns[k] = v
			}
			ns[ref] = true
			stack = ns
		}
		actual := derefMap(m, root)
		// Compose allOf by analyzing every declared component, leaving the fields
		// individually evidenced instead of picking only the first member.
		for _, piece := range asSlice(actual["allOf"]) {
			walk(anyMap(piece), prefix, depth, conditional, stack)
		}
		typ := asString(actual["type"])
		if typ == "array" {
			items := anyMap(actual["items"])
			if len(items) > 0 {
				walk(items, prefix, depth+1, true, stack)
			}
			return
		}
		props := anyMap(actual["properties"])
		required := map[string]bool{}
		for _, x := range asSlice(actual["required"]) {
			required[asString(x)] = true
		}
		keys := make([]string, 0, len(props))
		for k := range props {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, name := range keys {
			if len(out) >= maxFlattenedFields {
				break
			}
			raw := anyMap(props[name])
			fm := derefMap(raw, root)
			dtype := pstr(fm, "type")
			if dtype == "" {
				if raw["$ref"] != nil || len(anyMap(fm["properties"])) > 0 {
					dtype = "object"
				}
			}
			if dtype == "" && fm["items"] != nil {
				dtype = "array"
			}
			path := name
			if prefix != "" {
				path = prefix + "." + name
			}
			contract := map[string]any{"dataType": dtype, "format": pstr(fm, "format"), "required": required[name]}
			if conditional {
				contract["conditionallyRequired"] = required[name]
				contract["required"] = false
			}
			field := map[string]any{"technicalName": path, "path": path, "effectiveContract": contract, "evidenceSource": "SWAGGER"}
			if label := firstScopeValue(swaggerPersianLabel(raw), swaggerPersianLabel(fm)); label != "" {
				field["swaggerPersianName"] = label
			}
			if desc := pstr(fm, "description", "title"); desc != "" {
				field["description"] = desc
			}
			sourceSwaggerEnum(field, fm, raw)
			if loc != "" {
				field["requestBehavior"] = map[string]any{"send": true, "parameterLocation": loc}
			}
			out = append(out, field)
			// Inner object shapes are surfaced in additional dot-path rows. Presence
			// of an optional outer container never makes nested members mandatory.
			if depth < maxSchemaDepth {
				inner := fm
				if dtype == "array" {
					inner = anyMap(fm["items"])
					if len(inner) > 0 {
						walk(inner, path+"[]", depth+1, true, stack)
					}
				} else if dtype == "object" || inner["properties"] != nil || inner["allOf"] != nil {
					walk(raw, path, depth+1, true, stack)
				}
			}
		}
		// oneOf/anyOf are alternative shapes, never globally required across
		// variants. Flag their fields as conditionally present.
		for _, key := range []string{"oneOf", "anyOf"} {
			for _, piece := range asSlice(actual[key]) {
				walk(anyMap(piece), prefix, depth+1, true, stack)
			}
		}
	}
	walk(schema, "", 0, false, map[string]bool{})
	dedup := make([]map[string]any, 0, len(out))
	seen := map[string]bool{}
	for _, item := range out {
		name := pstr(item, "technicalName")
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		if strings.HasPrefix(name, ".") {
			continue
		}
		dedup = append(dedup, item)
	}
	return dedup
}
