package main

import (
	"encoding/json"
	"net/http/httptest"
	"testing"
)

func TestDashboardLinkedDestinationsRespectTeamAccess(t *testing.T) {
	a := testApp(t, false)
	a.store.mu.Lock()
	a.store.state.Teams = []Team{{ID: 1, Name: "T1", TitleFa: "تیم یک"}, {ID: 2, Name: "T2", TitleFa: "تیم دو"}}
	a.store.state.Businesses = []BusinessNode{{ID: 10, TeamID: 1, Name: "بیزنس مجاز", Status: "ACTIVE"}, {ID: 11, TeamID: 2, Name: "بیزنس محرمانه", Status: "ACTIVE"}}
	a.store.state.Members = []TeamMember{{ID: 1, TeamID: 1, UserID: 71}}
	a.store.state.Runs = []AnalysisRun{{ID: 21, TeamID: 1, BusinessID: 10, Status: "RUNNING", Progress: 40}, {ID: 22, TeamID: 1, BusinessID: 10, Status: "NEEDS_REVIEW"}, {ID: 23, TeamID: 2, BusinessID: 11, Status: "RUNNING"}}
	a.store.state.Reviews = []ReviewDecision{{ID: 55, RunID: 22, Status: "OPEN"}, {ID: 56, RunID: 23, Status: "OPEN"}}
	a.store.mu.Unlock()
	user := &User{ID: 71, Role: "ANALYST"}
	tests := []struct {
		url        string
		key        string
		expectedID int
	}{
		{"/api/dashboard/businesses", "businesses", 10},
		{"/api/dashboard/runs?filter=active", "runs", 21},
		{"/api/dashboard/runs?filter=review", "runs", 22},
	}
	for _, c := range tests {
		w := httptest.NewRecorder()
		req := httptest.NewRequest("GET", c.url, nil)
		if c.key == "businesses" {
			a.handleDashboardBusinesses(w, req, user)
		} else {
			a.handleDashboardRuns(w, req, user)
		}
		if w.Code != 200 {
			t.Fatalf("%s: status %d", c.url, w.Code)
		}
		var v map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
			t.Fatal(err)
		}
		list, ok := v[c.key].([]any)
		if !ok || len(list) != 1 {
			t.Fatalf("%s: returned %v", c.url, v)
		}
		got := anyMap(list[0])
		if int(got["id"].(float64)) != c.expectedID {
			t.Fatalf("%s: wrong access-filter result %v", c.url, got)
		}
	}
}
