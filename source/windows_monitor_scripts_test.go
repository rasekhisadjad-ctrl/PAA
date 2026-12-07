package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMonitorScriptsUseTaskScheduler(t *testing.T) {
	for name, arguments := range map[string][]string{
		"ENABLE_BACKGROUND_MONITOR_ON_LOGIN.cmd": {"/create", "/SC ONLOGON", "/IT", "/RL LIMITED", "--background"},
		"DISABLE_BACKGROUND_MONITOR_ON_LOGIN.cmd": {"/delete"},
	} {
		source, err := os.ReadFile(filepath.Join("..", name))
		if err != nil {
			t.Fatal(err)
		}
		script := string(source)
		if strings.Contains(strings.ToLower(script), "powershell") || !strings.Contains(script, `schtasks.exe `) || !strings.Contains(script, `/TN "PAA Swagger Monitor"`) {
			t.Fatalf("incorrect scheduler command in %s", name)
		}
		for _, argument := range arguments {
			if !strings.Contains(script, argument) {
				t.Errorf("%s missing %s", name, argument)
			}
		}
	}
}
