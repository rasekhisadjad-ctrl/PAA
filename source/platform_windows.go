//go:build windows

package main

import (
	"os/exec"
	"syscall"
	"unsafe"
)

func openBrowser(url string) {
	// Browser association can be unavailable or delayed on managed Windows images.
	// Try the shell first, then the legacy rundll32 handler, and surface a useful
	// error instead of leaving the user with a spinning cursor and no window.
	if err := exec.Command("cmd", "/c", "start", "", url).Start(); err == nil {
		return
	}
	if err := exec.Command("rundll32", "url.dll", "FileProtocolHandler", url).Start(); err != nil {
		fatalUI("PAA started, but could not open the browser. Open http://127.0.0.1:8765 manually.\\n\\n" + err.Error())
	}
}
func fatalUI(msg string) {
	u := syscall.NewLazyDLL("user32.dll")
	p := u.NewProc("MessageBoxW")
	t, _ := syscall.UTF16PtrFromString("Product Analysis Agent")
	m, _ := syscall.UTF16PtrFromString(msg)
	p.Call(0, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)), 0x10)
}
