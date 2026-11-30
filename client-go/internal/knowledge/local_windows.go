package knowledge

import (
	"context"
	"errors"
	"io"
	"os"
	"syscall"
	"time"
	"unsafe"
)

// Byte-mode local named pipes allow a standard-user client and its children
// to communicate without opening a TCP port or sharing a filesystem mailbox.
var kernel32 = syscall.NewLazyDLL("kernel32.dll")
var createPipe = kernel32.NewProc("CreateNamedPipeW")
var connectPipe = kernel32.NewProc("ConnectNamedPipe")
var disconnectPipe = kernel32.NewProc("DisconnectNamedPipe")
var changePipe = kernel32.NewProc("SetNamedPipeHandleState")

type localListener struct {
	ctx     context.Context
	path    *uint16
	pending syscall.Handle
}

func pipePath(id string) *uint16 {
	path, _ := syscall.UTF16PtrFromString("\\\\.\\pipe\\AzerMindTools-" + id)
	return path
}
func (l *localListener) create(first bool) (syscall.Handle, error) {
	const duplex = 3
	flags := uintptr(duplex)
	if first {
		flags |= 0x00080000
	} // FILE_FLAG_FIRST_PIPE_INSTANCE
	h, _, err := createPipe.Call(uintptr(unsafe.Pointer(l.path)), flags, 1|8, 255, 32768, 32768, 0, 0) // PIPE_NOWAIT | PIPE_REJECT_REMOTE_CLIENTS
	if syscall.Handle(h) == syscall.InvalidHandle {
		return 0, err
	}
	return syscall.Handle(h), nil
}
func listenLocal(ctx context.Context, id string) (*localListener, error) {
	l := &localListener{ctx: ctx, path: pipePath(id)}
	var err error
	l.pending, err = l.create(true)
	if err != nil {
		return nil, err
	}
	return l, nil
}
func (l *localListener) Accept() (io.ReadWriteCloser, error) {
	h := l.pending
	l.pending = 0
	if h == 0 {
		var err error
		h, err = l.create(false)
		if err != nil {
			return nil, err
		}
	}
	for {
		if l.ctx.Err() != nil {
			syscall.CloseHandle(h)
			return nil, l.ctx.Err()
		}
		ok, _, err := connectPipe.Call(uintptr(h), 0)
		if ok != 0 || errors.Is(err, syscall.Errno(535)) { // ERROR_PIPE_CONNECTED
			mode := uint32(0) // PIPE_WAIT for blocking byte reads after accepting
			ok, _, err = changePipe.Call(uintptr(h), uintptr(unsafe.Pointer(&mode)), 0, 0)
			if ok == 0 {
				syscall.CloseHandle(h)
				return nil, err
			}
			return os.NewFile(uintptr(h), "azermind tools"), nil
		}
		if errors.Is(err, syscall.Errno(232)) { // peer closed before Accept
			disconnectPipe.Call(uintptr(h))
			continue
		}
		if !errors.Is(err, syscall.Errno(536)) {
			syscall.CloseHandle(h)
			return nil, err
		} // ERROR_PIPE_LISTENING
		select {
		case <-l.ctx.Done():
		case <-time.After(25 * time.Millisecond):
		}
	}
}
func (l *localListener) Close() {} // Accept observes the canceled context.
func dialLocal(id string) (io.ReadWriteCloser, error) {
	// SECURITY_IDENTIFICATION prevents a pipe server from impersonating the client.
	path := pipePath(id)
	deadline := time.Now().Add(2 * time.Second)
	for {
		h, err := syscall.CreateFile(path, syscall.GENERIC_READ|syscall.GENERIC_WRITE, 0, nil, syscall.OPEN_EXISTING, 0x00110000, 0)
		if err == nil {
			return os.NewFile(uintptr(h), "azermind tools"), nil
		}
		if !errors.Is(err, syscall.Errno(231)) || !time.Now().Before(deadline) {
			return nil, err
		} // ERROR_PIPE_BUSY
		time.Sleep(15 * time.Millisecond)
	}
}
