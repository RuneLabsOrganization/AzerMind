package models

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/agents"
	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/config"
)

func TestSharedModelChoicesAndDiscovery(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("requires Node fallback")
	}
	file := filepath.Join("../../../bridge/model-catalogs.js")
	quoted, _ := json.Marshal(filepath.ToSlash(file))
	code := "process.stdout.write(JSON.stringify(require(" + string(quoted) + ").COMPATIBILITY))"
	out, err := exec.Command(node, "-e", code).Output()
	if err != nil {
		t.Fatal(err)
	}
	var js, goChoices any
	if json.Unmarshal(out, &js) != nil || json.Unmarshal(compatibilityJSON, &goChoices) != nil || !reflect.DeepEqual(js, goChoices) {
		t.Fatal("built-in choices differ between clients")
	}
	dir := t.TempDir()
	fixture := filepath.Join(dir, "provider.js")
	source := "const arg=process.argv[2]; if(arg==='--help') console.log('--effort value'); else if(arg==='models') console.log(JSON.stringify({models:[{id:'local-test',supported_reasoning_levels:[{effort:'low'}]}]})); else process.exit(1);"
	if err := os.WriteFile(fixture, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CODEX_HOME", dir)
	cfg := config.Config{Agents: map[string]agents.Config{}}
	for _, id := range agents.Names {
		cfg.Agents[id] = agents.Config{Path: fixture}
	}
	cache := filepath.Join(dir, "model-catalog-cache.json")
	catalog := Open(cache)
	catalog.Refresh(context.Background(), cfg)
	settings, _ := catalog.Snapshot(cfg)
	if s := settings["grok"]; s.CatalogStatus != "discovered" || len(s.Models) != 1 || s.Models[0].Model != "local-test" || !s.EffortFlag {
		t.Fatal(s)
	}
	restored, _ := Open(cache).Snapshot(cfg)
	if restored["grok"].CatalogStatus != "cached" || Validate("grok", "local-test", "high", restored) == nil || Validate("grok", "local-test", "low", restored) != nil {
		t.Fatal(restored["grok"])
	}
}
