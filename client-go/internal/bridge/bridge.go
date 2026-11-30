// Package bridge connects the AzerMind addon transport to headless agent CLIs.
package bridge

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/agents"
	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/config"
	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/gamecontext"
	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/knowledge"
	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/models"
	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/protocol"
	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/state"
	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/transport"
)

type running struct {
	job    protocol.Job
	cancel context.CancelFunc
}
type Client struct {
	submitMu       sync.Mutex // serialize receipt, context admission and dedup across capture and reload
	deliveryMu     sync.Mutex
	finalMu        sync.Mutex
	failed         bool
	modelCatalog   *models.Catalog
	transcripts    *state.Transcripts
	settingsMu     sync.Mutex
	pendingRefresh map[string]bool
	lifetime       context.Context
	stop           context.CancelFunc
	closed         bool
	outbox         transport.OutboxReader
	catalogOnce    sync.Once
	catalog        *knowledge.Catalog
	Config         config.Config
	BridgeDir      string
	DefaultCWD     string
	Publisher      *transport.Publisher
	State          *state.Store
	contexts       *gamecontext.Cache
	mu             sync.Mutex
	active         map[string]running
	queued         map[string]protocol.Job
	queueOrder     []string
	work           sync.WaitGroup
	progress       map[string]time.Time
}

