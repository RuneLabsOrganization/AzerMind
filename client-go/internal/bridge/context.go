package bridge

import (
	"crypto/sha256"
	"fmt"
	"os"
	"strings"
	"time"
	"unicode"

	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/gamecontext"
	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/protocol"
)

func (c *Client) sharing() bool { return c.Config.GameContext == nil || *c.Config.GameContext }

func admission(j protocol.Job, status string, applied bool) protocol.Reply {
	r := protocol.Reply{Session: j.Session, Chat: j.Chat, ID: j.ID, Status: status, ContextApplied: &applied}
	if j.ContextText != nil {
		r.ContextDigest = sha256.Sum256([]byte(*j.ContextText))
	}
	if j.Benchmark {
		r.ReceivedAtMS, r.AckReadyAtMS = j.ReceivedAtMS, time.Now().UnixMilli()
	}
	return r
}

func (c *Client) sendReceipt(r protocol.Reply) {
	if err := c.Publisher.PublishReceipt(r); err != nil {
		fmt.Fprintf(os.Stderr, "Could not publish %s for request %d. Retrying on replay.\n", r.Status, r.ID)
	}
}

func (c *Client) applyV2(j *protocol.Job) gamecontext.Admission {
	if c.State.ContextAhead(j.Session, j.ID) {
		return gamecontext.Obsolete
	}
	if c.sharing() {
		evidence, result := c.contexts.AdmitV2(j.Session, j.ID, *j.ContextText)
		if result != gamecontext.Applied {
			return result
		}
		j.Evidence = evidence
	} else {
		c.contexts.Apply(j.Session, j.ID, "")
	}
	// Remove any previous plaintext context from durable legacy state.
	empty := ""
	metadata := *j
	metadata.ContextText = &empty
	if err := c.State.SetContext(metadata); err != nil {
		fmt.Fprintln(os.Stderr, "Could not clear legacy game context. Check the data directory permissions.")
		return gamecontext.Obsolete
	}
	return gamecontext.Applied
}

func (c *Client) questionWithEvidence(j protocol.Job) string {
	if j.Evidence != "" && c.sharing() && !c.contextSuperseded(j) {
		return j.Text + j.Evidence
	}
	return j.Text
}

func (c *Client) applyContext(j protocol.Job) error {
	wire := *j.ContextText
	if !c.sharing() {
		wire = ""
	}
	c.contexts.Apply(j.Session, j.ID, wire)
	// Structured snapshots are memory-only. Clear any older plain-text copy.
	if strings.HasPrefix(wire, "AMCTX") {
		wire = ""
	}
	j.ContextText = &wire
	return c.State.SetContext(j)
}

func (c *Client) ContextView(session string) gamecontext.View {
	if !c.sharing() || c.contexts == nil {
		return gamecontext.Denied()
	}
	return c.contexts.Bind(session)
}

func (c *Client) ContextForJob(j protocol.Job) gamecontext.View {
	if !c.sharing() || c.contexts == nil {
		return gamecontext.Denied()
	}
	return c.contexts.ForJob(j.Session, j.ContextText)
}

func (c *Client) contextPolicy(j protocol.Job) string {
	if !c.sharing() {
		return "off"
	}
	return gamecontext.PolicyKey(j.Session, j.ContextText)
}

func (c *Client) contextSuperseded(j protocol.Job) bool {
	if !c.sharing() {
		return false
	}
	if j.ContextText != nil && strings.HasPrefix(*j.ContextText, "AMCTX") {
		return !c.contexts.Matches(j.Session, *j.ContextText)
	}
	return c.State.ContextAhead(j.Session, j.ID)
}

func questionTopic(text string) string {
	question, _, _ := strings.Cut(withoutObservations(text), "\n\n--- Linked from the game ---")
	return question
}

func asksForUpdate(question string) bool {
	words := strings.FieldsFunc(strings.ToLower(question), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	switch strings.Join(words, " ") {
	case "e agora", "agora", "and now", "what about now", "how about now", "now", "y ahora", "ahora":
		return true
	}
	return false
}

func (c *Client) contextPrompt(j protocol.Job, resumed bool) string {
	if !c.sharing() {
		return ""
	}
	if j.ContextText != nil && strings.HasPrefix(*j.ContextText, "AMCTX") {
		question := questionTopic(j.Text)
		if resumed && asksForUpdate(question) {
			for _, previous := range c.transcripts.PreviousQuestions(j.Chat, j.ID) {
				if topic := questionTopic(previous); !asksForUpdate(topic) {
					question = topic
					break
				}
			}
		}
		return gamecontext.Select(c.ContextForJob(j), question)
	}
	return c.State.SessionContext(j.Session, j.ID)
}

// Automatically attached evidence follows the player's request. Retain their
// own explicit links/text when the bridge disables all game sharing.
func withoutObservations(text string) string {
	for _, prefix := range []string{"\n\n--- Addon gear observations ---", "\n\n--- Current action bars and keybinds (question-scoped snapshot) ---", "\n\n--- Route observations ---"} {
		if i := strings.Index(text, prefix); i >= 0 {
			text = text[:i]
		}
	}
	if !strings.Contains(text, "Cursor ") {
		return text
	}
	lines := strings.Split(text, "\n")
	kept := lines[:0]
	for _, line := range lines {
		kind, _, found := strings.Cut(line, ": [[")
		if found && (kind == "Cursor item" || kind == "Cursor quest" || kind == "Cursor spell" || kind == "Cursor npc") {
			continue
		}
		kept = append(kept, line)
	}
	return strings.Join(kept, "\n")
}
