package main

// DashboardSnapshot copies the metadata required by read-only dashboard and
// active-run listings. It intentionally does not serialize analysis documents,
// Swagger event diffs, AI credentials, or any other large domain payloads.
// All source values are read under one lock and returned as independent slices.
func (s *Store) DashboardSnapshot() State {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := State{
		Teams:      append([]Team(nil), s.state.Teams...),
		Members:    append([]TeamMember(nil), s.state.Members...),
		Businesses: append([]BusinessNode(nil), s.state.Businesses...),
		Reviews:    append([]ReviewDecision(nil), s.state.Reviews...),
		Runs:       make([]AnalysisRun, 0, len(s.state.Runs)),
	}
	for _, r := range s.state.Runs {
		lite := r
		// This is the only analysis field consulted by dashboard conflict status.
		lite.Analysis = map[string]any{"evidenceStatus": pstr(r.Analysis, "evidenceStatus")}
		lite.AIUsage = AIUsage{}
		lite.AIUsageOperations = nil
		lite.StageHistory = nil
		lite.AIModelHistory = nil
		out.Runs = append(out.Runs, lite)
	}
	return out
}
