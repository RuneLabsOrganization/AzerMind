package bridge

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/config"
	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/protocol"
)

func TestLegacyConfigAndSettingsReplay(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "custom.json")
	raw := map[string]any{"addonDir": filepath.Join(root, "AddOns"), "slots": 1, "claudePath": "legacy", "model": "old", "permissionMode": "default", "customExtension": "keep", "agents": map[string]any{"claude": map[string]any{"models": []string{"shared-id"}, "path": ""}}}
	b, _ := json.Marshal(raw)
	if err := os.WriteFile(path, b, 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if ac := cfg.Agents["claude"]; ac.Path != "" || ac.Model != "old" || ac.PermissionMode != "default" || ac.Models[0].Model != "shared-id" {
		t.Fatal(ac)
	}
	cl, err := New(cfg, root, root)
	if err != nil {
		t.Fatal(err)
	}
	j := protocol.Job{Session: "token", ID: 1, Chat: "chat", Settings: true, Text: `{"agent":"claude","model":"first","reasoning":"low"}`}
	cl.Submit(j)
	j.ID = 2
	j.Text = `{"agent":"claude","model":"second","reasoning":"medium"}`
	cl.Submit(j)
	restored, err := New(cl.configSnapshot(), root, root)
	if err != nil {
		t.Fatal(err)
	}
	j.ID = 1
	j.Text = `{"agent":"claude","model":"replayed","reasoning":""}`
	restored.Submit(j)
	b, err = os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var saved struct {
		CustomExtension string
		Agents          map[string]struct{ Model string }
	}
	if json.Unmarshal(b, &saved) != nil || saved.CustomExtension != "keep" || saved.Agents["claude"].Model != "second" {
		t.Fatalf("unexpected config %s", b)
	}
	j.ID = 3
	j.Text = `{"agent":"claude"}`
	restored.Submit(j)
	if r, ok := restored.State.Receipt(j); !ok || r.Status != "settings-error" {
		t.Fatalf("invalid settings accepted: %v", r)
	}
}
