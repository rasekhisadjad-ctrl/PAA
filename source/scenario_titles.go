package main

import "strings"

// Scenario descriptions and steps may be synthesized, but business headings
// should come from the document, not translations of Swagger route segments.
func groundScenarioTitles(analysis map[string]any) bool {
	titles := map[string]string{}
	for _, item := range asSlice(analysis["services"]) {
		service := anyMap(item)
		id, title := pstr(service, "serviceId"), pstr(service, "documentedOperationTitle")
		if id != "" && title != "" {
			titles[id] = title
		}
	}
	if len(titles) == 0 {
		return false
	}
	changed := false
	for _, item := range asSlice(analysis["scenarios"]) {
		scenario := anyMap(item)
		title := pstr(scenario, "documentedScenarioTitle")
		if title == "" && pstr(scenario, "scenarioType") == "SOURCE_EXPLICIT_ALTERNATIVE" {
			continue
		}
		if title == "" {
			var ordered []string
			for _, raw := range asSlice(scenario["steps"]) {
				if id := pstr(anyMap(raw), "serviceRef"); id != "" {
					ordered = append(ordered, id)
				}
			}
			sequenceCount := len(ordered)
			ordered = append(ordered, stringSlice(scenario["serviceRefs"])...)
			seen := map[string]bool{}
			var names []string
			joiner := "، سپس "
			for i, id := range ordered {
				name := titles[id]
				if name != "" && !seen[name] {
					names = append(names, name)
					seen[name] = true
					if i >= sequenceCount {
						joiner = " و "
					}
				}
			}
			title = strings.Join(names, joiner)
			if title == "" {
				title = "سناریوی نیازمند تطبیق با مستند"
			}
		}
		if pstr(scenario, "name") != title {
			scenario["name"] = title
			changed = true
		}
	}
	return changed
}
