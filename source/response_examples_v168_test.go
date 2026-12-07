package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestOpenAPIResponseExampleOnlyIsEvidenceNotSchema(t *testing.T) {
	const data = `{"openapi":"3.0.1","paths":{"/facilityAccount/{id}":{"get":{"parameters":[{"name":"id","in":"path","required":true,"schema":{"type":"integer","format":"int64"}}],"responses":{"200":{"description":"ok","content":{"application/json":{"examples":{"Successful sample":{"value":{"isSuccess":true,"resultData":{"id":100,"accountNumber":"99","amount":200,"items":[{"payState":"x"}]}}}}}}}}}}}}`
	var doc map[string]any
	if err := json.Unmarshal([]byte(data), &doc); err != nil {
		t.Fatal(err)
	}
	op := anyMap(anyMap(anyMap(doc["paths"])["/facilityAccount/{id}"])["get"])
	got := parseOpenAPIResponse(op, doc)
	for _, want := range []string{"resultData.id", "resultData.accountNumber", "resultData.amount", "resultData.items[].payState"} {
		found := false
		for _, raw := range got {
			if pstr(raw, "technicalName") == want {
				found = true
				if pstr(raw, "evidenceSource") != "SWAGGER_EXAMPLE" {
					t.Fatalf("%s wrongly treated as schema", want)
				}
				if pstr(anyMap(raw["effectiveContract"]), "dataType") != "" {
					t.Fatalf("%s sample type promoted to schema", want)
				}
			}
		}
		if !found {
			t.Fatalf("Swagger example path missing: %s; got %v", want, got)
		}
	}
	req := parseOpenAPIRequest(op, doc)
	if len(req) != 1 || pstr(req[0], "technicalName") != "id" {
		t.Fatalf("path parameter should be one input: %v", req)
	}
	source := sourceService{Path: "/facilityAccount/{id}", Method: "GET", Name: "جستجو با شناسه", Output: []sourceField{{Name: "accountNumber", Label: "شماره حساب", Type: "string"}, {Name: "amount", Label: "مبلغ", Type: "number"}, {Name: "payState", Label: "وضعیت", Type: "string"}}}
	base := map[string]any{"services": []any{map[string]any{"serviceId": "SRV-1", "sourceMethod": "GET", "sourceEndpoint": "/facilityAccount/{id}", "effectiveContract": map[string]any{"method": "GET", "endpoint": "/facilityAccount/{id}"}, "requestFields": []any{req[0]}, "responseFields": func() []any {
		ret := []any{}
		for _, x := range got {
			ret = append(ret, x)
		}
		return ret
	}()}}, "conflicts": []any{}}
	attachSourceEvidence(base, []sourceService{source}, 1)
	for _, x := range asSlice(base["conflicts"]) {
		cat := pstr(anyMap(x), "category")
		if cat == "FIELDS_NOT_VERIFIED_IN_SWAGGER" {
			t.Fatalf("false missing-fields review for documented example fields: %v", x)
		}
	}
	for _, x := range asSlice(base["conflicts"]) {
		if pstr(anyMap(x), "category") == swaggerExampleOnlyConflict {
			t.Fatal("example-only evidence must not produce a conflict")
		}
	}
}

func TestSwaggerSchemaHasPriorityOverExample(t *testing.T) {
	op := map[string]any{"responses": map[string]any{"200": map[string]any{"content": map[string]any{"application/json": map[string]any{"schema": map[string]any{"type": "object", "properties": map[string]any{"isSuccess": map[string]any{"type": "boolean"}}}, "example": map[string]any{"unexpected": "value"}}}}}}
	got := parseOpenAPIResponse(op, map[string]any{})
	if len(got) != 1 || !strings.EqualFold(pstr(got[0], "technicalName"), "isSuccess") {
		t.Fatalf("schema must be authoritative: %v", got)
	}
}
