//go:build windows

// Package tray is a small native Win32 tray prototype, with no WebView runtime.
package tray

import (
	"fmt"
	"runtime"
	"syscall"
	"unsafe"
)

var user = syscall.NewLazyDLL("user32.dll")
var shell = syscall.NewLazyDLL("shell32.dll")
var registerClass = user.NewProc("RegisterClassExW")
var createWindow = user.NewProc("CreateWindowExW")
var defaultProc = user.NewProc("DefWindowProcW")
var destroyWindow = user.NewProc("DestroyWindow")
var unregisterClass = user.NewProc("UnregisterClassW")
var getMessage = user.NewProc("GetMessageW")
var translateMessage = user.NewProc("TranslateMessage")
var dispatchMessage = user.NewProc("DispatchMessageW")
var postQuit = user.NewProc("PostQuitMessage")
var postMessage = user.NewProc("PostMessageW")
var registerMessage = user.NewProc("RegisterWindowMessageW")
var loadIcon = user.NewProc("LoadIconW")
var notifyIcon = shell.NewProc("Shell_NotifyIconW")
var createMenu = user.NewProc("CreatePopupMenu")
var appendMenu = user.NewProc("AppendMenuW")
var trackMenu = user.NewProc("TrackPopupMenu")
var destroyMenu = user.NewProc("DestroyMenu")
var cursorPosition = user.NewProc("GetCursorPos")
var foreground = user.NewProc("SetForegroundWindow")
var messageBox = user.NewProc("MessageBoxW")
var findWindow = user.NewProc("FindWindowW")
var shellExecute = shell.NewProc("ShellExecuteW")
var getModule = syscall.NewLazyDLL("kernel32.dll").NewProc("GetModuleHandleW")

const callbackMessage = 0x8001
const showStatusMessage = 0x8002

type point struct{ X, Y int32 }
type message struct {
	Window         uintptr
	ID             uint32
	WParam, LParam uintptr
	Time           uint32
	Point          point
	Private        uint32
}
type windowClass struct {
	Size, Style                        uint32
	Proc                               uintptr
	ClassExtra, WindowExtra            int32
	Instance, Icon, Cursor, Background uintptr
	MenuName, ClassName                *uint16
	SmallIcon                          uintptr
}
type iconData struct {
	Size                uint32
	Window              uintptr
	ID, Flags, Callback uint32
	Icon                uintptr
	Tip                 [128]uint16
	State, StateMask    uint32
	Info                [256]uint16
	Timeout             uint32
	InfoTitle           [64]uint16
	InfoFlags           uint32
	GUID                [16]byte
	BalloonIcon         uintptr
}

type Actions struct {
	Start, Stop, Close func()
	Configure          func()
	Active             func() bool
	Status             func() string
	LogDir             func() string
}

func utf(s string) *uint16        { p, _ := syscall.UTF16PtrFromString(s); return p }
func className(key string) string { return "AzerMindCompanion-" + key }
func Alert(text string) {
	messageBox.Call(0, uintptr(unsafe.Pointer(utf(text))), uintptr(unsafe.Pointer(utf("AzerMind Companion"))), 0x30)
}
func Confirm(text string) bool {
	result, _, _ := messageBox.Call(0, uintptr(unsafe.Pointer(utf(text))), uintptr(unsafe.Pointer(utf("AzerMind Companion"))), 0x24)
	return result == 6
}
func RequestClose(hwnd uintptr) { postMessage.Call(hwnd, 0x10, 0, 0) }
func Activate(key string) bool {
	h, _, _ := findWindow.Call(uintptr(unsafe.Pointer(utf(className(key)))), 0)
	if h == 0 {
		return false
	}
	ok, _, _ := postMessage.Call(h, showStatusMessage, 0, 0)
	return ok != 0
}

