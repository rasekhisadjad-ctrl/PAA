//go:build !windows

package main

import (
	"fmt"
	"os/exec"
	"runtime"
)

func openBrowser(url string) bool {
	if runtime.GOOS == "darwin" {
		return exec.Command("open", url).Start() == nil
	} else {
		return exec.Command("xdg-open", url).Start() == nil
	}
}
func fatalUI(msg string) { fmt.Println(msg) }
