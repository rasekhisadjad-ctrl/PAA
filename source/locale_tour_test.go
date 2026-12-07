package main

import (
	"strings"
	"testing"
)

func TestEnglishInterfaceAndAssistantTour(t *testing.T) {
	for file, expected := range map[string][]string{
		"messages.js":  {"View", "Source management and history", "Upload new version"},
		"assistant.js": {"as-tour-target", "guide.dataset.step", "body.dir = 'auto'"},
	} {
		data, err := webFS.ReadFile("web/" + file)
		if err != nil {
			t.Fatal(err)
		}
		for _, token := range expected {
			if !strings.Contains(string(data), token) {
				t.Errorf("%s missing %s", file, token)
			}
		}
	}
	if !strings.Contains(assistantReplyLocale("en"), "English") || assistantReplyLocale("fa") == assistantReplyLocale("en") {
		t.Fatal("missing localized reply instructions")
	}
}
