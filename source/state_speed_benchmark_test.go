package main

import (
	"strings"
	"testing"
)

func BenchmarkLargeStateSave(b *testing.B) {
	b.Setenv("PAA_SQLITE", "1")
	b.Setenv("PAA_DATA_HOME", b.TempDir())
	s, err := NewStore(b.TempDir())
	if err != nil {
		b.Fatal(err)
	}
	defer s.sqlite.close()
	diffs := make([]SwaggerMonitorFieldChange, 110000)
	for i := range diffs {
		diffs[i] = SwaggerMonitorFieldChange{Operation: "GET /accounts", Field: "response/customer/title", Kind: "FIELD_CHANGED", After: strings.Repeat("evidence text ", 20)}
	}
	s.state.SwaggerMonitorEvents = []SwaggerMonitorEvent{{ID: 2, Changes: diffs}}
	if err = s.save(); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s.state.Businesses = []BusinessNode{{ID: 3, Name: []string{"one", "two"}[i%2], NodeType: "MENU", Status: "ACTIVE"}}
		if err = s.save(); err != nil {
			b.Fatal(err)
		}
	}
}
