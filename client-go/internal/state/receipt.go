package state

import (
	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/protocol"
	"sort"
	"strconv"
)

// Wire-compatible with the Node settings journal, including errors.
type Receipt struct {
	Chat    string `json:"chat"`
	ID      int    `json:"id"`
	Status  string `json:"status"`
	Text    string `json:"text"`
	Session string `json:"session"`
}

func (r Receipt) Reply() protocol.Reply {
	return protocol.Reply{Chat: r.Chat, ID: r.ID, Status: r.Status, Text: r.Text, Session: r.Session}
}
func (s *Store) Receipt(j protocol.Job) (Receipt, bool) {
	s.Lock()
	defer s.Unlock()
	r, ok := s.Receipts[j.Session+":"+strconv.Itoa(j.ID)]
	return r, ok
}
func (s *Store) SaveReceipt(r Receipt) error {
	s.Lock()
	defer s.Unlock()
	key := r.Session + ":" + strconv.Itoa(r.ID)
	if len(s.Receipts) >= 100 {
		keys := make([]string, 0, len(s.Receipts))
		for k := range s.Receipts {
			keys = append(keys, k)
		}
		sort.Slice(keys, func(i, j int) bool { return s.Receipts[keys[i]].ID < s.Receipts[keys[j]].ID })
		for _, k := range keys[:len(keys)-99] {
			delete(s.Receipts, k)
		}
	}
	s.Receipts[key] = r
	return s.saveLocked()
}
