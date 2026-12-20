//go:build !windows

package main

import "os/exec"

func quietSpeech(c *exec.Cmd) {}