func New(c config.Config, bridgeDir, cwd string) (*Client, error) {
	if c.MaxParallel <= 0 {
		c.MaxParallel = 3
	}
	s, err := state.Open(filepath.Join(bridgeDir, "state.json"))
	if err != nil {
		return nil, err
	}
	if err := s.Prune(time.Now()); err != nil {
		return nil, err
	}
	if err := s.RecoverInvocations(); err != nil {
		return nil, err
	}
	transcripts, err := state.OpenTranscripts(filepath.Join(bridgeDir, "transcripts.json"))
	if err != nil {
		return nil, err
	}
	mc := models.Open(filepath.Join(bridgeDir, "model-catalog-cache.json"))
	settings, codex := mc.Snapshot(c)
	if c.Agents == nil {
		c.Agents = map[string]agents.Config{}
	}
	lifetime, stop := context.WithCancel(context.Background())
	opts := protocol.LuaOptions{CWD: cwd, Agent: c.Agent, Agents: agents.Names, AIDefaults: protocol.Defaults{Agent: c.Agent, Model: c.Agents[c.Agent].Model, Reasoning: c.Agents[c.Agent].Reasoning}, AgentSettings: settings, CodexModels: codex}
	publisher := transport.NewPublisher(c.Transport(), opts)
	publisher.Presence = s.Presence
	publisher.Opts.Map = s.Map
	publisher.Opts.MapExpires = time.Now().Add(3 * time.Minute)
	return &Client{modelCatalog: mc, transcripts: transcripts, lifetime: lifetime, stop: stop, pendingRefresh: map[string]bool{}, Config: c, BridgeDir: bridgeDir, DefaultCWD: cwd, State: s, contexts: gamecontext.New(), Publisher: publisher, active: map[string]running{}, queued: map[string]protocol.Job{}, progress: map[string]time.Time{}}, nil
}
func (c *Client) Submit(j protocol.Job) {
	if j.Benchmark {
		j.ReceivedAtMS = time.Now().UnixMilli()
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	c.work.Add(1)
	c.mu.Unlock()
	defer c.work.Done()
	c.submitMu.Lock()
	defer c.submitMu.Unlock()
	if j.Cancel > 0 {
		c.cancel(j)
		return
	}
	if j.Settings {
		c.settings(j)
		return
	}
	v2 := j.ContextText != nil && strings.HasPrefix(*j.ContextText, gamecontext.PrefixV2)
	if v2 {
		if receipt, ok := c.Publisher.Accepted(j); ok {
			if receipt.ContextDigest == admission(j, "ack", false).ContextDigest {
				c.sendReceipt(receipt)
			} else if j.Via == "reload" {
				// The recovery outbox can hold a full snapshot for the
				// same pixel delta. Confirm delivery, not unseen contents.
				c.sendReceipt(admission(j, "ack", false))
			}
			return
		}
		// A slow/queued job can outlive the bounded receipt snapshot. Its
		// admitted payload remains authoritative even after newer revisions.
		key := protocol.ChatKey(j)
		c.mu.Lock()
		pending, found := c.queued[fmt.Sprintf("%s/%d", key, j.ID)]
		if active, ok := c.active[key]; ok && active.job.ID == j.ID {
			pending, found = active.job, true
		}
		c.mu.Unlock()
		if found {
			if pending.ContextText != nil && *pending.ContextText == *j.ContextText {
				c.sendReceipt(admission(pending, "ack", c.sharing()))
			} else if j.Via == "reload" {
				c.sendReceipt(admission(j, "ack", false))
			}
			return
		}
	}
	if c.State.SeenJob(j) {
		if v2 {
			// A completed job may be replayed from disk after a companion
			// restart. Its execution is durable, its context cache isn't.
			if terminal, ok := c.State.CompletedContextReply(j); ok {
				c.deliveryMu.Lock()
				c.deliverTerminal(protocol.ChatKey(j), terminal)
				c.deliveryMu.Unlock()
			}
			c.sendReceipt(admission(j, "ack", false))
		}
		if j.Hello && !v2 {
			_ = c.Publisher.Publish("context:"+j.Session, protocol.Reply{Chat: j.Chat, ID: j.ID, Status: "hello-ack", Session: j.Session})
		}
		if j.Forget {
			_ = c.Publisher.Publish(protocol.ChatKey(j), protocol.Reply{Chat: j.Chat, ID: j.ID, Status: "ack", Session: j.Session})
		}
		return
	}
	if v2 {
		switch c.applyV2(&j) {
		case gamecontext.NeedFull:
			c.sendReceipt(admission(j, "context-resync", false))
			return
		case gamecontext.Obsolete:
			r := admission(j, "context-obsolete", false)
			if !j.Hello {
				r.Status, r.AddonSession = "error", j.Session
				r.Text = "This character snapshot is no longer valid. Send the question again to refresh it."
			}
			// Store this rejection beside the current chat result. Late
			// requests must not overwrite a newer successful reply.
			c.sendReceipt(r)
			return
		}
	} else if j.ContextText != nil {
		if err := c.applyContext(j); err != nil {
			fmt.Fprintln(os.Stderr, "Could not persist game context. Check the data directory permissions.")
		}
	}
	if j.Forget {
		c.forget(j)
		c.deliveryMu.Lock()
		_ = c.State.Forget(j)
		c.deliveryMu.Unlock()
		_ = c.State.Mark(j)
		_ = c.Publisher.Signal("ack", j.ID, true)
		_ = c.Publisher.Publish(protocol.ChatKey(j), protocol.Reply{Chat: j.Chat, ID: j.ID, Status: "ack", Session: j.Session})
		return
	}
	if j.Hello {
		c.offerRestore(j)
		c.Publisher.Mu.Lock()
		c.Publisher.Opts.MapExpires = time.Now().Add(3 * time.Minute)
		c.Publisher.Mu.Unlock()
		_ = c.State.Mark(j)
		if v2 {
			c.sendReceipt(admission(j, "ack", c.sharing()))
			return
		}
		_ = c.Publisher.Signal("ack", j.ID, true)
		_ = c.Publisher.Publish("context:"+j.Session, protocol.Reply{Chat: j.Chat, ID: j.ID, Status: "hello-ack", Session: j.Session})
		return
	}
	key := protocol.ChatKey(j)
	c.mu.Lock()
	if c.closed || c.State.SeenJob(j) {
		c.mu.Unlock()
		return
	}
	if r, exists := c.active[key]; exists && r.job.ID == j.ID {
		c.mu.Unlock()
		return
	}
	queueKey := fmt.Sprintf("%s/%d", key, j.ID)
	if _, exists := c.queued[queueKey]; exists {
		c.mu.Unlock()
		return
	}
	if len(c.active) >= c.Config.MaxParallel || c.active[key].cancel != nil {
		c.queueOrder = append(c.queueOrder, queueKey)
		c.queued[queueKey] = j
		if v2 {
			c.sendReceipt(admission(j, "ack", c.sharing()))
		}
		c.mu.Unlock()
		return
	}
	if v2 {
		c.sendReceipt(admission(j, "ack", c.sharing()))
	}
	c.startLocked(key, j)
	c.mu.Unlock()
}
func (c *Client) startLocked(key string, j protocol.Job) {
	ctx, cancel := context.WithCancel(c.lifetime)
	c.active[key] = running{job: j, cancel: cancel}
	c.work.Add(1)
	go func() { defer c.work.Done(); defer cancel(); c.run(ctx, j); c.complete(key, j.ID) }()
}
func (c *Client) complete(key string, id int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if r, ok := c.active[key]; ok && r.job.ID == id {
		delete(c.active, key)
	}
	if c.closed || len(c.active) >= c.Config.MaxParallel {
		return
	}
	remaining := c.queueOrder[:0]
	for _, k := range c.queueOrder {
		j, ok := c.queued[k]
		if !ok {
			continue
		}
		if len(c.active) < c.Config.MaxParallel {
			chat := protocol.ChatKey(j)
			if _, busy := c.active[chat]; !busy {
				delete(c.queued, k)
				c.startLocked(chat, j)
				continue
			}
		}
		remaining = append(remaining, k)
	}
	c.queueOrder = remaining
}
func (c *Client) Wait() {
	for {
		c.work.Wait()
		c.mu.Lock()
		idle := len(c.active) == 0 && len(c.queued) == 0
		c.mu.Unlock()
		if idle {
			return
		}
	}
}
func (c *Client) cancel(j protocol.Job) {
	c.finalMu.Lock()
	defer c.finalMu.Unlock()
	_ = c.State.Mark(protocol.Job{Session: j.Session, Chat: j.Chat, ID: j.Cancel})
	key := protocol.ChatKey(j)
	c.deliveryMu.Lock()
	_ = c.State.DropPendingReply(key, j.Cancel)
	c.Publisher.Discard(key, j.Cancel)
	c.deliveryMu.Unlock()
	c.mu.Lock()
	delete(c.queued, fmt.Sprintf("%s/%d", key, j.Cancel))
	if r, ok := c.active[key]; ok && r.job.ID == j.Cancel {
		r.cancel()
	}
	c.mu.Unlock()
	_ = c.Publisher.Publish("control:"+key, protocol.Reply{Chat: j.Chat, ID: j.ID, Status: "cancel-ack", Session: j.Session})
}
func (c *Client) publish(j protocol.Job, status, text, session, agent string, denied []string, urgent bool) {
	key := protocol.ChatKey(j)
	now := time.Now()
	c.mu.Lock()
	if !urgent && now.Sub(c.progress[key]) < time.Duration(c.Config.ProgressWriteMs)*time.Millisecond {
		c.mu.Unlock()
		return
	}
	c.progress[key] = now
	c.mu.Unlock()
	summary := ""
	var macros []protocol.Macro
	if status == "done" {
		summary = protocol.WithoutMacros(splitSummary(text))
		text, macros = protocol.ExtractMacros(text)
	}
	j.Agent = agent
	if status == "done" {
		_ = c.transcripts.Note(j, "assistant", text)
	} else if status == "error" {
		_ = c.transcripts.Note(j, "system", "Bridge error: "+text)
	}
	reply := protocol.Reply{Chat: j.Chat, ID: j.ID, Status: status, Text: text, CWD: j.CWD, Session: session, AddonSession: j.Session, Agent: agent, Summary: summary, Denied: denied, Macros: macros, ProviderMS: j.ProviderMS}
	if status == "done" || status == "error" {
		if j.Benchmark {
			reply.ReceivedAtMS = j.ReceivedAtMS
			reply.ReadyAtMS = time.Now().UnixMilli()
		}
		c.deliveryMu.Lock()
		defer c.deliveryMu.Unlock()
		if c.State.QueueReply(j, reply) == nil {
			c.deliverTerminal(key, reply)
		}
		return
	}
	_ = c.Publisher.Publish(key, reply)
}
func (c *Client) run(ctx context.Context, j protocol.Job) {
	if !c.sharing() {
		j.Text = withoutObservations(j.Text)
	}
	j.CWD = protocol.ResolveCWD(j.CWD, c.DefaultCWD)
	_ = c.Publisher.Signal("sig", j.ID, false)
	_ = c.Publisher.ResetBeats(j.ID)
	if j.ContextText == nil || !strings.HasPrefix(*j.ContextText, gamecontext.PrefixV2) {
		_ = c.Publisher.Signal("ack", j.ID, true)
	}
	finish := func(status, text, session, agent string, denied []string) {
		if status == "error" {
			c.mu.Lock()
			c.failed = true
			c.mu.Unlock()
		}
		c.publish(j, status, text, session, agent, denied, true)
	}
	if c.contextSuperseded(j) {
		finish("error", "Character context changed before the request started. Send the question again to refresh it.", "", j.Agent, nil)
		return
	}
	c.mu.Lock()
	if ctx.Err() != nil {
		c.mu.Unlock()
		return
	}
	c.offerRestore(j)
	_ = c.transcripts.Note(j, "user", withoutObservations(j.Text))
	c.mu.Unlock()
	if text, ok := c.toolCommand(j); ok {
		finish("done", text, "", j.Agent, nil)
		return
	}
	if info, err := os.Stat(j.CWD); err != nil || !info.IsDir() {
		finish("error", fmt.Sprintf("Folder does not exist: %s. Use /azermind cd <folder>.", j.CWD), "", j.Agent, nil)
		return
	}
	current := c.configSnapshot()
	agent := strings.ToLower(j.Agent)
	if agent == "" {
		agent = current.Agent
	}
	if !agents.IsAgent(agent) {
		finish("error", "Unknown agent: "+agent, "", agent, nil)
		return
	}
	if len(j.Allow) > 0 {
		if err := c.allowPreviouslyDenied(j, agent); err != nil {
			finish("error", err.Error(), "", agent, nil)
			return
		}
		current = c.configSnapshot()
	}
	cfg := current.Agents[agent]
	if j.Model != "" {
		cfg.Model = j.Model
		cfg.Reasoning = ""
	}
	if j.Reasoning != "" {
		cfg.Reasoning = j.Reasoning
	}
	choices, _ := c.modelCatalog.Snapshot(current)
	if err := models.Validate(agent, cfg.Model, cfg.Reasoning, choices); err != nil {
		finish("error", err.Error(), "", agent, nil)
		return
	}
	cfg.ReasoningSupported = choices[agent].EffortFlag
	keyParts := []any{cfg.Model, cfg.Reasoning, j.Session, c.sharing()}
	if policy := c.contextPolicy(j); policy != "off" && policy != j.Session+"/legacy" {
		keyParts = append(keyParts, policy)
	}
	settingsJSON, _ := json.Marshal(keyParts)
	settings := string(settingsJSON)
	resume, err := c.State.GetSession(j, agent, j.CWD, settings)
	if err != nil {
		finish("error", "State error: "+err.Error(), "", agent, nil)
		return
	}
	ctxText := c.contextPrompt(j, resume != "")
	primer := ""
	if c.Config.PrimerFile != "" && ctxText != "" {
		p := packagedPrimer(c.BridgeDir, c.Config.PrimerFile)
		if b, err := os.ReadFile(p); err == nil {
			primer = string(b)
		}
	}
	prompt := systemPrompt(ctxText, primer)
	request := agents.Request{Agent: agent, CWD: j.CWD, Prompt: researchPrompt(ctxText, c.questionWithEvidence(j)), System: prompt, SystemShort: systemPrompt(ctxText, ""), Resume: resume, Timeout: time.Duration(c.Config.TimeoutMs) * time.Millisecond, Config: cfg}
	request.MapFile = c.createMapFile()
	if request.MapFile != "" {
		defer os.Remove(request.MapFile)
	}
	_ = c.Publisher.Publish(protocol.ChatKey(j), protocol.Reply{Chat: j.Chat, ID: j.ID, Status: "working", Text: "thinking...", CWD: j.CWD, Session: resume, AddonSession: j.Session, Agent: agent})
	if agent == "hermes" {
		c.publish(j, "working", "Hermes is working (no live progress).", resume, agent, nil, true)
	}
	stopBeats := make(chan struct{})
	beatsStopped := make(chan struct{})
	defer func() { close(stopBeats); <-beatsStopped }()
	go func() {
		defer close(beatsStopped)
		tick := time.NewTicker(45 * time.Second)
		defer tick.Stop()
		for {
			select {
			case <-stopBeats:
				return
			case <-ctx.Done():
				return
			case <-tick.C:
				_ = c.Publisher.Beat(j.ID)
			}
		}
	}()
	var last []string
	closeTools := c.startTools(ctx, j, &request)
	if closeTools != nil {
		defer closeTools()
	}
	if j.ContextText != nil && strings.HasPrefix(*j.ContextText, gamecontext.PrefixV2) {
		if ctx.Err() != nil {
			return
		}
		start, err := c.State.BeginInvocation(j)
		if err != nil {
			finish("error", "Could not save the request before contacting the provider. Check the companion data directory and send the question again.", "", agent, nil)
			return
		}
		if !start {
			return
		}
	}
	var providerStart time.Time
	if j.Benchmark {
		providerStart = time.Now()
	}
	result, err := agents.Run(ctx, request, func(line string) {
		last = append(last, line)
		if len(last) > 10 {
			last = last[len(last)-10:]
		}
		_ = c.Publisher.Beat(j.ID)
		c.publish(j, "working", strings.Join(last, "\n"), resume, agent, nil, false)
	})
	if j.Benchmark {
		providerMS := time.Since(providerStart).Milliseconds()
		j.ProviderMS = &providerMS
	}
	c.finalMu.Lock()
	defer c.finalMu.Unlock()
	if ctx.Err() == context.Canceled {
		return
	}
	if err != nil {
		finish("error", err.Error(), resume, agent, nil)
		return
	}
	if result.Session != "" {
		_ = c.State.SaveSession(j, result.Session, agent, j.CWD)
	}
	text := c.applyRouteReply(result.Text, request.MapFile)
	if len(result.Notes) > 0 {
		text += "\n\n[bridge] " + strings.Join(result.Notes, "\n\n[bridge] ")
	}
	status := "done"
	if result.Error {
		status = "error"
	}
	finish(status, text, result.Session, agent, result.Denied)
}

func (c *Client) PollSavedVariables() {
	c.retryTerminalReplies()
	c.outbox.Poll(c.Config.SavedVariablesFile, c.Config.AddonDir, c.Submit)
}
func (c *Client) RunCapture(ctx context.Context) {
	transport.RunCapture(ctx, c.Config.Capture, CaptureDirectory(c.BridgeDir), c.Config.AddonDir, c.Submit)
}
func (c *Client) Run(ctx context.Context) {
	defer c.Close()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	c.work.Add(1)
	c.mu.Unlock()
	go func() {
		defer c.work.Done()
		c.modelCatalog.Refresh(ctx, c.configSnapshot())
		if ctx.Err() == nil {
			c.settingsMu.Lock()
			c.advertiseSettings()
			c.settingsMu.Unlock()
		}
	}()
	stop := context.AfterFunc(c.lifetime, cancel)
	defer stop()
	c.PollSavedVariables()
	presence := time.Duration(c.Config.PresenceIntervalMs) * time.Millisecond
	poll := time.Duration(c.Config.PollMs) * time.Millisecond
	captureDone := make(chan struct{})
	go func() { defer close(captureDone); c.RunCapture(ctx) }()
	defer func() { <-captureDone }()
	tick := time.NewTicker(poll)
	defer tick.Stop()
	beats := time.NewTicker(presence)
	defer beats.Stop()
	_ = c.Publisher.PresenceBeat()
	_ = c.State.SetPresence(c.Publisher.Presence)
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			c.PollSavedVariables()
		case <-beats.C:
			_ = c.Publisher.PresenceBeat()
			_ = c.State.SetPresence(c.Publisher.Presence)
		}
	}
}

