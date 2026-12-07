package main

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestInterfacePreferenceAssets(t *testing.T) {
	app := &App{}
	for _, asset := range []struct {
		path, marker string
	}{
		{"/login", `<html lang="fa" dir="rtl">`},
		{"/preferences.js", `read('paa.theme') === 'dotin'`},
		{"/messages.js", `"داشبورد": "Dashboard"`},
		{"/dotin-theme.css", `[data-theme="dotin"]`},
		{"/preferences.css", `[dir="ltr"]`},
		{"/flag-ir.svg", `<svg`},
		{"/flag-uk.svg", `<svg`},
		{"/dotin-mark.svg", `<svg`},
		{"/paa-latin-regular.woff", "wOFF"},
	} {
		response := httptest.NewRecorder()
		app.serveSPA(response, httptest.NewRequest("GET", asset.path, nil))
		if response.Code != 200 || !strings.Contains(response.Body.String(), asset.marker) {
			t.Errorf("Missing embedded interface preference asset %s", asset.path)
		}
	}
}
