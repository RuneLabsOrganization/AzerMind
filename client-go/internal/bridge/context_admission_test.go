package bridge

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/agents"
	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/config"
	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/gamecontext"
	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/protocol"
)

func TestV2ResyncReceiptThenOneExecutionAndReplay(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AddonDir: filepath.Join(dir, "AddOns"), Slots: 2, ActMax: 1}
	newClient := func() *Client {
		cl, err := New(cfg, dir, dir)
		if err != nil {
			t.Fatal(err)
		}
		return cl
	}
	cl := newClient()
	stamp := time.Now().Unix()
	frame := fmt.Sprintf("AMCTX2 D ab 2 1 %d 0\n", stamp)
	j := protocol.Job{Chat: "main", Session: "player-a", ID: 2, Benchmark: true, ContextText: &frame, Text: "/tool get_equipment {}"}
	read := func(contains ...string) {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(cfg.AddonDir, "AzerMind", "Inbox.lua"))
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range contains {
			if !strings.Contains(string(b), s) {
				t.Fatalf("missing %q in %s", s, b)
			}
		}
	}
	cl.Submit(j)
	read(`status = "context-resync"`, `session = "player-a"`, "contextApplied = false")
	if cl.State.SeenJob(j) {
		t.Fatal("marked incomplete packet executed")
	}
	frame = fmt.Sprintf("AMCTX2 F ab 2 0 %d 0\nequipment 8\nNew helm", stamp)
	cl.Submit(j)
	cl.Wait()
	read(`status = "ack"`, "contextApplied = true", "ackReadyAtMs", `status = "done"`, "New helm", "publishedAtMs")
	// Disk fallback can carry F while the same request came in as D, or vice versa.
	frame = fmt.Sprintf("AMCTX2 D ab 2 1 %d 0\n", stamp)
	j.Via = "reload"
	cl.Submit(j)
	cl.Wait()
	read(`status = "done"`, "New helm", "contextApplied = false")
	if len(cl.transcripts.Chats["main"].Messages) != 2 {
		t.Fatal("duplicate transcript entries")
	}
	cl.Close()
	fresh := newClient()
	defer fresh.Close()
	fresh.Submit(j)
	fresh.Wait()
	read(`status = "done"`, "New helm", "contextApplied = false")
	if len(fresh.transcripts.Chats["main"].Messages) != 2 {
		t.Fatal("restarted provider for completed request")
	}
}

func TestV2AckBeforeSlowProviderAndWhenQueued(t *testing.T) {
	root := t.TempDir()
	t.Setenv("AZERMIND_BRIDGE_TEST_CLI", "hold")
	t.Setenv("AZERMIND_RUN_MARKER", filepath.Join(root, "started"))
	cfg := config.Config{AddonDir: filepath.Join(root, "AddOns"), Slots: 1, ActMax: 1, Agent: "claude", MaxParallel: 1, TimeoutMs: 5000, GameTools: new(bool), Agents: map[string]agents.Config{"claude": {Path: os.Args[0]}}}
	cl, err := New(cfg, root, root)
	if err != nil {
		t.Fatal(err)
	}
	defer cl.Close()
	full := fmt.Sprintf("AMCTX2 F ab 1 0 %d 0\n", time.Now().Unix())
	j := protocol.Job{Chat: "chat", Session: "s", ID: 1, ContextText: &full, Text: "slow"}
	cl.Submit(j)
	if _, ok := cl.Publisher.Accepted(j); !ok {
		t.Fatal("missing admission while provider pending")
	}
	delta := fmt.Sprintf("AMCTX2 D ab 2 1 %d 0\n", time.Now().Unix())
	q := protocol.Job{Chat: "second", Session: "s", ID: 2, ContextText: &delta, Text: "queued"}
	cl.Submit(q)
	cl.Submit(q)
	if _, ok := cl.Publisher.Accepted(q); !ok || cl.State.SeenJob(q) {
		t.Fatal("queued request did not receive admission")
	}
	cl.mu.Lock()
	got := len(cl.queued)
	cl.mu.Unlock()
	if got != 1 {
		t.Fatalf("queued %d requests", got)
	}
	cl.Submit(protocol.Job{Session: "s", Chat: q.Chat, ID: 3, Cancel: q.ID})
	cl.Submit(protocol.Job{Session: "s", Chat: j.Chat, ID: 4, Cancel: j.ID})
	cl.Wait()
	if len(cl.State.ProviderInvocations) != 0 {
		t.Fatal("canceled invocation remains recoverable")
	}
}