func (c *Client) Close() {
	c.mu.Lock()
	c.closed = true
	c.stop()
	c.queueOrder = nil
	clear(c.queued)
	c.mu.Unlock()
	c.work.Wait()
}
func (c *Client) offerRestore(j protocol.Job) {
	c.Publisher.Mu.Lock()
	defer c.Publisher.Mu.Unlock()
	r, err := c.transcripts.Offer(j)
	if err == nil && r != nil {
		c.Publisher.Opts.Restore = r
	}
}
func (c *Client) forget(j protocol.Job) {
	c.finalMu.Lock()
	defer c.finalMu.Unlock()
	c.mu.Lock()
	key := protocol.ChatKey(j)
	if current, ok := c.active[key]; ok {
		current.cancel()
		_ = c.State.Mark(current.job)
	}
	for queueKey, q := range c.queued {
		if protocol.ChatKey(q) == key {
			_ = c.State.Mark(q)
			delete(c.queued, queueKey)
		}
	}
	c.mu.Unlock()
	c.Publisher.Mu.Lock()
	defer c.Publisher.Mu.Unlock()
	_ = c.transcripts.Forget(j.Chat)
	if r := c.Publisher.Opts.Restore; r != nil {
		keep := r.Chats[:0]
		for _, chat := range r.Chats {
			if chat.ID != j.Chat {
				keep = append(keep, chat)
			}
		}
		r.Chats = keep
	}
}

func (c *Client) Failed() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.failed || len(c.State.UndeliveredReplies()) > 0
}
