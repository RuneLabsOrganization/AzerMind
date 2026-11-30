package bridge

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/agents"
	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/config"
	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/protocol"
	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/transport"
)

func TestFailedSlotDeliveryRecoversAfterRestartWithoutRerunningTheProvider(t *testing.T) {
	root := t.TempDir()
	addon := filepath.Join(root, "Interface", "AddOns")
	cfg := config.Config{AddonDir: addon, Agent: "claude", MaxParallel: 1, Slots: 2, ActMax: 2, PresenceMax: 2, GameTools: new(bool), Agents: map[string]agents.Config{"claude": {Path: os.Args[0]}}}
	t.Setenv("AZERMIND_BRIDGE_TEST_CLI", "1")
	if err := os.MkdirAll(filepath.Join(addon, "AzerMind"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(addon, "AzerMind", "AzerMind.toc"), []byte("test"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := transport.InstallSlots(cfg.Transport()); err != nil {
		t.Fatal(err)
	}
	slot := filepath.Join(addon, "AzerMind_S002", "Inbox.lua")
	if err := os.Remove(slot); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(slot, 0755); err != nil {
		t.Fatal(err)
	}
	c, err := New(cfg, root, root)
	if err != nil {
		t.Fatal(err)
	}
	job := protocol.Job{ID: 1, Session: "s", Chat: "c", Text: "original"}
	c.Submit(job)
	c.Wait()
	c.Close()
	signal := filepath.Join(addon, "AzerMind", "sig", "001.wav")
	b, err := os.ReadFile(signal)
	if err != nil || len(b) != 0 {
		t.Fatalf("published ready signal while slot unavailable: %v bytes, err=%v", len(b), err)
	}
	if err := os.Remove(slot); err != nil {
		t.Fatal(err)
	}
	cfg.Agents["claude"] = agents.Config{Path: filepath.Join(root, "removed-provider.exe")}
	fresh, err := New(cfg, root, root)
	if err != nil {
		t.Fatal(err)
	}
	defer fresh.Close()
	fresh.PollSavedVariables()
	fresh.Submit(job)
	fresh.Wait()
	reply, err := os.ReadFile(slot)
	if err != nil || !strings.Contains(string(reply), "All good.") {
		t.Fatalf("original reply wasn't recovered: %s, %v", reply, err)
	}
	b, err = os.ReadFile(signal)
	if err != nil || len(b) == 0 {
		t.Fatal("ready signal missing after recovery")
	}
}

// Exercise the handoff through the actual Node entry point in both directions.
func TestPendingTerminalHandoffWithNode(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node required for the mixed-engine integration check")
	}
	for _, first := range []string{"go", "node"} {
		t.Run(first, func(t *testing.T) {
			root := t.TempDir()
			bridgeDir := filepath.Join(root, "bridge")
			if err := os.Mkdir(bridgeDir, 0755); err != nil {
				t.Fatal(err)
			}
			scripts, err := filepath.Glob(filepath.Join("..", "..", "..", "bridge", "*.js"))
			if err != nil || len(scripts) == 0 {
				t.Fatal("missing Node bridge scripts", err)
			}
			for _, p := range scripts {
				b, err := os.ReadFile(p)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(bridgeDir, filepath.Base(p)), b, 0644); err != nil {
					t.Fatal(err)
				}
			}
			addons := filepath.Join(root, "AddOns")
			if err := os.MkdirAll(filepath.Join(addons, "AzerMind"), 0755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(addons, "AzerMind", "AzerMind.toc"), []byte("## Interface: 16001"), 0644); err != nil {
				t.Fatal(err)
			}
			sv := filepath.Join(root, "sv.lua")
			if err := os.WriteFile(sv, []byte(`AzerMindDB = { ["outbox"] = { ["id"] = 9, ["session"] = "token", ["chat"] = "c", ["text"] = "6869" } }`), 0644); err != nil {
				t.Fatal(err)
			}
			cfg := config.Config{AddonDir: addons, DefaultCWD: root, SavedVariablesFile: sv, Agent: "claude", MaxParallel: 1, Slots: 2, ActMax: 1, PresenceMax: 1, GameTools: new(bool), Agents: map[string]agents.Config{"claude": {Path: os.Args[0]}}}
			if _, _, err := transport.InstallSlots(cfg.Transport()); err != nil {
				t.Fatal(err)
			}
			slot := filepath.Join(addons, "AzerMind_S002", "Inbox.lua")
			if err := os.Remove(slot); err != nil {
				t.Fatal(err)
			}
			if err := os.Mkdir(slot, 0755); err != nil {
				t.Fatal(err)
			}
			want := "All good."
			if first == "node" {
				want = "From Node"
				fake := filepath.Join(root, "fake.js")
				script := `process.stdin.resume();process.stdin.on('end',()=>console.log(JSON.stringify({type:'result',session_id:'fixture',result:"From Node\n\x60\x60\x60wowmacro Hi icon=134400 scope=character\n/say hi\n\x60\x60\x60"})));`
				if err := os.WriteFile(fake, []byte(script), 0644); err != nil {
					t.Fatal(err)
				}
				cfg.Agents["claude"] = agents.Config{Path: fake}
			}
			runNode := func() error {
				b, err := json.Marshal(cfg)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(bridgeDir, "config.json"), b, 0644); err != nil {
					t.Fatal(err)
				}
				cmd := exec.Command(node, filepath.Join(bridgeDir, "bridge.js"), "--once", "--project", root)
				cmd.Dir = root
				var output bytes.Buffer
				cmd.Stdout, cmd.Stderr = &output, &output
				err = cmd.Run()
				if err != nil {
					t.Logf("Node exit: %s", output.String())
				}
				return err
			}
			runGo := func() bool {
				c, err := New(cfg, bridgeDir, root)
				if err != nil {
					t.Fatal(err)
				}
				c.PollSavedVariables()
				c.Wait()
				c.Close()
				return !c.Failed()
			}
			t.Setenv("AZERMIND_BRIDGE_TEST_CLI", "1")
			if first == "go" {
				if runGo() {
					t.Fatal("Go acknowledged the broken slot")
				}
			} else if runNode() == nil {
				t.Fatal("Node acknowledged the broken slot")
			}
			if err := os.Remove(slot); err != nil {
				t.Fatal(err)
			}
			cfg.Agents["claude"] = agents.Config{Path: filepath.Join(root, "missing-provider.exe")}
			if first == "go" {
				if err := runNode(); err != nil {
					t.Fatal(err)
				}
			} else if !runGo() {
				t.Fatal("Go failed to recover Node's pending reply")
			}
			b, err := os.ReadFile(slot)
			if err != nil || !strings.Contains(string(b), want) {
				t.Fatalf("wrong recovered reply: %s %v", b, err)
			}
			if first == "node" && (!strings.Contains(string(b), "icon = 134400") || !strings.Contains(string(b), "char = true")) {
				t.Fatal("macro lost during handoff", string(b))
			}
		})
	}
}

