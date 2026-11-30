//go:build windows

package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMain(m *testing.M) {
	if os.Getenv("AZERMIND_PRIVATE_TRAY_TEST") == "1" {
		fmt.Fprintln(os.Stdout, "private prompt in provider output")
		fmt.Fprintln(os.Stderr, "private error in provider output")
		in := bufio.NewScanner(os.Stdin)
		if in.Scan() && in.Text() == `{"version":1,"command":"stop"}` {
			os.Exit(0)
		}
		os.Exit(1)
	}
	os.Exit(m.Run())
}

func TestTrayLifecycleAndSanitizedLogs(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("AZERMIND_PRIVATE_TRAY_TEST", "1")
	dir := t.TempDir()
	c := controller{client: exe, config: filepath.Join(dir, "test-config.json"), logs: dir}
	t.Cleanup(c.stop)
	c.start()
	if !c.active() {
		t.Fatalf("start: %s", c.summary())
	}
	c.mu.Lock()
	first := c.process
	c.mu.Unlock()
	c.start()
	c.mu.Lock()
	same := c.process == first
	c.mu.Unlock()
	if !same {
		t.Fatal("duplicate start replaced the child")
	}
	c.stop()
	if c.active() || c.summary() != "Client stopped" {
		t.Fatal(c.summary())
	}
	c.start()
	if !c.active() {
		t.Fatal("restart did not start a client")
	}
	c.stop()
	log, err := os.ReadFile(filepath.Join(dir, "companion.log"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(log), "private") || strings.Contains(string(log), dir) || strings.Count(string(log), "Client process running") != 2 {
		t.Fatalf("unexpected diagnostic content: %q", log)
	}
}
