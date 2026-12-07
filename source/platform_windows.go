//go:build windows

package main

import (
	"os/exec"
	"syscall"
	"unsafe"
)

func openBrowser(url string) {
	_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
}
func fatalUI(msg string) {
	u := syscall.NewLazyDLL("user32.dll")
	p := u.NewProc("MessageBoxW")
	t, _ := syscall.UTF16PtrFromString("Product Analysis Agent")
	m, _ := syscall.UTF16PtrFromString(msg)
	p.Call(0, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)), 0x10)
}