func TestV2InterruptedInferenceRecoversWithoutReexecuting(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("AZERMIND_BRIDGE_TEST_CLI", "hold")
	marker := filepath.Join(dir, "started")
	t.Setenv("AZERMIND_RUN_MARKER", marker)
	cfg := config.Config{AddonDir: filepath.Join(dir, "AddOns"), Slots: 1, ActMax: 1, Agent: "claude", TimeoutMs: 5000, GameTools: new(bool), Agents: map[string]agents.Config{"claude": {Path: os.Args[0]}}}
	c, err := New(cfg, dir, dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	wire := fmt.Sprintf("AMCTX2 F ab 1 0 %d 0\nequipment 6\nSECRET", time.Now().Unix())
	j := protocol.Job{Session: "session", Chat: "chat", ID: 1, Text: "hello", ContextText: &wire}
	c.Submit(j)
	for deadline := time.Now().Add(4 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if _, err := os.Stat(marker); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("provider did not start")
		}
	}
	b, err := os.ReadFile(c.State.File)
	var snapshot struct {
		Invocations map[string]map[string]any `json:"providerInvocations"`
	}
	if err != nil || json.Unmarshal(b, &snapshot) != nil {
		t.Fatal("unreadable invocation journal", err)
	}
	fields := snapshot.Invocations["session:chat"]
	if len(fields) != 3 || fields["id"] != float64(1) || fields["session"] != "session" || fields["chat"] != "chat" {
		t.Fatal("invocation marker should contain only identifiers", fields)
	}
	c.Close()
	if err := os.Remove(marker); err != nil {
		t.Fatal(err)
	}
	fresh, err := New(cfg, dir, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer fresh.Close()
	fresh.PollSavedVariables()
	fresh.Submit(j)
	fresh.Wait()
	out, err := os.ReadFile(filepath.Join(cfg.AddonDir, "AzerMind", "Inbox.lua"))
	if err != nil || !strings.Contains(string(out), "Send the question again to retry") || strings.Contains(string(out), "SECRET") {
		t.Fatalf("missing interruption response: %v", err)
	}
	if _, err = os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("invoked provider a second time")
	}
	if len(fresh.State.ProviderInvocations) != 0 {
		t.Fatal("interrupted marker not retired")
	}
}

func TestV2DisabledCompanionAndEvidenceIsolation(t *testing.T) {
	dir := t.TempDir()
	enabled := true
	cfg := config.Config{AddonDir: filepath.Join(dir, "AddOns"), Slots: 1, ActMax: 1, GameContext: &enabled}
	cl, err := New(cfg, dir, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer cl.Close()
	now := time.Now().Unix()
	wire := fmt.Sprintf("AMCTX2 F a 1 0 %d 0\nevidence 6\nSECRET", now)
	j := protocol.Job{Session: "s", ID: 1, ContextText: &wire, Text: "explicit item link"}
	if cl.applyV2(&j) != gamecontext.Applied || !strings.Contains(cl.questionWithEvidence(j), "SECRET") {
		t.Fatal("missing per-request evidence")
	}
	policy := fmt.Sprintf("AMCTX2 F a 2 0 %d 1\n", now)
	cl.Submit(protocol.Job{Session: "s", Chat: "one", ID: 2, Hello: true, ContextText: &policy})
	if cl.questionWithEvidence(j) != j.Text {
		t.Fatal("exposed retired evidence")
	}
	enabled = false
	disallowed := fmt.Sprintf("AMCTX2 F a 3 0 %d 2\nequipment 6\nSECRET", now)
	k := protocol.Job{Session: "s", Chat: "one", ID: 3, ContextText: &disallowed, Text: "/tool get_equipment {}"}
	cl.Submit(k)
	cl.Wait()
	ack, ok := cl.Publisher.Accepted(k)
	if !ok || ack.ContextApplied == nil || *ack.ContextApplied {
		t.Fatal("confirmed disabled data")
	}
	for _, name := range []string{"state.json", "transcripts.json", filepath.Join("AddOns", "AzerMind", "Inbox.lua")} {
		b, e := os.ReadFile(filepath.Join(dir, name))
		if e != nil || strings.Contains(string(b), "SECRET") {
			t.Fatalf("unexpected file %s: %v", name, e)
		}
	}
}
