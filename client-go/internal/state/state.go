package state

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/protocol"
	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/transport"
)

type Context struct {
	ID      int    `json:"id,omitempty"`
	Session string `json:"session"`
	Text    string `json:"text"`
}
type Invocation struct {
	Session string `json:"session"`
	Chat    string `json:"chat"`
	ID      int    `json:"id"`
}
type Store struct {
	ProviderInvocations map[string]Invocation     `json:"providerInvocations,omitempty"`
	LastContextReplies  map[string]protocol.Reply `json:"lastContextReplies,omitempty"`
	PendingReplies      map[string]protocol.Reply `json:"pendingReplies,omitempty"`
	ContextRevisions    map[string]int            `json:"contextRevisions,omitempty"`
	Map                 *protocol.RouteMap        `json:"map,omitempty"`
	extra               map[string]json.RawMessage
	Receipts            map[string]Receipt `json:"settingResults,omitempty"`
	sync.Mutex          `json:"-"`
	File                string                    `json:"-"`
	LastID              int                       `json:"lastId"`
	Sessions            map[string]string         `json:"sessions"`
	Handled             map[string]map[string]int `json:"handled"`
	Seen                map[string]int64          `json:"seen"`
	SessionCWD          map[string]string         `json:"sessionCwd"`
	SessionAgent        map[string]string         `json:"sessionAgent"`
	SessionSettings     map[string]string         `json:"sessionSettings"`
	Presence            int                       `json:"presence"`
	Context             *Context                  `json:"context,omitempty"`
}

func Open(path string) (*Store, error) {
	s := &Store{File: path}
	b, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	if len(b) > 0 {
		// Node's older state used handled[session] as a numeric high-water mark.
		// Convert that format before decoding the typed Go representation.
		var fields map[string]json.RawMessage
		if err = json.Unmarshal(b, &fields); err != nil {
			return nil, err
		}
		// Keep optional Node state (routes or future extensions) through a Go save.
		s.extra = make(map[string]json.RawMessage)
		for k, v := range fields {
			switch k {
			case "lastId", "sessions", "handled", "seen", "sessionCwd", "sessionAgent", "sessionSettings", "presence", "context", "contextRevisions", "settingResults", "map", "pendingReplies", "lastContextReplies", "providerInvocations":
			default:
				s.extra[k] = v
			}
		}
		handled := fields["handled"]
		delete(fields, "handled")
		base, err := json.Marshal(fields)
		if err != nil {
			return nil, err
		}
		if err = json.Unmarshal(base, s); err != nil {
			return nil, err
		}
		s.Handled = make(map[string]map[string]int)
		var raw map[string]json.RawMessage
		if len(handled) > 0 {
			if err = json.Unmarshal(handled, &raw); err != nil {
				return nil, err
			}
		}
		for token, v := range raw {
			if len(v) > 0 && v[0] == '{' {
				var m map[string]int
				if err = json.Unmarshal(v, &m); err != nil {
					return nil, err
				}
				s.Handled[token] = m
				continue
			}
			var n int
			if err = json.Unmarshal(v, &n); err != nil {
				return nil, err
			}
			m := map[string]int{}
			for offset := 0; offset < min(1000, n); offset++ {
				m[strconv.Itoa(n-offset)] = 1
			}
			s.Handled[token] = m
		}
	}
	if s.Sessions == nil {
		s.Sessions = map[string]string{}
	}
	if s.Handled == nil {
		s.Handled = map[string]map[string]int{}
	}
	if s.Seen == nil {
		s.Seen = map[string]int64{}
	}
	if s.SessionCWD == nil {
		s.SessionCWD = map[string]string{}
	}
	if s.SessionAgent == nil {
		s.SessionAgent = map[string]string{}
	}
	if s.SessionSettings == nil {
		s.SessionSettings = map[string]string{}
	}
	if s.Receipts == nil {
		s.Receipts = make(map[string]Receipt)
	}
	return s, nil
}
func (s *Store) Save() error { s.Lock(); defer s.Unlock(); return s.saveLocked() }
func (s *Store) saveLocked() error {
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if len(s.extra) > 0 {
		var merged map[string]json.RawMessage
		if err := json.Unmarshal(b, &merged); err != nil {
			return err
		}
		for k, v := range s.extra {
			if _, ok := merged[k]; !ok {
				merged[k] = v
			}
		}
		b, err = json.MarshalIndent(merged, "", "  ")
		if err != nil {
			return err
		}
	}
	return transport.AtomicWrite(s.File, append(b, '\n'))
}
func (s *Store) SeenJob(j protocol.Job) bool {
	s.Lock()
	defer s.Unlock()
	if h := s.Handled[j.Session]; h != nil {
		return h[strconv.Itoa(j.ID)] != 0
	}
	return j.Session == "" && j.ID <= s.LastID
}
func (s *Store) Mark(j protocol.Job) error {
	s.Lock()
	defer s.Unlock()
	s.markLocked(j)
	s.clearInvocationLocked(j)
	return s.saveLocked()
}

