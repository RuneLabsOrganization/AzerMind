package bridge

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/config"
	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/protocol"
)

func TestContextOnRealSubmitAndToolPath(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AddonDir: filepath.Join(dir, "AddOns"), MaxParallel: 1, Slots: 1, Agent: "codex"}
	c, err := New(cfg, dir, dir)
	if err != nil {
		t.Fatal(err)
	}
	first := fmt.Sprintf("AMCTX1 F abc 1 0 %d 0\ncharacter 9\nTest Mageequipment 9\nRare wand", time.Now().Unix())
	job := protocol.Job{Session: "account", Chat: "main", ID: 1, ContextText: &first, Text: "/tool get_character {}"}
	c.Submit(job)
	c.Wait()
	view := c.ContextForJob(job)
	if got := view.Read("character"); got.Status != "current" || got.Text != "Test Mage" {
		t.Fatal(got)
	}
	q := job
	q.Text = "hi"
	if text := c.contextPrompt(q, false); !strings.Contains(text, "Test Mage") || strings.Contains(text, "Rare wand") {
		t.Fatalf("unexpected selection: %s", text)
	}
	body, err := os.ReadFile(filepath.Join(cfg.AddonDir, "AzerMind", "Inbox.lua"))
	if err != nil || !strings.Contains(string(body), "Test Mage") {
		t.Fatalf("missing tool reply: %v %s", err, body)
	}
	next := fmt.Sprintf("AMCTX1 F abc 2 0 %d 1\n", time.Now().Unix())
	c.Submit(protocol.Job{Session: "account", ID: 2, Hello: true, ContextText: &next})
	if got := view.Read("character"); got.Status != "denied" || got.Text != "" {
		t.Fatal(got)
	}
	if c.contexts.Matches(job.Session, first) {
		t.Fatal("older queued request retained access")
	}
	if b, err := os.ReadFile(filepath.Join(dir, "state.json")); err != nil || strings.Contains(string(b), "Rare wand") {
		t.Fatalf("raw cache was persisted: %v", err)
	}
	disabled := false
	c.Config.GameContext = &disabled
	c.Submit(protocol.Job{Session: "account", ID: 3, ContextText: &first, Text: "/tool", Chat: "public"})
	c.Wait()
	if v := c.ContextForJob(job).Read("character"); v.Status != "denied" {
		t.Fatal(v)
	}
	if list, ok := c.toolCommand(protocol.Job{Text: "/tool"}); !ok || !strings.Contains(list, "search_items") {
		t.Fatal(list)
	}
}

func TestLegacyContextSessionIsolationAndClear(t *testing.T) {
	dir := t.TempDir()
	c, err := New(config.Config{AddonDir: filepath.Join(dir, "AddOns")}, dir, dir)
	if err != nil {
		t.Fatal(err)
	}
	secret := "Character: local"
	j := protocol.Job{ID: 8, Session: "one", ContextText: &secret}
	if err := c.applyContext(j); err != nil {
		t.Fatal(err)
	}
	if ctx := c.contextPrompt(protocol.Job{ID: 9, Session: "other"}, false); ctx != "" {
		t.Fatal(ctx)
	}
	if got := c.ContextForJob(j).Read("character"); got.Status != "denied" {
		t.Fatal(got)
	}
	clear := ""
	if err := c.applyContext(protocol.Job{ID: 10, Session: "one", ContextText: &clear}); err != nil {
		t.Fatal(err)
	}
	other := "Different character"
	if err := c.applyContext(protocol.Job{ID: 1, Session: "other", ContextText: &other}); err != nil {
		t.Fatal(err)
	}
	if err := c.applyContext(j); err != nil {
		t.Fatal(err)
	}
	if got := c.contextPrompt(protocol.Job{ID: 11, Session: "one"}, false); got != "" {
		t.Fatal(got)
	}
}

func TestGoldFollowupSelectsCurrentBalanceInResumedChat(t *testing.T) {
	dir := t.TempDir()
	c, err := New(config.Config{AddonDir: filepath.Join(dir, "AddOns")}, dir, dir)
	if err != nil {
		t.Fatal(err)
	}
	full := fmt.Sprintf("AMCTX2 F abc 1 0 %d 0\nprogress 24\nMoney (copper): 1060303\n", time.Now().Unix())
	delta := fmt.Sprintf("AMCTX2 D abc 4 1 %d 0\nprogress 24\nMoney (copper): 1058503\n", time.Now().Unix())
	j := protocol.Job{Session: "s", Chat: "gold", ID: 1, ContextText: &full}
	c.Submit(protocol.Job{Session: "s", ID: 1, ContextText: &full, Hello: true})
	for _, question := range []string{"Quanto de gold tenho?", "e agora?"} {
		if err := c.transcripts.Note(j, "user", question); err != nil {
			t.Fatal(err)
		}
		j.ID++
	}
	j.ID, j.ContextText, j.Text = 4, &delta, "E agora?"
	c.Submit(protocol.Job{Session: "s", ID: 4, ContextText: &delta, Hello: true})
	if got := c.contextPrompt(j, true); strings.TrimSpace(got) != "Money (copper): 1058503" {
		t.Fatalf("expected current merchant balance, got %q", got)
	}
	if got := c.contextPrompt(j, false); strings.Contains(got, "Money") {
		t.Fatalf("new conversation inherited the topic: %q", got)
	}
	j.Chat = "other"
	if got := c.contextPrompt(j, true); strings.Contains(got, "Money") {
		t.Fatalf("another chat inherited the topic: %q", got)
	}
}
