package transport

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/protocol"
)

func TestOutboxAppearsAfterLoginAndAmbiguousAccountsNeedConfiguration(t *testing.T) {
	root := t.TempDir()
	addons := filepath.Join(root, "Interface", "AddOns")
	account := filepath.Join(root, "WTF", "Account")
	var got []protocol.Job
	receive := func(job protocol.Job) { got = append(got, job) }
	r := OutboxReader{}
	r.Poll("", addons, receive)
	if len(got) != 0 {
		t.Fatal("received before login")
	}
	dir := filepath.Join(account, "A", "SavedVariables")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "AzerMind.lua")
	const initial = `AzerMindDB = { ["outbox"] = { ["id"] = 2, ["text"] = "6869" } }`
	if err := os.WriteFile(file, []byte(initial), 0644); err != nil {
		t.Fatal(err)
	}
	r.Poll("", addons, receive)
	r.Poll("", addons, receive)
	if len(got) != 1 || got[0].Text != "hi" {
		t.Fatal(got)
	}
	if err := os.MkdirAll(filepath.Join(account, "B"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(strings.Replace(initial, "= 2", "= 13", 1)), 0644); err != nil {
		t.Fatal(err)
	}
	r.Poll("", addons, receive)
	if len(got) != 1 {
		t.Fatal("ambiguous account auto-selected")
	}
	r.Poll(file, addons, receive)
	if len(got) != 2 || got[1].ID != 13 {
		t.Fatal("configured account missing")
	}
}

func TestInstallAndPublish(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "AzerMind"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "AzerMind", "AzerMind.toc"), []byte("test"), 0644); err != nil {
		t.Fatal(err)
	}
	cfg := Config{AddonDir: dir, Slots: 2, ActMax: 3, PresenceMax: 60}
	made, kept, err := InstallSlots(cfg)
	if err != nil || made != 76 || kept != 0 {
		t.Fatalf("first install: %d %d %v", made, kept, err)
	}
	made, kept, err = InstallSlots(cfg)
	if err != nil || made != 0 || kept != 76 {
		t.Fatalf("second install: %d %d %v", made, kept, err)
	}
	p := NewPublisher(cfg, protocol.LuaOptions{Agent: "codex"})
	if err := p.Publish("s:c", protocol.Reply{Chat: "c", ID: 1, Status: "done", Text: "done"}); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{filepath.Join(dir, "AzerMind", "Inbox.lua"), filepath.Join(dir, "AzerMind_S001", "Inbox.lua"), filepath.Join(dir, "AzerMind_S002", "Inbox.lua")} {
		b, err := os.ReadFile(path)
		if err != nil || !strings.Contains(string(b), `text = "done"`) {
			t.Fatalf("bad publication %q: %v %q", path, err, b)
		}
	}
	if err := p.Signal("ack", 3, true); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, "AzerMind", "ack", "001.wav"))
	if err != nil || len(b) != 124 {
		t.Fatalf("signal: %v %d", err, len(b))
	}
	if err := p.ResetBeats(1); err != nil {
		t.Fatal(err)
	}
	if err := p.Beat(1); err != nil {
		t.Fatal(err)
	}
	b, err = os.ReadFile(filepath.Join(dir, "AzerMind", "act", "001", "01.wav"))
	if err != nil || len(b) != 124 {
		t.Fatalf("beat: %v %d", err, len(b))
	}
	if err := p.PresenceBeat(); err != nil {
		t.Fatal(err)
	}
	b, err = os.ReadFile(filepath.Join(dir, "AzerMind", "presence", "0001.wav"))
	if err != nil || len(b) != 124 {
		t.Fatalf("presence: %v %d", err, len(b))
	}
}

func TestAdmissionMustReachEverySlotBeforeWakeAndStaySeparateFromTerminal(t *testing.T) {
	dir := t.TempDir()
	p := NewPublisher(Config{AddonDir: dir, Slots: 2}, protocol.LuaOptions{})
	first := filepath.Join(dir, "AzerMind_S001")
	block := filepath.Join(dir, "AzerMind_S002", "Inbox.lua")
	for _, path := range []string{first, block} {
		if err := os.MkdirAll(path, 0755); err != nil {
			t.Fatal(err)
		}
	}
	applied := true
	r := protocol.Reply{Chat: "c", ID: 1, Session: "s", Status: "ack", ContextApplied: &applied}
	if err := p.PublishReceipt(r); err == nil {
		t.Fatal("ack before second slot could be written")
	}
	signal := filepath.Join(dir, "AzerMind", "ack", "001.wav")
	if _, err := os.Stat(signal); !os.IsNotExist(err) {
		t.Fatal("signaled incomplete publication")
	}
	if err := os.Remove(block); err != nil {
		t.Fatal(err)
	}
	if err := p.PublishReceipt(r); err != nil {
		t.Fatal(err)
	}
	if st, err := os.Stat(signal); err != nil || st.Size() == 0 {
		t.Fatal("failed to wake after retry")
	}
	if err := p.Publish("s:c", protocol.Reply{Chat: "c", ID: 1, Status: "done", Text: "finished"}); err != nil {
		t.Fatal(err)
	}
	for id := 2; id <= 35; id++ {
		r.ID = id
		if err := p.PublishReceipt(r); err != nil {
			t.Fatal(err)
		}
	}
	b, err := os.ReadFile(block)
	if err != nil || len(p.receipts) != 32 || !strings.Contains(string(b), `text = "finished"`) {
		t.Fatalf("receipt retention displaced terminal: %v, %d", err, len(p.receipts))
	}
}
