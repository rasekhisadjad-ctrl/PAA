package main

import (
	"os/exec"
	"testing"
)

func TestWorkspaceBackupExportUI(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node.js required for browser action contract test")
	}
	if out, err := exec.Command(node, "tests/workspace-backup-export.test.cjs").CombinedOutput(); err != nil {
		t.Fatalf("workspace backup and report export UI: %v\n%s", err, out)
	}
}
