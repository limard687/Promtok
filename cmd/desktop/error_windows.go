//go:build windows

package main

import (
	"syscall"
	"unsafe"
)

var (
	user32      = syscall.NewLazyDLL("user32.dll")
	messageBoxW = user32.NewProc("MessageBoxW")
)

// showErrorDialog показывает окно сообщения об ошибке.
func showErrorDialog(title, msg string) {
	lpText, _ := syscall.UTF16PtrFromString(msg)
	lpCaption, _ := syscall.UTF16PtrFromString(title)
	_, _, _ = messageBoxW.Call(
		0,
		uintptr(unsafe.Pointer(lpText)),
		uintptr(unsafe.Pointer(lpCaption)),
		0x10, // MB_OK | MB_ICONERROR
	)
}