// A dedup marker in memory must not let an unsaved terminal reply disappear.
func TestReplyWaitsForDedupPersistenceBeforePublishing(t *testing.T) {
	root := t.TempDir()
	cfg := config.Config{AddonDir: filepath.Join(root, "AddOns"), Agent: "claude", Slots: 1}
	c, err := New(cfg, root, root)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	// Blocking a rename with a directory works on Windows and Unix, including root.
	if err := os.Mkdir(c.State.File, 0755); err != nil {
		t.Fatal(err)
	}
	j := protocol.Job{Session: "test", Chat: "chat", ID: 3}
	c.publish(j, "done", "original result", "", "claude", nil, true)
	c.PollSavedVariables()
	inbox := filepath.Join(cfg.AddonDir, "AzerMind", "Inbox.lua")
	if _, err := os.Stat(inbox); !os.IsNotExist(err) {
		t.Fatal("published before dedup state became durable")
	}
	if len(c.State.UndeliveredReplies()) != 1 || !c.State.SeenJob(j) {
		t.Fatal("in-memory result was not retained")
	}
	if err := os.Remove(c.State.File); err != nil {
		t.Fatal(err)
	}
	c.PollSavedVariables()
	b, err := os.ReadFile(inbox)
	if err != nil || !strings.Contains(string(b), "original result") {
		t.Fatalf("reply lost on retry: %s %v", b, err)
	}
	if len(c.State.UndeliveredReplies()) != 0 {
		t.Fatal("pending result left after full publication")
	}
}
