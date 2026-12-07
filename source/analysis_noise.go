package main

const swaggerExampleOnlyConflict = "SWAGGER_RESPONSE_EXAMPLE_ONLY"

func visibleAnalysisConflicts(model map[string]any) []any {
	var visible []any
	for _, raw := range asSlice(model["conflicts"]) {
		if pstr(anyMap(raw), "category") != swaggerExampleOnlyConflict {
			visible = append(visible, raw)
		}
	}
	return visible
}

func hiddenExampleConflictIDs(model map[string]any) map[string]bool {
	ids := map[string]bool{}
	for _, raw := range asSlice(model["conflicts"]) {
		conflict := anyMap(raw)
		if pstr(conflict, "category") == swaggerExampleOnlyConflict {
			ids[pstr(conflict, "conflictId")] = true
		}
	}
	return ids
}

func hiddenExampleReview(item ReviewDecision, hiddenIDs map[string]bool) bool {
	return item.Category == swaggerExampleOnlyConflict ||
		item.Title == swaggerExampleOnlyConflict ||
		pstr(item.Context, "category") == swaggerExampleOnlyConflict ||
		(item.DecisionKey != "" && hiddenIDs[item.DecisionKey]) ||
		(pstr(item.Context, "conflictId") != "" && hiddenIDs[pstr(item.Context, "conflictId")])
}
