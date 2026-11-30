//go:build windows

package windows

import (
	"fmt"
	"syscall"
	"unsafe"
)

var createMutex = kernel.NewProc("CreateMutexW")

// Presence is a stable, non-exclusive lifetime marker for the installer.
func Presence() (func(), error)        { return mutex("Local\\AzerMindCompanionRunning", false) }
func Lock(name string) (func(), error) { return mutex("Local\\AzerMind-"+name, true) }
func mutex(name string, exclusive bool) (func(), error) {
	ptr, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return nil, err
	}
	h, _, callErr := createMutex.Call(0, 0, uintptr(unsafe.Pointer(ptr)))
	if h == 0 {
		return nil, callErr
	}
	if exclusive && callErr == syscall.ERROR_ALREADY_EXISTS {
		syscall.CloseHandle(syscall.Handle(h))
		return nil, fmt.Errorf("this bridge installation is already managed")
	}
	return func() { syscall.CloseHandle(syscall.Handle(h)) }, nil
}
