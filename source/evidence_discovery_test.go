package main

import "testing"

func TestDiscoveryOnlyDocumentedEndpoints(t *testing.T) {
	s := SwaggerSnapshot{Endpoints: []Endpoint{{Path: "/api/deposit/profile/search", Method: "POST", OperationID: "searchDepositProfiles"}, {Path: "/api/card/delete", Method: "DELETE", OperationID: "deleteCard"}}}
	result := discoverServicesByEvidence("در این سند عملیات searchDepositProfiles برای جستجو تشریح شده است.", s)
	if len(result) != 1 || result[0].OperationID != "searchDepositProfiles" {
		t.Fatalf("unexpected endpoint selection: %+v", result)
	}
	if len(discoverServicesByEvidence("سند فاقد نام سرویس است", s)) != 0 {
		t.Fatal("selected unsupported endpoints")
	}
}
