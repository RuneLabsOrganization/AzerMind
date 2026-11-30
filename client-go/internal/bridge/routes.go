package bridge

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/protocol"
)

func (c *Client) createMapFile() string {
	dir := filepath.Join(c.BridgeDir, "mapjobs")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return ""
	}
	f, err := os.CreateTemp(dir, "route-*.jsonl")
	if err != nil {
		return ""
	}
	if err = f.Close(); err != nil {
		_ = os.Remove(f.Name())
		return ""
	}
	return f.Name()
}

func readMapFile(path string) (string, error) {
	if path == "" {
		return "", nil
	}
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	const maxBytes = 1 << 20
	if !info.Mode().IsRegular() || info.Size() > maxBytes {
		return "", fmt.Errorf("invalid map file")
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if len(data) > maxBytes {
		return "", fmt.Errorf("oversized map file")
	}
	return string(data), err
}

func (c *Client) applyRouteReply(text, path string) string {
	file, err := readMapFile(path)
	clean, commands, invalid := protocol.RouteCommands(text, file)
	if err != nil {
		invalid++
	}
	if len(commands) > 0 {
		extra, changed, err := c.updateRoutes(commands)
		invalid += extra
		if err != nil {
			clean += "\n[bridge] Could not save map routes."
		} else if changed {
			clean += "\n[bridge] Map routes updated."
		}
	}
	if invalid > 0 {
		clean += "\n[bridge] Some map data could not be used."
	}
	return strings.TrimSpace(clean)
}

func (c *Client) updateRoutes(commands []json.RawMessage) (int, bool, error) {
	// Publish only committed snapshots. All route writers acquire these locks in this order.
	c.Publisher.Mu.Lock()
	defer c.Publisher.Mu.Unlock()
	now := time.Now()
	next, invalid, changed, err := c.State.ApplyRoutes(commands, now)
	if err == nil && changed {
		c.Publisher.Opts.Map = next
		c.Publisher.Opts.MapExpires = now.Add(3 * time.Minute)
	}
	return invalid, changed, err
}
