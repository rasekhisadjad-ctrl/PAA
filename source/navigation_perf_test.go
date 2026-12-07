package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestSQLiteSnapshotWithSwaggerHistory(t *testing.T) {
	store := &Store{}
	event := func(id int) SwaggerMonitorEvent {
		return SwaggerMonitorEvent{ID: id, SourceName: "نام < Swagger", Changes: []SwaggerMonitorFieldChange{{Field: "title"}}}
	}
	for _, events := range [][]SwaggerMonitorEvent{nil, {event(1)}, {event(1), event(2)}} {
		store.state.SwaggerMonitorEvents = events
		actual, err := store.marshalSQLiteSnapshotLocked()
		if err != nil {
			t.Fatal(err)
		}
		var decoded State
		if err := json.Unmarshal(actual, &decoded); err != nil {
			t.Fatal(err)
		}
		want, _ := json.Marshal(store.state)
		got, _ := json.Marshal(decoded)
		if string(got) != string(want) {
			t.Fatalf("snapshot lost data: %s", got)
		}
	}
}

func BenchmarkSQLiteSnapshotWithSwaggerHistory(b *testing.B) {
	s := &Store{}
	changes := make([]SwaggerMonitorFieldChange, 96000)
	for i := range changes {
		changes[i] = SwaggerMonitorFieldChange{Operation: "GET /accounts", Field: "response/title", Kind: "FIELD_CHANGED", After: strings.Repeat("x", 40)}
	}
	s.state.SwaggerMonitorEvents = []SwaggerMonitorEvent{{ID: 1, Changes: changes}}
	b.Run("fullMarshal", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			if _, err := json.Marshal(s.state); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("cachedHistory", func(b *testing.B) {
		if _, err := s.marshalSQLiteSnapshotLocked(); err != nil {
			b.Fatal(err)
		}
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			if _, err := s.marshalSQLiteSnapshotLocked(); err != nil {
				b.Fatal(err)
			}
		}
	})
}

func TestSQLiteReopensCachedSwaggerHistory(t *testing.T) {
	root := t.TempDir()
	t.Setenv("PAA_DATA_HOME", "")
	t.Setenv("PAA_SQLITE", "1")
	s, err := NewStore(root)
	if err != nil {
		t.Fatal(err)
	}
	s.state.SwaggerMonitorEvents = []SwaggerMonitorEvent{
		{ID: 40, Changes: []SwaggerMonitorFieldChange{{Field: "result/id"}}},
	}
	if err = s.save(); err != nil {
		t.Fatal(err)
	}
	s.state.SwaggerMonitorEvents = append(s.state.SwaggerMonitorEvents,
		SwaggerMonitorEvent{ID: 41, Changes: []SwaggerMonitorFieldChange{{Field: "result/name"}}},
	)
	if err = s.save(); err != nil {
		t.Fatal(err)
	}
	s.sqlite.close()

	reopened, err := NewStore(root)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.sqlite.close()
	got := reopened.state.SwaggerMonitorEvents
	if len(got) != 2 || got[0].Changes[0].Field != "result/id" || got[1].Changes[0].Field != "result/name" {
		t.Fatalf("unexpected history after reopen: %+v", got)
	}
}
