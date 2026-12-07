package main

import (
	"fmt"
	"regexp"
	"strings"
)

func sourceOperationRegistry(ops []Endpoint) []any {
	out := make([]any, 0, len(ops))
	for _, ep := range ops {
		out = append(out, map[string]any{"method": ep.Method, "path": canonicalDocumentRoute(ep.Path), "title": ep.BusinessName})
	}
	return out
}
func modelServiceKey(service map[string]any) string {
	contract := anyMap(service["effectiveContract"])
	method := pstr(service, "sourceMethod")
	if method == "" {
		method = pstr(contract, "method")
	}
	path := pstr(service, "sourceEndpoint")
	if path == "" {
		path = pstr(contract, "endpoint")
	}
	return serviceKey(method, canonicalDocumentRoute(path))
}

var concreteOperationParam = regexp.MustCompile(`\{([A-Za-z][A-Za-z0-9_]*)\}`)

func canonicalizeServiceModel(a map[string]any, registry []Endpoint) bool {
	if len(registry) == 0 {
		return false
	}
	raw := asSlice(a["services"])
	if len(raw) == 0 {
		return false
	}
	byKey := map[string]map[string]any{}
	alias := map[string]string{}
	canonical := map[string]Endpoint{}
	for _, ep := range registry {
		k := serviceKey(ep.Method, ep.Path)
		canonical[k] = ep
	}
	for _, r := range raw {
		svc := anyMap(r)
		k := modelServiceKey(svc)
		if _, ok := canonical[k]; !ok {
			continue
		} // sample URLs are not independent operations
		old := byKey[k]
		if old == nil || (len(asSlice(svc["responseFields"]))+len(asSlice(svc["requestFields"])) > len(asSlice(old["responseFields"]))+len(asSlice(old["requestFields"]))) {
			if old != nil {
				alias[pstr(old, "serviceId")] = pstr(svc, "serviceId")
			}
			byKey[k] = svc
		} else {
			alias[pstr(svc, "serviceId")] = pstr(old, "serviceId")
		}
	}
	out := make([]any, 0, len(registry))
	seen := map[string]bool{}
	for _, ep := range registry {
		k := serviceKey(ep.Method, ep.Path)
		if seen[k] {
			continue
		}
		seen[k] = true
		svc := byKey[k]
		if svc == nil {
			continue
		} // never manufacture missing contracts
		if title := strings.TrimSpace(ep.BusinessName); title != "" && !asBool(svc["assistantTitleEdited"]) {
			svc["businessName"] = title
		}
		svc["sourceEndpoint"] = canonicalDocumentRoute(ep.Path)
		svc["sourceMethod"] = ep.Method
		out = append(out, svc)
	}
	// A reviewed documentation-only service has no authoritative source operation.
	for _, row := range raw {
		svc := anyMap(row)
		if _, matchesSource := canonical[modelServiceKey(svc)]; !matchesSource && asBool(svc["assistantDocumentEdit"]) {
			out = append(out, svc)
		}
	}
	changed := len(out) != len(raw)
	if !changed {
		for i := range out {
			if fmt.Sprint(anyMap(out[i])["serviceId"]) != fmt.Sprint(anyMap(raw[i])["serviceId"]) {
				changed = true
				break
			}
		}
	}
	a["services"] = out
	if sum := anyMap(a["analysisSummary"]); sum != nil {
		sum["servicesDetected"] = len(out)
	}
	if coverage := anyMap(a["serviceCoverage"]); len(coverage) > 0 {
		coverage["actual"] = len(out)
	}
	// Link duplicate IDs to their selected canonical ID; do not alter source evidence.
	if len(alias) > 0 {
		for _, key := range []string{"scenarios", "fieldMappings", "dependencies", "aggregateCandidates", "traceability"} {
			for _, item := range asSlice(a[key]) {
				rewriteServiceReferences(anyMap(item), alias, 0)
			}
		}
	}
	return changed
}
func rewriteServiceReferences(v any, alias map[string]string, depth int) {
	if depth > 9 {
		return
	}
	switch item := v.(type) {
	case map[string]any:
		for k, x := range item {
			if k == "serviceRef" || k == "serviceId" || k == "fromServiceRef" || k == "toServiceRef" {
				if old, ok := x.(string); ok {
					if newer := alias[old]; newer != "" {
						item[k] = newer
					}
				}
			} else {
				rewriteServiceReferences(x, alias, depth+1)
			}
		}
	case []any:
		for i, x := range item {
			if old, ok := x.(string); ok {
				if newer := alias[old]; newer != "" {
					item[i] = newer
				}
			} else {
				rewriteServiceReferences(x, alias, depth+1)
			}
		}
	}
}
func registryFromModel(a map[string]any) []Endpoint {
	var out []Endpoint
	for _, v := range asSlice(a["authoritativeSourceOperations"]) {
		m := anyMap(v)
		if pstr(m, "method") != "" && pstr(m, "path") != "" {
			out = append(out, Endpoint{Method: pstr(m, "method"), Path: pstr(m, "path"), BusinessName: pstr(m, "title")})
		}
	}
	return out
}
