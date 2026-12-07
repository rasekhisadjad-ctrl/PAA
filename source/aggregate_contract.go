package main

import "strings"

// Resolve proposal references against the exact operations in the analysis.
// An unqualified reference is usable only when it identifies one field.
func resolveAggregateField(services map[string]map[string]any, side string, ref any) (string, map[string]any) {
	qualified := anyMap(ref)
	serviceRef := pstr(qualified, "serviceRef")
	path := aggregateFirstText(pstr(qualified, "path"), pstr(qualified, "fieldRef"), pstr(qualified, "technicalName"), asString(ref))
	if prefix, rest, ok := strings.Cut(path, "."); ok && services[prefix] != nil && (serviceRef == "" || serviceRef == prefix) {
		serviceRef, path = prefix, rest
	}
	path = strings.TrimSpace(path)
	if path == "" {
		return "", nil
	}
	var match map[string]any
	var owner string
	for id, service := range services {
		if serviceRef != "" && serviceRef != id {
			continue
		}
		for _, item := range asSlice(service[side]) {
			field := anyMap(item)
			if pstr(field, "technicalName") == "" {
				continue
			}
			if path == pstr(field, "technicalName") || path == pstr(field, "path") || path == pstr(field, "fieldId") {
				if match != nil {
					return "", nil
				}
				match, owner = field, id
			}
		}
	}
	return owner, match
}

func enrichAggregateCandidate(analysis, candidate map[string]any) {
	switch pstr(candidate, "status") {
	case "APPROVED", "REJECTED":
		return
	}
	services := map[string]map[string]any{}
	serviceRefs := stringSlice(candidate["serviceRefs"])
	for _, item := range asSlice(analysis["services"]) {
		service := anyMap(item)
		id := pstr(service, "serviceId")
		if id != "" && containsRef(serviceRefs, id) && pstr(service, "usageType") != "AGGREGATE" {
			services[id] = service
		}
	}
	var transfers []any
	internalInputs := map[string]bool{}
	for _, relation := range []struct{ collection, from, to string }{
		{"dependencies", "from", "to"}, {"fieldMappings", "source", "target"},
	} {
		for _, item := range asSlice(analysis[relation.collection]) {
			link := anyMap(item)
			status := strings.ToUpper(aggregateFirstText(pstr(link, "decision"), pstr(link, "status")))
			if (len(asSlice(link["evidence"])) == 0 && pstr(link, "evidence") == "") || status == "REJECT" || status == "REJECTED" {
				continue
			}
			fromRef, toRef := anyMap(link[relation.from]), anyMap(link[relation.to])
			if pstr(fromRef, "serviceRef") == "" || pstr(toRef, "serviceRef") == "" {
				continue
			}
			from, response := resolveAggregateField(services, "responseFields", fromRef)
			to, request := resolveAggregateField(services, "requestFields", toRef)
			if response == nil || request == nil || from == to {
				continue
			}
			key := aggregateFieldKey(to, request)
			if internalInputs[key] {
				continue
			}
			internalInputs[key] = true
			transfers = append(transfers, map[string]any{
				"fromService": from, "toService": to,
				"fromField": aggregateFieldPath(response), "toField": aggregateFieldPath(request),
				"purpose": aggregateFirstText(pstr(link, "purpose"), pstr(link, "result")),
			})
		}
	}
	candidate["dataTransfers"] = transfers
	if pstr(candidate, "documentedScenario") == "" {
		for _, item := range asSlice(analysis["scenarios"]) {
			scenario := anyMap(item)
			refs := stringSlice(scenario["serviceRefs"])
			if len(refs) != len(serviceRefs) || len(refs) < 2 || len(asSlice(scenario["evidence"])) == 0 {
				continue
			}
			matches := true
			for i, ref := range refs {
				if ref != serviceRefs[i] {
					matches = false
					break
				}
			}
			if matches {
				candidate["documentedScenario"] = pstr(scenario, "name")
				break
			}
		}
	}
	var unresolved []string
	for _, side := range []struct{ contract, refs, proposal, label string }{
		{"requestFields", "requestFieldRefs", "request", "ورودی"},
		{"responseFields", "responseFieldRefs", "response", "خروجی"},
	} {
		// Explicit analyst edits and previously materialized contracts take precedence.
		if !asBool(candidate[side.proposal+"ResolvedFromRefs"]) && len(aggregateFieldArray(candidate[side.proposal])) != 0 {
			continue
		}
		var fields []any
		seen := map[string]bool{}
		for _, ref := range asSlice(candidate[side.refs]) {
			owner, field := resolveAggregateField(services, side.contract, ref)
			if field == nil {
				r := anyMap(ref)
				name := aggregateFirstText(asString(ref), pstr(r, "path"), pstr(r, "fieldRef"), pstr(r, "technicalName"), "ارجاع ناقص")
				unresolved = append(unresolved, side.label+" «"+name+"»")
				continue
			}
			key := aggregateFieldKey(owner, field)
			if seen[key] || (side.proposal == "request" && internalInputs[key]) {
				continue
			}
			seen[key] = true
			copyField := make(map[string]any, len(field)+2)
			for k, v := range field {
				copyField[k] = v
			}
			copyField["aggregateSourceService"] = owner
			copyField["aggregateSourcePath"] = aggregateFieldPath(field)
			fields = append(fields, copyField)
		}
		candidate[side.proposal] = fields
		candidate[side.proposal+"ResolvedFromRefs"] = true
	}
	candidate["unresolvedContractRefs"] = unresolved
}

func aggregateFieldPath(field map[string]any) string {
	return aggregateFirstText(pstr(field, "path"), pstr(field, "technicalName"))
}

func aggregateFieldKey(service string, field map[string]any) string {
	return service + "\x00" + aggregateFieldPath(field)
}

func aggregateReasons(candidate map[string]any) []string {
	if reason := strings.TrimSpace(asString(candidate["reason"])); reason != "" {
		return []string{reason}
	}
	return stringSlice(candidate["reason"])
}

func prepareAggregateCandidates(analysis map[string]any) {
	for _, item := range asSlice(analysis["aggregateCandidates"]) {
		candidate := anyMap(item)
		enrichAggregateCandidate(analysis, candidate)
		switch pstr(candidate, "status") {
		case "APPROVED", "REJECTED":
			continue
		}
		issue := aggregateCandidateIssue(analysis, candidate)
		candidate["contractIssue"] = issue
		if issue == "" {
			candidate["status"] = "CANDIDATE"
		} else {
			candidate["status"] = "NEEDS_EVIDENCE"
		}
	}
}

func aggregateFirstText(values ...string) string {
	for _, value := range values {
		if value = strings.TrimSpace(value); value != "" {
			return value
		}
	}
	return ""
}
