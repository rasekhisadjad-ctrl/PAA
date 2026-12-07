package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func coverageDocument(t *testing.T, operation, inherited, components string) map[string]any {
	t.Helper()
	var doc map[string]any
	err := json.Unmarshal([]byte(`{"paths":{"/check":{`+inherited+`"post":`+operation+`}},"components":`+components+`}`), &doc)
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func TestSwaggerRequestCoverage(t *testing.T) {
	old := coverageDocument(t, `{"requestBody":{"content":{"application/json":{"examples":{"first":{"value":{"id":1}}}}}},"parameters":[{"in":"query","name":"limit","schema":{"type":"integer"}}]}`, "", "{}")
	next := coverageDocument(t, `{"requestBody":{"content":{"application/json":{"examples":{"next":{"value":{"other":2}}}}}},"parameters":[{"in":"query","name":"limit","schema":{"type":"string"}}]}`, "", "{}")
	var limited bool
	changes := diffSwaggerDocuments(old, next, &limited)
	if !limited || len(changes) != 1 || changes[0].Field != "request/query/limit" {
		t.Fatalf("expected a query change and unknown body: %v %+v", limited, changes)
	}
	limited = false
	known := coverageDocument(t, `{"requestBody":{"$ref":"#/components/requestBodies/Input"},"parameters":[{"in":"query","name":"limit","schema":{"type":"integer"}}]}`, "", `{"requestBodies":{"Input":{"content":{"application/json":{"schema":{"type":"object","properties":{"other":{"type":"string"}}}}}}}}`)
	if changes := diffSwaggerDocuments(old, known, &limited); !limited || len(changes) != 0 {
		t.Fatalf("claims about an undocumented prior body: %v %+v", limited, changes)
	}
	limited = false
	absent := coverageDocument(t, `{"parameters":[{"in":"query","name":"limit","schema":{"type":"integer"}}]}`, "", "{}")
	if changes := diffSwaggerDocuments(absent, absent, &limited); !limited || len(changes) != 0 {
		t.Fatalf("missing bodies must not be treated as verified: %v %+v", limited, changes)
	}
	limited = false
	if changes := diffSwaggerDocuments(known, known, &limited); limited || len(changes) != 0 {
		t.Fatalf("local body reference not resolved: %v %+v", limited, changes)
	}
}

func TestSwaggerScenarioCoverage(t *testing.T) {
	old := coverageDocument(t, `{"requestBody":{"content":{"application/json":{"schema":{"oneOf":[{"title":"Credit","properties":{"amount":{"type":"integer"}}},{"title":"Debit","properties":{"debitOnly":{"type":"integer"}}}]}}}}}`, "", "{}")
	next := coverageDocument(t, `{"requestBody":{"content":{"application/json":{"schema":{"oneOf":[{"title":"Other","properties":{"otherOnly":{"type":"string"}}},{"title":"Credit","properties":{"amount":{"type":"string"}}}]}}}}}`, "", "{}")
	var limited bool
	changes := diffSwaggerDocuments(old, next, &limited)
	if !limited || len(changes) != 1 || !strings.HasSuffix(changes[0].Field, "/oneOf/Credit.amount") || changes[0].FieldName != "amount" {
		t.Fatalf("expected changed field in the paired scenario only: %v %+v", limited, changes)
	}
	flat := coverageDocument(t, `{"requestBody":{"content":{"application/json":{"schema":{"type":"object","properties":{"flatOnly":{"type":"string"}}}}}}}`, "", "{}")
	limited = false
	if changes := diffSwaggerDocuments(old, flat, &limited); !limited || len(changes) != 0 {
		t.Fatalf("scenario coverage was inferred from flat schema: %v %+v", limited, changes)
	}
}

func TestSwaggerQueryContract(t *testing.T) {
	old := coverageDocument(t, `{"parameters":[{"$ref":"#/components/parameters/Filter"}]}`, `"parameters":[{"in":"query","name":"filter","schema":{"type":"object"}},{"in":"header","name":"channel","schema":{"type":"string"}}],`, `{"parameters":{"Filter":{"in":"query","name":"filter","schema":{"type":"string"}}}}`)
	equal := coverageDocument(t, `{"parameters":[{"in":"query","name":"filter","style":"form","explode":false,"example":"new","schema":{"type":"string"}},{"in":"header","name":"channel","schema":{"type":"string"}}]}`, "", "{}")
	if changes := diffSwaggerDocuments(old, equal); len(changes) != 0 {
		t.Fatalf("implicit defaults or example text changed the report: %+v", changes)
	}
	next := coverageDocument(t, `{"parameters":[{"in":"query","name":"filter","content":{"application/json":{"schema":{"type":"string"}}}},{"in":"query","name":"channel","schema":{"type":"string"}}]}`, "", "{}")
	for _, pair := range [][2]map[string]any{{old, next}, {next, old}} {
		changes := diffSwaggerDocuments(pair[0], pair[1])
		if len(changes) != 2 || changes[0].Kind != "PARAMETER_LOCATION_CHANGED" || changes[0].Before == changes[0].After ||
			changes[1].Kind != "QUERY_SERIALIZATION_CHANGED" || changes[1].FieldName != "filter" {
			t.Fatalf("expected separate location and query encoding changes: %+v", changes)
		}
	}
}
