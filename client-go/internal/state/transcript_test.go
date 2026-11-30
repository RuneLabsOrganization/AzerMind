package state

import (
	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/protocol"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNodeTranscriptsRoundTripForget(t *testing.T) {
	file := filepath.Join(t.TempDir(), "transcripts.json")
	raw := `{"tokens":{"old":123},"chats":{"A":{"id":"A","name":"A","cwd":"project","updated":12,"messages":[{"role":"assistant","text":"hello","id":4,"t":23,"agent":"claude"}]}}}`
	if err := os.WriteFile(file, []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	tr, err := OpenTranscripts(file)
	if err != nil {
		t.Fatal(err)
	}
	j := protocol.Job{Session: "new", Chat: "B", ID: 5}
	restore, err := tr.Offer(j)
	if err != nil || restore.Chats[0].Messages[0].Time != 23 {
		t.Fatal(restore, err)
	}
	if repeat, _ := tr.Offer(j); repeat != nil {
		t.Fatal("duplicate restore")
	}
	if err := tr.Note(j, "user", "hello B"); err != nil {
		t.Fatal(err)
	}
	if err := tr.Forget("A"); err != nil {
		t.Fatal(err)
	}
	if err := tr.Note(protocol.Job{Chat: "A"}, "assistant", "late"); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(file)
	if strings.Contains(string(b), "late") || !strings.Contains(string(b), `"t":`) || !strings.Contains(string(b), "hello B") {
		t.Fatal(string(b))
	}
}
