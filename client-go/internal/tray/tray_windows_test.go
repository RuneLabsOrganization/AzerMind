//go:build windows

package tray

import (
	"fmt"
	"os"
	"testing"
	"time"
	"unsafe"
)

func TestWin32Layouts(t *testing.T) {
	if unsafe.Sizeof(uintptr(0)) != 8 {
		t.Skip("initial target is Windows x64")
	}
	if unsafe.Sizeof(iconData{}) != 976 || unsafe.Sizeof(windowClass{}) != 80 || unsafe.Sizeof(message{}) != 48 {
		t.Fatalf("invalid Win32 layouts: icon=%d class=%d msg=%d", unsafe.Sizeof(iconData{}), unsafe.Sizeof(windowClass{}), unsafe.Sizeof(message{}))
	}
}

// This opt-in smoke check adds and removes a real icon in the interactive
// Windows session, without launching the game or any bridge process.
func TestTrayMessageLoop(t *testing.T) {
	if os.Getenv("AZERMIND_TEST_TRAY") != "1" {
		t.Skip("set AZERMIND_TEST_TRAY=1 for interactive Windows smoke test")
	}
	closed := false
	actions := Actions{Start: func() {}, Stop: func() {}, Close: func() { closed = true }, Active: func() bool { return false }, Status: func() string { return "Test" }, LogDir: func() string { return t.TempDir() }}
	err := Run(fmt.Sprintf("test-%d", time.Now().UnixNano()), actions, func(hwnd uintptr) { RequestClose(hwnd) })
	if err != nil {
		t.Fatal(err)
	}
	if !closed {
		t.Fatal("tray did not close controller")
	}
}
