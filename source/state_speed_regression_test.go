package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSQLiteStateEncodings(t *testing.T) {
	t.Setenv("PAA_SQLITE", "1")
	root := t.TempDir()
	t.Setenv("PAA_DATA_HOME", filepath.Join(root, "data"))
	s, err := NewStore(root)
	if err != nil {
		t.Fatal(err)
	}
	defer s.sqlite.close()
	s.state.Teams = []Team{{ID: 1, Name: "Fixture"}}
	if err = s.save(); err != nil {
		t.Fatal(err)
	}
	plain, err := sqliteRawStateForTest(s)
	if err != nil || !json.Valid(plain) {
		t.Fatalf("expected legacy JSON: %v", err)
	}
	s.state.SwaggerMonitorEvents = []SwaggerMonitorEvent{{ID: 3, Changes: []SwaggerMonitorFieldChange{{Field: "fixture", After: strings.Repeat("مقدار آزمایشی ", 30000)}}}}
	if err = s.save(); err != nil {
		t.Fatal(err)
	}
	packed, err := sqliteRawStateForTest(s)
	if err != nil || !bytes.HasPrefix(packed, []byte{0x1f, 0x8b}) {
		t.Fatalf("expected compressed snapshot: %v", err)
	}
	s.sqlite.close()
	reopened, err := NewStore(root)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.sqlite.close()
	recovered := reopened.state.SwaggerMonitorEvents
	if len(recovered) != 1 || recovered[0].Changes[0].After != s.state.SwaggerMonitorEvents[0].Changes[0].After {
		t.Fatal("reopen lost history")
	}
	if len(reopened.state.Teams) != 1 || reopened.state.Teams[0].Name != "Fixture" {
		t.Fatal("reopen lost team")
	}
	stmt, err := reopened.sqlite.prepare("UPDATE paa_state SET snapshot=? WHERE id=1")
	if err != nil {
		t.Fatal(err)
	}
	if err = stmt.bindBlob(1, packed[:len(packed)-10]); err != nil {
		stmt.close()
		t.Fatal(err)
	}
	_, err = stmt.step()
	stmt.close()
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err = reopened.sqliteReadState(); err == nil {
		t.Fatal("accepted truncated gzip snapshot")
	}
}

func sqliteRawStateForTest(s *Store) ([]byte, error) {
	stmt, err := s.sqlite.prepare("SELECT snapshot FROM paa_state WHERE id=1")
	if err != nil {
		return nil, err
	}
	defer stmt.close()
	if _, err = stmt.step(); err != nil {
		return nil, err
	}
	return stmt.columnValue(0).([]byte), nil
}

func TestBusinessCreatePersistenceFailure(t *testing.T) {
	root := t.TempDir()
	blocker := filepath.Join(root, "state.json.tmp")
	if err := os.Mkdir(blocker, 0700); err != nil {
		t.Fatal(err)
	}
	user := User{ID: 1, Role: "ADMIN"}
	store := &Store{dataDir: root, state: State{NextID: 10, Teams: []Team{{ID: 2}}}}
	app := &App{store: store}
	invoke := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/teams/2/businesses", strings.NewReader(`{"name":"Fixture","node_type":"MENU"}`))
		req.SetPathValue("id", "2")
		rec := httptest.NewRecorder()
		app.handleBusinessCreate(rec, req, &user)
		return rec
	}
	if rec := invoke(); rec.Code != 500 || len(store.state.Businesses) != 0 || store.state.NextID != 10 {
		t.Fatalf("failed storage left a false success or an uncommitted node: %d %s", rec.Code, rec.Body.String())
	}
	if err := os.Remove(blocker); err != nil {
		t.Fatal(err)
	}
	if rec := invoke(); rec.Code != 200 || len(store.state.Businesses) != 1 || store.state.Businesses[0].ID != 10 {
		t.Fatalf("retry failed: %d %s", rec.Code, rec.Body.String())
	}
}

func TestRadioControlStyles(t *testing.T) {
	b, err := webFS.ReadFile("web/profile_shell.css")
	if err != nil {
		t.Fatal(err)
	}
	css := string(b)
	for _, token := range []string{`.modal input[type="radio"] {`, `.modal input[type="radio"]:focus-visible`, "box-shadow: none", "inline-size: 15px", "block-size: 15px", "outline-offset: 3px"} {
		if !strings.Contains(css, token) {
			t.Errorf("missing radio style %q", token)
		}
	}
}