// Run owns a hidden window and its message loop on one OS thread. Closing the
// status dialog leaves the tray alive; the explicit Exit action stops children.
func Run(key string, actions Actions, ready func(uintptr)) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	instance, _, _ := getModule.Call(0)
	name := utf(className(key))
	explorerMessage, _, _ := registerMessage.Call(uintptr(unsafe.Pointer(utf("TaskbarCreated"))))
	data := iconData{ID: 1, Flags: 1 | 2 | 4, Callback: callbackMessage}
	data.Size = uint32(unsafe.Sizeof(data))
	data.Icon, _, _ = loadIcon.Call(0, 32512)
	copy(data.Tip[:], syscall.StringToUTF16("AzerMind Companion"))
	var hwnd uintptr
	show := func() {
		messageBox.Call(hwnd, uintptr(unsafe.Pointer(utf(actions.Status()))), uintptr(unsafe.Pointer(utf("AzerMind Companion"))), 0x40)
	}
	proc := syscall.NewCallback(func(window uintptr, msg uint32, w, l uintptr) uintptr {
		switch msg {
		case callbackMessage:
			if uint32(l) == 0x202 {
				show()
			}
			if uint32(l) == 0x205 {
				menu, _, _ := createMenu.Call()
				if menu == 0 {
					return 0
				}
				defer destroyMenu.Call(menu)
				appendMenu.Call(menu, 0, 1, uintptr(unsafe.Pointer(utf("Status"))))
				startFlag, stopFlag := uintptr(0), uintptr(1)
				if actions.Active() {
					startFlag, stopFlag = 1, 0
				}
				appendMenu.Call(menu, startFlag, 2, uintptr(unsafe.Pointer(utf("Iniciar assistente"))))
				appendMenu.Call(menu, stopFlag, 3, uintptr(unsafe.Pointer(utf("Parar assistente"))))
				if actions.Configure != nil {
					appendMenu.Call(menu, startFlag, 6, uintptr(unsafe.Pointer(utf("Configurar / reparar"))))
				}
				appendMenu.Call(menu, 0, 4, uintptr(unsafe.Pointer(utf("Abrir pasta de logs"))))
				appendMenu.Call(menu, 0x800, 0, 0)
				appendMenu.Call(menu, 0, 5, uintptr(unsafe.Pointer(utf("Sair"))))
				var pos point
				cursorPosition.Call(uintptr(unsafe.Pointer(&pos)))
				foreground.Call(window)
				selected, _, _ := trackMenu.Call(menu, 0x100|0x2, uintptr(pos.X), uintptr(pos.Y), 0, window, 0)
				postMessage.Call(window, 0, 0, 0)
				switch selected {
				case 1:
					show()
				case 2:
					actions.Start()
				case 3:
					actions.Stop()
				case 4:
					path := actions.LogDir()
					result, _, _ := shellExecute.Call(window, uintptr(unsafe.Pointer(utf("open"))), uintptr(unsafe.Pointer(utf(path))), 0, 0, 1)
					if result <= 32 {
						messageBox.Call(window, uintptr(unsafe.Pointer(utf("A pasta de logs será criada quando o assistente iniciar."))), uintptr(unsafe.Pointer(utf("AzerMind Companion"))), 0x40)
					}
				case 5:
					destroyWindow.Call(window)
				case 6:
					if actions.Configure != nil {
						actions.Configure()
					}
				}
			}
			return 0
		case showStatusMessage:
			show()
			return 0
		case 0x10:
			destroyWindow.Call(window)
			return 0 // WM_CLOSE
		case 0x2:
			notifyIcon.Call(2, uintptr(unsafe.Pointer(&data)))
			actions.Close()
			postQuit.Call(0)
			return 0
		}
		if msg == uint32(explorerMessage) && explorerMessage != 0 {
			notifyIcon.Call(0, uintptr(unsafe.Pointer(&data)))
			return 0
		}
		value, _, _ := defaultProc.Call(window, uintptr(msg), w, l)
		return value
	})
	class := windowClass{Proc: proc, Instance: instance, ClassName: name}
	class.Size = uint32(unsafe.Sizeof(class))
	atom, _, err := registerClass.Call(uintptr(unsafe.Pointer(&class)))
	if atom == 0 {
		return fmt.Errorf("register tray window: %w", err)
	}
	defer unregisterClass.Call(uintptr(unsafe.Pointer(name)), instance)
	hwnd, _, err = createWindow.Call(0, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(utf("AzerMind Companion"))), 0, 0, 0, 0, 0, 0, 0, instance, 0)
	if hwnd == 0 {
		return fmt.Errorf("create tray window: %w", err)
	}
	data.Window = hwnd
	ok, _, err := notifyIcon.Call(0, uintptr(unsafe.Pointer(&data)))
	if ok == 0 {
		destroyWindow.Call(hwnd)
		return fmt.Errorf("add tray icon: %w", err)
	}
	if ready != nil {
		ready(hwnd)
	}
	var msg message
	for {
		result, _, err := getMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(result) == -1 {
			destroyWindow.Call(hwnd)
			return fmt.Errorf("tray event loop: %w", err)
		}
		if result == 0 {
			break
		}
		translateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		dispatchMessage.Call(uintptr(unsafe.Pointer(&msg)))
	}
	return nil
}
