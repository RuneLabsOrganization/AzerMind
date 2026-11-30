package state

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/protocol"
)

func TestOldReceiptCannotClearNewerPendingReply(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	a := protocol.Job{Session: "s", Chat: "c", ID: 1}
	b := a
	b.ID++
	for _, job := range []protocol.Job{a, b} {
		if err := s.QueueReply(job, protocol.Reply{ID: job.ID, Chat: job.Chat, Status: "done"}); err != nil {
			t.Fatal(err)
		}
	}
	key := protocol.ChatKey(a)
	if err := s.DropPendingReply(key, a.ID); err != nil {
		t.Fatal(err)
	}
	recovered, err := Open(s.File)
	if err != nil {
		t.Fatal(err)
	}
	if r := recovered.UndeliveredReplies()[key]; r.ID != b.ID {
		t.Fatalf("newer pending reply removed: %#v", r)
	}
	if err := recovered.DropPendingReply(key, b.ID); err != nil {
		t.Fatal(err)
	}
	if len(recovered.UndeliveredReplies()) != 0 {
		t.Fatal("current receipt did not clear pending reply")
	}
}

func TestLegacyHandledAndResume(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	data := `{"lastId":3,"handled":{"old":3,"recent":{"4":1}},"sessions":{"s:c":"legacy-session"},"sessionAgent":{}}`
	if err := os.WriteFile(path, []byte(data), 0644); err != nil {
		t.Fatal(err)
	}
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if !s.SeenJob(protocol.Job{Session: "old", ID: 2}) || !s.SeenJob(protocol.Job{Session: "recent", ID: 4}) {
		t.Fatalf("bad migration: %#v", s.Handled)
	}
	j := protocol.Job{Session: "s", Chat: "c", ID: 7}
	resume, err := s.GetSession(j, "codex", "/tmp", "same")
	if err != nil || resume != "legacy-session" {
		t.Fatalf("resume %q %v", resume, err)
	}
	if err := s.Mark(j); err != nil {
		t.Fatal(err)
	}
	if !s.SeenJob(j) {
		t.Fatal("not marked")
	}
}
