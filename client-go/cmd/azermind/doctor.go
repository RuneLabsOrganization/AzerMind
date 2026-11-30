package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"

	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/agents"
	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/bridge"
	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/config"
	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/transport"
)

func clientVersion() string {
	version := "development"
	if build, ok := debug.ReadBuildInfo(); ok {
		for _, setting := range build.Settings {
			if setting.Key == "vcs.revision" && len(setting.Value) >= 12 {
				version = setting.Value[:12]
			}
			if setting.Key == "vcs.modified" && setting.Value == "true" {
				version += "+modified"
			}
		}
	}
	return fmt.Sprintf("AzerMind Go client %s %s/%s", version, runtime.GOOS, runtime.GOARCH)
}

// Keep diagnostics shareable: do not emit paths, account names, configuration
// values, transcripts or output from third-party executables.
func runDoctor(args []string) int {
	fs := flag.NewFlagSet("doctor", flag.ContinueOnError)
	path := fs.String("config", filepath.Join("bridge", "config.json"), "Path to client config")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	c, err := config.Load(*path)
	if err != nil {
		fmt.Println("config: missing or invalid")
		return 1
	}
	fmt.Println("config: ok")
	ok := true
	check := func(name, file string, required bool) {
		info, err := os.Stat(file)
		if err == nil && info.Mode().IsRegular() {
			fmt.Println(name + ": found")
		} else {
			fmt.Println(name + ": missing")
			if required {
				ok = false
			}
		}
	}
	check("addon", filepath.Join(c.AddonDir, "AzerMind", "AzerMind.toc"), true)
	check("first reply slot", filepath.Join(c.AddonDir, "AzerMind_S001", "AzerMind_S001.toc"), true)
	check("last reply slot", filepath.Join(c.AddonDir, fmt.Sprintf("AzerMind_S%03d", c.Slots), "Inbox.lua"), true)
	saved := c.SavedVariablesFile
	if saved == "" {
		saved = transport.DiscoverSavedVariables(c.AddonDir)
	}
	check("saved variables (created on logout)", saved, false)
	if c.Capture.Enabled != nil && *c.Capture.Enabled {
		script := map[string]string{"windows": "capture.ps1", "linux": "capture_x11.py", "darwin": "capture_mac.py"}[runtime.GOOS]
		dir := bridge.CaptureDirectory(filepath.Dir(*path))
		check("capture helper", filepath.Join(dir, script), true)
	}
	for _, name := range agents.Names {
		_, _, err := agents.Resolve(name, c.Agents[name].Path)
		status := "found"
		if err != nil {
			status = "missing"
			if name == c.Agent {
				ok = false
			}
		}
		fmt.Printf("provider %s: %s\n", name, status)
	}
	if !ok {
		return 1
	}
	return 0
}
