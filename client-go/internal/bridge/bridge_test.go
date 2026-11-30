package bridge

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/agents"
	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/config"
	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/protocol"
	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/transport"
)

func TestEndToEndMockAgent(t *testing.T) {
	root := t.TempDir()
	addon := filepath.Join(root, "AddOns")
	bridgeDir := filepath.Join(root, "bridge")
	for _, dir := range []string{filepath.Join(addon, "AzerMind"), bridgeDir} {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(addon, "AzerMind", "AzerMind.toc"), []byte("Test"), 0644); err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{AddonDir: addon, InboxFile: filepath.Join(addon, "AzerMind", "Inbox.lua"), Agent: "claude", MaxParallel: 2, Slots: 2, ActMax: 3, PresenceMax: 3, Agents: map[string]agents.Config{}}
	t.Setenv("AZERMIND_BRIDGE_TEST_CLI", "1")
	cfg.GameTools = new(bool)
	cfg.Agents["claude"] = agents.Config{Path: os.Args[0]}
	if _, _, err := transport.InstallSlots(cfg.Transport()); err != nil {
		t.Fatal(err)
	}
	c, err := New(cfg, bridgeDir, root)
	if err != nil {
		t.Fatal(err)
	}
	ctx := "Character: Mage"
	job := protocol.Job{ID: 13, Session: "addon-session", Chat: "chat1", Text: "test prompt", ContextText: &ctx}
	c.Submit(job)
	c.Wait()
	body, err := os.ReadFile(filepath.Join(addon, "AzerMind_S001", "Inbox.lua"))
	if err != nil {
		t.Fatal(err)
	}
	for _, needle := range []string{`status = "done"`, `session = "session-123"`, `summary = "done"`, `text = "All good.\nTL;DR: done"`} {
		if !strings.Contains(string(body), needle) {
			t.Errorf("missing %q in %s", needle, string(body))
		}
	}
	if !c.State.SeenJob(job) {
		t.Fatal("not marked handled")
	}
	if c.State.Sessions["chat:chat1"] != "session-123" {
		t.Fatal("session not stored")
	}
	c.Submit(job)
	c.Wait()
	if len(c.State.Handled[job.Session]) != 1 {
		t.Fatal("duplicate job")
	}
	saved, err := os.ReadFile(filepath.Join(bridgeDir, "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	var state map[string]any
	if err = json.Unmarshal(saved, &state); err != nil {
		t.Fatal(err)
	}
	if state["context"] == nil {
		t.Fatal("context missing")
	}
}
func TestInvalidFolderProducesError(t *testing.T) {
	root := t.TempDir()
	cfg := config.Config{AddonDir: filepath.Join(root, "AddOns"), Agent: "claude", MaxParallel: 1, Slots: 1}
	c, err := New(cfg, root, filepath.Join(root, "absent"))
	if err != nil {
		t.Fatal(err)
	}
	j := protocol.Job{ID: 1, Session: "x", Chat: "1", Text: "hi"}
	c.Submit(j)
	c.Wait()
	if !c.State.SeenJob(j) {
		t.Fatal("missing completion")
	}
	b, err := os.ReadFile(filepath.Join(cfg.AddonDir, "AzerMind", "Inbox.lua"))
	if err != nil || !strings.Contains(string(b), "Folder does not exist") {
		t.Fatalf("missing error reply: %v %s", err, b)
	}
}

func TestMain(m *testing.M) {
	if os.Getenv("AZERMIND_BRIDGE_TEST_CLI") == "hold" {
		if os.WriteFile(os.Getenv("AZERMIND_RUN_MARKER"), []byte("started"), 0600) != nil {
			os.Exit(2)
		}
		fmt.Println(`{"type":"assistant","message":{"content":[{"type":"text","text":"started"}]}}`)
		time.Sleep(25 * time.Second)
		os.Exit(3)
	}
	if os.Getenv("AZERMIND_BRIDGE_TEST_CLI") == "1" {
		_, _ = io.Copy(io.Discard, os.Stdin)
		fmt.Println(`{"type":"result","session_id":"session-123","result":"All good.\nTL;DR: done"}`)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestCancelActiveQueuedAndShutdown(t *testing.T) {
	t.Setenv("AZERMIND_BRIDGE_TEST_CLI", "hold")
	root := t.TempDir()
	marker := filepath.Join(root, "marker")
	t.Setenv("AZERMIND_RUN_MARKER", marker)
	cfg := config.Config{AddonDir: filepath.Join(root, "AddOns"), Agent: "claude", MaxParallel: 1, Slots: 1, TimeoutMs: 5000, Agents: map[string]agents.Config{"claude": {Path: os.Args[0]}}, GameTools: new(bool)}
	cl, err := New(cfg, root, root)
	if err != nil {
		t.Fatal(err)
	}
	active := protocol.Job{Session: "token", Chat: "A", ID: 1, Text: "unit test"}
	queued := active
	queued.Chat = "B"
	queued.ID = 2
	cl.Submit(active)
	cl.Submit(queued)
	for deadline := time.Now().Add(4 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if _, err := os.Stat(marker); err == nil {
			break
		}
		if time.Now().After(deadline) {
			cl.Close()
			t.Fatal("provider did not start")
		}
	}
	cl.Submit(protocol.Job{Session: "token", Chat: "B", ID: 3, Cancel: 2})
	stop := protocol.Job{Session: "token", Chat: "A", ID: 4, Cancel: 1}
	cl.Submit(stop)
	cl.Submit(stop)
	cl.Wait()
	if !cl.State.SeenJob(queued) || !cl.State.SeenJob(active) {
		t.Fatal("cancel receipt not persisted")
	}
	if cl.Failed() || cl.Publisher.Live["control:token:A"].Status != "cancel-ack" {
		t.Fatal("unexpected terminal state")
	}
	active.ID = 5
	cl.Submit(active)
	cl.Close()
	if len(cl.active) != 0 || len(cl.queued) != 0 {
		t.Fatal("jobs pending after close")
	}
}
