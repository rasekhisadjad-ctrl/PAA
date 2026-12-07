//go:build windows

package main

import (
	"os/exec"
	"syscall"
)

func assistantConfigureProcess(cmd *exec.Cmd) {
	const createNoWindow = 0x08000000
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	cmd.Args = append(cmd.Args, "-c", `windows.sandbox="elevated"`, "-c", `features.prefer_mxc=true`)
}
