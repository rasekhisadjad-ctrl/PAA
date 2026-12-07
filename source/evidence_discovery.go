package main

import (
	"strings"
	"unicode"
)

// discoverServicesByEvidence recovers only exact, identifiable Swagger references
// from an API document. It does not infer unrelated endpoints from a team-wide spec.
func discoverServicesByEvidence(doc string, snap SwaggerSnapshot) []Endpoint {
	normalized := strings.ToLower(strings.Join(strings.Fields(doc), " "))
	compact := strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, doc)
	seen := map[string]bool{}
	var found []Endpoint
	for _, ep := range snap.Endpoints {
		path := strings.ToLower(strings.TrimSpace(ep.Path))
		op := strings.ToLower(strings.TrimSpace(ep.OperationID))
		operationKey := strings.Map(func(r rune) rune {
			if unicode.IsLetter(r) || unicode.IsNumber(r) {
				return unicode.ToLower(r)
			}
			return -1
		}, op)
		pathKey := strings.Map(func(r rune) rune {
			if unicode.IsLetter(r) || unicode.IsNumber(r) {
				return unicode.ToLower(r)
			}
			return -1
		}, path)
		matched := (len(path) > 5 && strings.Contains(normalized, path)) || (len(pathKey) >= 15 && strings.Contains(compact, pathKey)) || (len(operationKey) >= 9 && strings.Contains(compact, operationKey))
		if !matched {
			continue
		}
		key := strings.ToUpper(ep.Method) + " " + normalizeEndpoint(ep.Path)
		if seen[key] {
			continue
		}
		seen[key] = true
		found = append(found, ep)
	}
	return found
}