// Commit only the identity immediately before starting a v2 provider. Its
// dedup marker is readable by legacy engines during a mixed-client handoff.
func (s *Store) BeginInvocation(j protocol.Job) (bool, error) {
	s.Lock()
	defer s.Unlock()
	if s.Handled[j.Session][strconv.Itoa(j.ID)] != 0 {
		return false, nil
	}
	s.markLocked(j)
	if s.ProviderInvocations == nil {
		s.ProviderInvocations = make(map[string]Invocation)
	}
	s.ProviderInvocations[protocol.ChatKey(j)] = Invocation{j.Session, j.Chat, j.ID}
	if err := s.saveLocked(); err != nil {
		return false, err
	}
	return true, nil
}

func (s *Store) clearInvocationLocked(j protocol.Job) {
	key := protocol.ChatKey(j)
	if marker, ok := s.ProviderInvocations[key]; ok && marker.ID == j.ID {
		delete(s.ProviderInvocations, key)
	}
}

// The previous process cannot know whether an interrupted CLI reached its
// external provider. Complete the original ID with an actionable error.
func (s *Store) RecoverInvocations() error {
	s.Lock()
	defer s.Unlock()
	if len(s.ProviderInvocations) == 0 {
		return nil
	}
	for _, marker := range s.ProviderInvocations {
		j := protocol.Job{Session: marker.Session, Chat: marker.Chat, ID: marker.ID}
		r := protocol.Reply{Chat: j.Chat, ID: j.ID, AddonSession: j.Session, Status: "error", Text: "The companion stopped during the provider request. Send the question again to retry."}
		s.queueTerminalLocked(j, r, true)
	}
	return s.saveLocked()
}
func (s *Store) markLocked(j protocol.Job) {
	h := s.Handled[j.Session]
	if h == nil {
		h = map[string]int{}
		s.Handled[j.Session] = h
	}
	h[strconv.Itoa(j.ID)] = 1
	if len(h) > 1000 {
		ids := make([]int, 0, len(h))
		for k := range h {
			n, _ := strconv.Atoi(k)
			ids = append(ids, n)
		}
		sort.Ints(ids)
		for i := 0; i < len(ids)-1000; i++ {
			delete(h, strconv.Itoa(ids[i]))
		}
	}
	if j.ID > s.LastID {
		s.LastID = j.ID
	}
	s.Seen[j.Session] = time.Now().UnixMilli()
}

// QueueReply commits the result and the deduplication marker together. The
// player may restart the client before every copy of Inbox.lua can be replaced.
func (s *Store) QueueReply(j protocol.Job, reply protocol.Reply) error {
	s.Lock()
	defer s.Unlock()
	s.queueTerminalLocked(j, reply, j.ContextText != nil && strings.HasPrefix(*j.ContextText, "AMCTX2 "))
	return s.saveLocked()
}

func (s *Store) queueTerminalLocked(j protocol.Job, reply protocol.Reply, retain bool) {
	s.markLocked(j)
	s.clearInvocationLocked(j)
	if s.PendingReplies == nil {
		s.PendingReplies = make(map[string]protocol.Reply)
	}
	s.PendingReplies[protocol.ChatKey(j)] = reply
	// The v2 sender may retry after a lost ACK and companion restart. Restore
	// the original terminal, never a new execution or a fabricated cache ACK.
	if retain {
		if s.LastContextReplies == nil {
			s.LastContextReplies = make(map[string]protocol.Reply)
		}
		key := protocol.ChatKey(j)
		if _, exists := s.LastContextReplies[key]; !exists && len(s.LastContextReplies) >= 30 {
			var oldest string
			for k, r := range s.LastContextReplies {
				if oldest == "" || s.Seen[r.AddonSession] < s.Seen[s.LastContextReplies[oldest].AddonSession] {
					oldest = k
				}
			}
			delete(s.LastContextReplies, oldest)
		}
		s.LastContextReplies[key] = reply
	}
}

func (s *Store) CompletedContextReply(j protocol.Job) (protocol.Reply, bool) {
	s.Lock()
	defer s.Unlock()
	r, ok := s.LastContextReplies[protocol.ChatKey(j)]
	return r, ok && r.ID == j.ID && r.AddonSession == j.Session && s.ContextRevisions[j.Session] <= j.ID
}

func (s *Store) UndeliveredReplies() map[string]protocol.Reply {
	s.Lock()
	defer s.Unlock()
	if len(s.PendingReplies) == 0 {
		return nil
	}
	snapshot := make(map[string]protocol.Reply, len(s.PendingReplies))
	for k, reply := range s.PendingReplies {
		snapshot[k] = reply
	}
	return snapshot
}

