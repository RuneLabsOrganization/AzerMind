//go:build windows

package main

import (
	"crypto/sha256"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	platform "github.com/mateusmaaia/AzerMind-wow/client-go/internal/platform/windows"
	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/tray"
)

// The tray only records lifecycle transitions. The child can print prompts,
// provider errors, project paths and commands, so its streams stay private.
type controller struct {
	mu                           sync.Mutex
	process                      *platform.Process
	done                         chan struct{}
	client, config, logs, status string
}

func (c *controller) record(status string) {
	c.status = status
	f, err := os.OpenFile(filepath.Join(c.logs, "companion.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err == nil {
		fmt.Fprintln(f, time.Now().UTC().Format(time.RFC3339), status)
		f.Close()
	}
}

func (c *controller) start() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.process != nil {
		return
	}
	cmd := exec.Command(c.client, "--managed", "--config", c.config)
	cmd.Dir = filepath.Dir(c.config)
	p, err := platform.StartControlled(cmd)
	if err != nil {
		c.record("Client could not start. Run Doctor for installation checks.")
		return
	}
	c.process = p
	done := make(chan struct{})
	c.done = done
	c.record("Client process running")
	go func() {
		code, err := p.Wait()
		c.mu.Lock()
		defer c.mu.Unlock()
		c.process = nil
		if c.status == "Stopping" || (err == nil && code == 0) {
			c.record("Client stopped")
		} else {
			c.record("Client exited unexpectedly. Run Doctor for installation checks.")
		}
		close(done)
	}()
}

func (c *controller) stop() {
	c.mu.Lock()
	p, done := c.process, c.done
	if p != nil {
		c.record("Stopping")
	}
	c.mu.Unlock()
	if p != nil {
		if err := p.RequestStop(); err == nil {
			select {
			case <-done:
				return
			case <-time.After(5 * time.Second):
			}
		}
		if err := p.Close(); err == nil {
			<-done
		}
	}
}
func (c *controller) active() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.process != nil
}
func (c *controller) summary() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.status
}

func main() {
	config := flag.String("config", "", "Path to the installed bridge config")
	flag.Parse()
	if *config == "" {
		tray.Alert("Start the companion with the Client manager.")
		return
	}
	path, err := filepath.Abs(*config)
	if err != nil {
		tray.Alert("Invalid config path.")
		return
	}
	key := fmt.Sprintf("%x", sha256.Sum256([]byte(strings.ToLower(path))))[:24]
	release, err := platform.Lock("Tray-" + key)
	if err != nil {
		if !tray.Activate(key) {
			tray.Alert("Unable to acquire the client tray lock.")
		}
		return
	}
	defer release()
	exe, err := os.Executable()
	if err != nil {
		tray.Alert("Unable to locate the installed client.")
		return
	}
	c := controller{client: filepath.Join(filepath.Dir(exe), "AzerMind.exe"), config: path, logs: filepath.Join(filepath.Dir(path), "logs"), status: "Client stopped"}
	if err := os.MkdirAll(c.logs, 0700); err != nil {
		tray.Alert("Unable to open the client log directory.")
		return
	}
	defer c.stop()
	err = tray.Run(key, tray.Actions{Start: c.start, Stop: c.stop, Close: c.stop, Active: c.active, Status: c.summary, LogDir: func() string { return c.logs }}, func(uintptr) { c.start() })
	if err != nil {
		tray.Alert("The Windows notification area is unavailable. The client can also run from the terminal.")
	}
}
