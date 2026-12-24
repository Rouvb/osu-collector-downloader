//go:build windows

package platform

import (
	"fmt"
	"syscall"
	"unsafe"
)

func launch(path string) error {
	p, e := syscall.UTF16PtrFromString(path)
	if e != nil {
		return e
	}
	verb, _ := syscall.UTF16PtrFromString("open")
	shell := syscall.NewLazyDLL("shell32.dll").NewProc("ShellExecuteW")
	n, _, _ := shell.Call(0, uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(p)), 0, 0, 1)
	if n <= 32 {
		return fmt.Errorf("ShellExecuteW failed: %d", n)
	}
	return nil
}
