package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"slices"
)

func monitorComparableSwagger(doc map[string]any) map[string]any {
	if pstr(doc, "swagger") != "2.0" {
		return doc
	}
	// Normalization operates on its own copy; the originals are persisted and
	// hashed as source evidence and can be used by other teams in this fetch.
	data, _ := json.Marshal(doc)
	var normalized map[string]any
	_ = json.Unmarshal(data, &normalized)
	normalizeCompareSwagger2(normalized)
	return normalized
}

func diffMonitoredSwagger(before, after map[string]any) ([]SwaggerMonitorFieldChange, bool) {
	if before == nil || reflect.DeepEqual(before, after) {
		return nil, false
	}
	left, right := monitorComparableSwagger(before), monitorComparableSwagger(after)
	var limited bool
	rows := diffSwaggerDocuments(left, right, &limited)
	if len(rows) > 0 {
		return rows, limited
	}

	oldOps, newOps := swaggerOperationMap(left), swaggerOperationMap(right)
	for _, key := range slices.Sorted(maps.Keys(oldOps)) {
		old, next := oldOps[key], newOps[key]
		if !reflect.DeepEqual(old, next) {
			rows = append(rows, swaggerDefinitionChange(key, "operation", old, next))
		}
	}
	if len(rows) > 0 {
		return rows, limited
	}
	for _, section := range []string{"basePath", "host", "schemes", "servers", "security", "securityDefinitions", "components", "definitions", "responses", "parameters", "paths", "info", "tags", "externalDocs"} {
		if !reflect.DeepEqual(before[section], after[section]) {
			rows = append(rows, swaggerDefinitionChange("Swagger", section, before[section], after[section]))
		}
	}
	// The fingerprints attest to a source difference. They never imply a specific
	// field change when the schema doesn't provide enough evidence.
	return rows, limited && len(rows) > 0
}

func swaggerDefinitionChange(operation, section string, before, after any) SwaggerMonitorFieldChange {
	fingerprint := func(v any) string {
		b, _ := json.Marshal(v)
		return fmt.Sprintf("SHA-256 %x", sha256.Sum256(b))
	}
	return SwaggerMonitorFieldChange{Operation: operation, Kind: "SOURCE_DEFINITION_CHANGED", Field: section, FieldName: section, Before: fingerprint(before), After: fingerprint(after)}
}
