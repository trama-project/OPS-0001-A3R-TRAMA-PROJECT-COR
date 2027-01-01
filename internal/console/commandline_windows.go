//go:build windows

package console

import (
	"syscall"
	"unsafe"
)

// CommandLine returns the raw command line of the current Windows process.
func CommandLine() (string, bool) {
	ptr := syscall.GetCommandLine()
	if ptr == nil {
		return "", false
	}
	var units []uint16
	for i := 0; ; i++ {
		unit := *(*uint16)(unsafe.Add(unsafe.Pointer(ptr), uintptr(i)*2))
		if unit == 0 {
			break
		}
		units = append(units, unit)
	}
	return syscall.UTF16ToString(units), true
}
