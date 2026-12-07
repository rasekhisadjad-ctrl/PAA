package main

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestBackendEvidenceSelection(t *testing.T) {
	index := "src/Card.java:4 @RequestMapping(\"/card\")\nsrc/Card.java:10 @GetMapping(\"/status\")\n"
	ops := codeEndpoints(index)
	if len(ops) != 1 || ops[0].Path != "/card/status" {
		t.Fatalf("routes: %+v", ops)
	}
	if got := scopedCodeIndex(strings.Repeat(index, 1000), "/card/status"); len(got) > 10000 || !strings.Contains(got, "GetMapping") {
		t.Fatal("evidence scope or limit")
	}
}
func TestProviderAvailabilityIsolation(t *testing.T) {
	a := testApp(t, false)
	a.store.state.AIConnections = []AIConnection{{ID: 15, UserID: 1, Status: "CONNECTED", EncAccess: "preserved", IsDefault: true}, {ID: 16, UserID: 1, Status: "CONNECTED"}}
	change := func(user int, body string) int {
		r := httptest.NewRequest("POST", "/", strings.NewReader(body))
		r.SetPathValue("id", "15")
		w := httptest.NewRecorder()
		a.handleAIAvailability(w, r, &User{ID: user})
		return w.Code
	}
	if change(2, `{"enabled":false}`) != 404 || change(1, `{"enabled":false}`) != 200 || a.store.defaultAILocked(1).ID != 16 {
		t.Fatal("user isolation or fallback")
	}
	if change(1, `{"enabled":true}`) != 200 || a.store.state.AIConnections[0].EncAccess != "preserved" || a.store.defaultAILocked(1).ID != 16 {
		t.Fatal("reenable disturbed credentials or priority")
	}
}
