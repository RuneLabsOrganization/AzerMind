package ownership

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"net"
	"path/filepath"
	"runtime"
	"strings"
)

// Reserve a loopback UDP socket as a kernel-owned mutex. The application never
// sends or reads a datagram. Node uses the identical path and digest mapping.
func Acquire(addonDir string) (*net.UDPConn, error) {
	path, err := filepath.Abs(addonDir)
	if err != nil {
		return nil, err
	}
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		path = resolved
	}
	if runtime.GOOS == "windows" {
		path = strings.ToLower(path)
	}
	sum := sha256.Sum256([]byte(filepath.ToSlash(path)))
	port := 20000 + int(binary.BigEndian.Uint32(sum[:4])%30000)
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: port})
	if err != nil {
		return nil, fmt.Errorf("cannot reserve AzerMind installation lock on loopback port %d; stop the other client or check local port availability: %w", port, err)
	}
	return conn, nil
}
