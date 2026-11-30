//go:build !windows

package knowledge

import (
	"context"
	"io"
	"net"
	"os"
	"path/filepath"
	"time"
)

// MCP clients can filter TMPDIR. A fixed short parent keeps the socket
// address identical in the child process and within sockaddr_un's size.
func socketDir(id string) string { return filepath.Join("/tmp", "azm-"+id) }

type localListener struct {
	*net.UnixListener
	dir string
}

func listenLocal(_ context.Context, id string) (*localListener, error) {
	dir := socketDir(id)
	if err := os.Mkdir(dir, 0700); err != nil {
		return nil, err
	}
	l, err := net.ListenUnix("unix", &net.UnixAddr{Name: filepath.Join(dir, "s"), Net: "unix"})
	if err != nil {
		os.Remove(dir)
		return nil, err
	}
	return &localListener{l, dir}, nil
}
func (l *localListener) Accept() (io.ReadWriteCloser, error) { return l.AcceptUnix() }
func (l *localListener) Close()                              { l.UnixListener.Close(); os.Remove(l.dir) }
func dialLocal(id string) (io.ReadWriteCloser, error) {
	return net.DialTimeout("unix", filepath.Join(socketDir(id), "s"), 2*time.Second)
}
