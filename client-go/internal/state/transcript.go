package state

import (
	"encoding/json"
	"os"
	"sort"
	"sync"
	"time"

	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/protocol"
	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/transport"
)

type savedChat struct {
	protocol.RestoreChat
	Updated int64 `json:"updated"`
}
type Transcripts struct {
	sync.Mutex `json:"-"`
	Chats      map[string]*savedChat `json:"chats"`
	Tokens     map[string]int64      `json:"tokens"`
	file       string
	forgotten  map[string]bool
}

func OpenTranscripts(path string) (*Transcripts, error) {
	t := &Transcripts{file: path, forgotten: map[string]bool{}}
	b, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	if len(b) > 0 {
		if err = json.Unmarshal(b, t); err != nil {
			return nil, err
		}
	}
	if t.Chats == nil {
		t.Chats = map[string]*savedChat{}
	}
	if t.Tokens == nil {
		t.Tokens = map[string]int64{}
	}
	return t, nil
}
func (t *Transcripts) save() error {
	b, err := json.Marshal(t)
	if err != nil {
		return err
	}
	return transport.AtomicWrite(t.file, b)
}
func clip(s string, limit int) string {
	for i := range s {
		if limit == 0 {
			return s[:i]
		}
		limit--
	}
	return s
}
func (t *Transcripts) Note(j protocol.Job, role, text string) error {
	if j.Chat == "" {
		return nil
	}
	t.Lock()
	defer t.Unlock()
	if role == "user" {
		delete(t.forgotten, j.Chat)
	} else if t.forgotten[j.Chat] {
		return nil
	}
	c := t.Chats[j.Chat]
	if c == nil {
		c = &savedChat{RestoreChat: protocol.RestoreChat{ID: j.Chat}}
		t.Chats[j.Chat] = c
	}
	if j.Name != "" {
		c.Name = j.Name
	}
	if j.CWD != "" {
		c.CWD = j.CWD
	}
	now := time.Now()
	m := protocol.RestoreMessage{Role: role, ID: j.ID, Time: now.Unix(), Text: clip(text, 4000)}
	if role == "assistant" {
		m.Agent = j.Agent
	}
	c.Messages = append(c.Messages, m)
	if len(c.Messages) > 200 {
		c.Messages = c.Messages[len(c.Messages)-200:]
	}
	c.Updated = now.UnixMilli()
	return t.save()
}
func (t *Transcripts) Forget(id string) error {
	if id == "" {
		return nil
	}
	t.Lock()
	defer t.Unlock()
	t.forgotten[id] = true
	delete(t.Chats, id)
	return t.save()
}

// PreviousQuestions returns player turns newest first, excluding the current job.
func (t *Transcripts) PreviousQuestions(chat string, before int) []string {
	t.Lock()
	defer t.Unlock()
	var questions []string
	if c := t.Chats[chat]; c != nil {
		for i := len(c.Messages) - 1; i >= 0; i-- {
			m := c.Messages[i]
			if m.Role == "user" && m.ID < before {
				questions = append(questions, m.Text)
			}
		}
	}
	return questions
}

func (t *Transcripts) Offer(j protocol.Job) (*protocol.Restore, error) {
	if j.Session == "" {
		return nil, nil
	}
	t.Lock()
	defer t.Unlock()
	if _, ok := t.Tokens[j.Session]; ok {
		return nil, nil
	}
	now := time.Now()
	for token, ts := range t.Tokens {
		if now.UnixMilli()-ts > int64(30*24*time.Hour/time.Millisecond) {
			delete(t.Tokens, token)
		}
	}
	t.Tokens[j.Session] = now.UnixMilli()
	var chats []*savedChat
	for _, c := range t.Chats {
		if c != nil && c.ID != j.Chat && len(c.Messages) > 0 {
			chats = append(chats, c)
		}
	}
	sort.Slice(chats, func(i, j int) bool {
		if chats[i].Updated == chats[j].Updated {
			return chats[i].ID < chats[j].ID
		}
		return chats[i].Updated > chats[j].Updated
	})
	offer := &protocol.Restore{Token: j.Session}
	for _, c := range chats[:min(16, len(chats))] {
		r := c.RestoreChat
		r.Messages = append([]protocol.RestoreMessage(nil), c.Messages[max(0, len(c.Messages)-40):]...)
		for i := range r.Messages {
			r.Messages[i].Text = clip(r.Messages[i].Text, 2000)
		}
		offer.Chats = append(offer.Chats, r)
	}
	if len(offer.Chats) == 0 {
		offer = nil
	}
	return offer, t.save()
}
