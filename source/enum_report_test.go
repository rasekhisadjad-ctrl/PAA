package main

import (
	"strings"
	"testing"
)

func TestEnumReportMergesNameAndField(t *testing.T) {
	s := map[string]any{
		"serviceId":     "S1",
		"requestFields": []any{map[string]any{"technicalName": "state"}},
	}
	data := map[string]any{
		"services":             []any{s},
		"enumReferencesScoped": true,
		"enums": []any{map[string]any{
			"name": "offline-payment-draft-states", "lookupRoutes": []string{"GET /v1/enums/offline-payment-draft-states"},
			"fieldRefs": []string{"S1.state", "S1.state"},
			"values":    []any{map[string]any{"value": "-1", "code": "INTERNAL-42", "description": "نامعتبر"}, map[string]any{"value": "0", "code": "INTERNAL-43", "description": "در انتظار تایید"}},
		}},
	}
	for _, out := range []string{confluenceServiceHTML(data, s, ""), buildFullReportHTML(data)} {
		out=stripFixtureInlineStyles(out)
		if strings.Count(out, `rowspan="2"`) != 2 || strings.Count(out, `<td rowspan="2"><bdi>state</bdi></td>`) != 1 ||
			strings.Contains(out, "INTERNAL-42") || strings.Contains(out, "کد داخلی") || !strings.Contains(out, "در انتظار تایید") ||
			!strings.Contains(out, `<bdi dir="ltr">-1</bdi>`) {
			t.Fatal("invalid grouped HTML")
		}
	}
	word := confluenceDOCXBody(data, s)
	if strings.Count(word, `<w:vMerge w:val="restart"/>`) != 2 || strings.Count(word, `<w:vMerge/>`) != 2 ||
		strings.Contains(word, "INTERNAL-43") || strings.Contains(word, "کد داخلی") || !strings.Contains(word, "در انتظار تایید") {
		t.Fatal("invalid grouped Word table")
	}
}
