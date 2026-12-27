//go:build windows

package main

import (
	"runtime"
	"syscall"
	"unsafe"
)

// Use the registered URL handler even on desktops where command scripts are disabled.
func openBrowser(url string) bool {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	ole := syscall.NewLazyDLL("ole32.dll")
	hr, _, _ := ole.NewProc("CoInitializeEx").Call(0, 6) // STA, no legacy DDE
	if hr == 0 || hr == 1 {
		defer ole.NewProc("CoUninitialize").Call()
	}
	target, err := syscall.UTF16PtrFromString(url)
	if err != nil {
		return false
	}
	shell := syscall.NewLazyDLL("shell32.dll").NewProc("ShellExecuteW")
	result, _, _ := shell.Call(0, 0, uintptr(unsafe.Pointer(target)), 0, 0, 1)
	runtime.KeepAlive(target)
	return result > 32
}

func fatalUI(msg string) {
	u := syscall.NewLazyDLL("user32.dll")
	p := u.NewProc("MessageBoxW")
	t, _ := syscall.UTF16PtrFromString("Product Analysis Agent")
	m, _ := syscall.UTF16PtrFromString(msg)
	p.Call(0, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)), 0x10)
}