func (s *Store) DropPendingReply(key string, id int) error {
	s.Lock()
	defer s.Unlock()
	reply, ok := s.PendingReplies[key]
	if !ok || reply.ID != id {
		return nil
	}
	delete(s.PendingReplies, key)
	if err := s.saveLocked(); err != nil {
		s.PendingReplies[key] = reply
		return err
	}
	return nil
}
func (s *Store) Forget(j protocol.Job) error {
	s.Lock()
	defer s.Unlock()
	delete(s.PendingReplies, protocol.ChatKey(j))
	delete(s.LastContextReplies, protocol.ChatKey(j))
	delete(s.ProviderInvocations, protocol.ChatKey(j))
	delete(s.Sessions, protocol.SessionKey(j))
	delete(s.Sessions, protocol.ChatKey(j))
	delete(s.SessionCWD, protocol.SessionKey(j))
	delete(s.SessionAgent, protocol.SessionKey(j))
	delete(s.SessionSettings, protocol.SessionKey(j))
	return s.saveLocked()
}
func (s *Store) SetContext(j protocol.Job) error {
	if j.ContextText == nil {
		return nil
	}
	s.Lock()
	defer s.Unlock()
	if s.ContextRevisions[j.Session] > j.ID {
		return nil
	}
	text := protocol.NormalizeGameContext(*j.ContextText)
	if s.ContextRevisions == nil {
		s.ContextRevisions = make(map[string]int)
	}
	s.ContextRevisions[j.Session] = j.ID
	if text == "" {
		s.Context = nil
	} else {
		s.Context = &Context{Session: j.Session, Text: text, ID: j.ID}
	}
	return s.saveLocked()
}
func (s *Store) Prune(now time.Time) error {
	s.Lock()
	defer s.Unlock()
	cutoff := now.Add(-30 * 24 * time.Hour).UnixMilli()
	changed := false
	for token := range s.Handled {
		if token == "" {
			continue
		}
		if ts := s.Seen[token]; ts == 0 {
			changed = true
			s.Seen[token] = now.UnixMilli()
		} else if ts < cutoff {
			changed = true
			delete(s.Handled, token)
			delete(s.Seen, token)
			delete(s.ContextRevisions, token)
			if s.Context != nil && s.Context.Session == token {
				s.Context = nil
			}
		}
	}
	for token, ts := range s.Seen {
		if _, ok := s.Handled[token]; !ok && ts < cutoff {
			delete(s.Seen, token)
			changed = true
		}
	}
	for key, marker := range s.ProviderInvocations {
		if s.Seen[marker.Session] == 0 {
			delete(s.ProviderInvocations, key)
			changed = true
		}
	}
	for key, reply := range s.LastContextReplies {
		if s.Seen[reply.AddonSession] == 0 {
			delete(s.LastContextReplies, key)
			changed = true
		}
	}
	if !changed {
		return nil
	}
	return s.saveLocked()
}
func (s *Store) GetSession(j protocol.Job, agent, cwd, settings string) (string, error) {
	s.Lock()
	defer s.Unlock()
	key := protocol.SessionKey(j)
	old := s.SessionSettings[key]
	prevAgent := s.SessionAgent[key]
	if prevAgent == "" && s.Sessions[key] != "" {
		prevAgent = "claude"
	}
	prevCwd := s.SessionCWD[key]
	same := filepath.Clean(prevCwd) == filepath.Clean(cwd)
	if runtime.GOOS == "windows" {
		same = strings.EqualFold(filepath.Clean(prevCwd), filepath.Clean(cwd))
	}
	if j.NewSession || (old != "" && old != settings) || (prevAgent != "" && prevAgent != agent) || (prevCwd != "" && !same) {
		delete(s.Sessions, key)
		delete(s.Sessions, protocol.ChatKey(j))
	}
	s.SessionSettings[key] = settings
	resume := s.Sessions[key]
	if resume == "" {
		resume = s.Sessions[protocol.ChatKey(j)]
	}
	return resume, s.saveLocked()
}
func (s *Store) SaveSession(j protocol.Job, id, agent, cwd string) error {
	if id == "" {
		return nil
	}
	s.Lock()
	defer s.Unlock()
	key := protocol.SessionKey(j)
	s.Sessions[key] = id
	s.SessionAgent[key] = agent
	s.SessionCWD[key] = cwd
	return s.saveLocked()
}

// ContextText returns a snapshot safe to read while the capture loop updates it.
func (s *Store) ContextText() string {
	s.Lock()
	defer s.Unlock()
	if s.Context == nil {
		return ""
	}
	return s.Context.Text
}

func (s *Store) ContextAhead(session string, id int) bool {
	s.Lock()
	defer s.Unlock()
	return s.ContextRevisions[session] > id
}

// SessionContext reads only the originating client; older queued work cannot
// borrow observations collected by a newer request.
func (s *Store) SessionContext(session string, id int) string {
	s.Lock()
	defer s.Unlock()
	if session == "" || s.Context == nil || s.Context.Session != session || s.Context.ID > id {
		return ""
	}
	return s.Context.Text
}

func (s *Store) SetPresence(n int) error {
	s.Lock()
	defer s.Unlock()
	s.Presence = n
	return s.saveLocked()
}
