package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestAggregateRecoversLegacyReferencesAndSeparatesInternalTransfer(t *testing.T) {
	var analysis map[string]any
	err := json.Unmarshal([]byte(`{
		"services": [
			{"serviceId":"LIST","requestFields":[{"technicalName":"customerNumber","effectiveContract":{"dataType":"string","required":true}}],
			 "responseFields":[{"technicalName":"customerNumber","path":"signers[].customerNumber"}]},
			{"serviceId":"CREATE","requestFields":[{"technicalName":"signersCustomerNumbers"}],
			 "responseFields":[{"technicalName":"trackingCode","effectiveContract":{"dataType":"string"}}]}
		],
		"dependencies":[{"from":{"serviceRef":"LIST","path":"signers[].customerNumber"},
			"to":{"serviceRef":"CREATE","fieldRef":"signersCustomerNumbers"},"purpose":"ثبت امضاکنندگان در درخواست","evidence":["جدول شرایط ثبت"]}],
		"aggregateCandidates":[{"aggregateId":"AGG-1","serviceRefs":["LIST","CREATE"],"status":"NEEDS_EVIDENCE",
			"requestFieldRefs":["customerNumber",{"serviceRef":"CREATE","path":"signersCustomerNumbers"}],
			"responseFieldRefs":["CREATE.trackingCode"],"reason":"ثبت درخواست با امضاکنندگان سپرده"}]
	}`), &analysis)
	if err != nil {
		t.Fatal(err)
	}
	prepareAggregateCandidates(analysis)
	candidate := anyMap(asSlice(analysis["aggregateCandidates"])[0])
	requests := aggregateFieldArray(candidate["request"])
	responses := aggregateFieldArray(candidate["response"])
	transfers := asSlice(candidate["dataTransfers"])
	if pstr(candidate, "status") != "CANDIDATE" || len(requests) != 1 || len(responses) != 1 || len(transfers) != 1 {
		t.Fatalf("contract was not recovered: %#v", candidate)
	}
	if pstr(anyMap(requests[0]), "technicalName") != "customerNumber" ||
		pstr(anyMap(responses[0]), "aggregateSourceService") != "CREATE" ||
		pstr(anyMap(transfers[0]), "toField") != "signersCustomerNumbers" {
		t.Fatalf("source provenance or caller/internal separation lost: %#v", candidate)
	}
	if err := applyAggregateApproval(analysis, 0, nil); err != nil {
		t.Fatal(err)
	}
	aggregateService := anyMap(asSlice(analysis["services"])[2])
	if len(aggregateFieldArray(aggregateService["requestFields"])) != 1 || len(aggregateFieldArray(aggregateService["responseFields"])) != 1 {
		t.Fatalf("approval lost resolved contract: %#v", aggregateService)
	}
}

func TestAggregateRequiresEvidenceForAmbiguousAndMissingReferences(t *testing.T) {
	create := func(id string) map[string]any {
		return map[string]any{
			"serviceId":      id,
			"requestFields":  []any{map[string]any{"technicalName": "customerNumber"}},
			"responseFields": []any{map[string]any{"technicalName": "status"}},
		}
	}
	candidate := map[string]any{
		"serviceRefs": []string{"LIST", "CREATE"}, "requestFieldRefs": []string{"LIST.customerNumber"},
		"responseFieldRefs": []string{"LIST.status", "status", "CREATE.guessedValue"},
	}
	analysis := map[string]any{"services": []any{create("LIST"), create("CREATE")}, "aggregateCandidates": []any{candidate}}
	for range 2 {
		prepareAggregateCandidates(analysis)
		if len(aggregateFieldArray(candidate["response"])) != 1 || !strings.Contains(pstr(candidate, "contractIssue"), "guessedValue") {
			t.Fatalf("unresolved references lost or guessed: %#v", candidate)
		}
	}
	if applyAggregateApproval(analysis, 0, nil) == nil {
		t.Fatal("partially evidenced contract approved")
	}
}
