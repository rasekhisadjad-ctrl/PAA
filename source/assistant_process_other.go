//go:build !windows

package main

import "os/exec"

func assistantConfigureProcess(cmd *exec.Cmd) {}
