package bridge

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/agents"
	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/config"
	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/models"
	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/protocol"
	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/state"
	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/transport"
)

// Provider maps and slices are immutable snapshots. A settings edit replaces
// the map so it cannot invalidate an ongoing run or discovery.
func (c *Client) configSnapshot() config.Config {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.Config
}

func (c *Client) settings(j protocol.Job) {
	c.settingsMu.Lock()
	defer c.settingsMu.Unlock()
	if receipt, exists := c.State.Receipt(j); exists {
		_ = c.Publisher.Publish("settings:"+protocol.ChatKey(j), receipt.Reply())
		return
	}
	var request struct {
		Action                  string
		Agent, Model, Reasoning *string
	}
	if err := json.Unmarshal([]byte(j.Text), &request); err != nil {
		c.settingReply(j, "settings-error", "Invalid settings JSON.")
		return
	}
	if request.Action == "refresh-models" {
		key := fmt.Sprintf("%s:%d", j.Session, j.ID)
		if c.pendingRefresh[key] {
			return
		}
		c.pendingRefresh[key] = true
		c.work.Add(1)
		go func() {
			defer c.work.Done()
			c.modelCatalog.Refresh(c.lifetime, c.configSnapshot())
			c.settingsMu.Lock()
			defer c.settingsMu.Unlock()
			delete(c.pendingRefresh, key)
			if c.lifetime.Err() != nil {
				return
			}
			c.advertiseSettings()
			c.settingReply(j, "models-refreshed", "Model choices refreshed.")
		}()
		return
	}
	if request.Agent == nil || request.Model == nil || request.Reasoning == nil {
		c.settingReply(j, "settings-error", "Invalid AI settings.")
		return
	}
	cfg := c.configSnapshot()
	choices, _ := c.modelCatalog.Snapshot(cfg)
	id, model, reasoning := *request.Agent, *request.Model, *request.Reasoning
	if err := models.Validate(id, model, reasoning, choices); err != nil {
		c.settingReply(j, "settings-error", err.Error())
		return
	}
	updated := cfg.Agents[id]
	updated.Model, updated.Reasoning = model, reasoning
	if err := c.updateProvider(id, updated, map[string]any{"model": model, "reasoning": reasoning}, true); err != nil {
		c.settingReply(j, "settings-error", "Could not save provider settings.")
		return
	}
	c.advertiseSettings()
	c.settingReply(j, "settings-saved", "Default settings saved.")
}
func (c *Client) settingReply(j protocol.Job, status, text string) {
	r := state.Receipt{Chat: j.Chat, ID: j.ID, Session: j.Session, Status: status, Text: text}
	_ = c.State.SaveReceipt(r)
	_ = c.Publisher.Publish("settings:"+protocol.ChatKey(j), r.Reply())
}

func (c *Client) advertiseSettings() {
	cfg := c.configSnapshot()
	settings, codex := c.modelCatalog.Snapshot(cfg)
	c.Publisher.Mu.Lock()
	defer c.Publisher.Mu.Unlock()
	c.Publisher.Opts.Agent = cfg.Agent
	c.Publisher.Opts.AgentSettings = settings
	c.Publisher.Opts.CodexModels = codex
	ac := cfg.Agents[cfg.Agent]
	c.Publisher.Opts.AIDefaults = protocol.Defaults{Agent: cfg.Agent, Model: ac.Model, Reasoning: ac.Reasoning}
}

func (c *Client) updateProvider(id string, ac agents.Config, changes map[string]any, selectAgent bool) error {
	cfg := c.configSnapshot()
	file := cfg.File
	if file == "" {
		file = filepath.Join(c.BridgeDir, "config.json")
	}
	b, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	var raw map[string]any
	if err = json.Unmarshal(b, &raw); err != nil {
		return err
	}
	if raw == nil {
		return fmt.Errorf("empty configuration")
	}
	providers, _ := raw["agents"].(map[string]any)
	if providers == nil {
		providers = map[string]any{}
	}
	own, _ := providers[id].(map[string]any)
	if own == nil {
		own = map[string]any{}
	}
	for k, v := range changes {
		own[k] = v
	}
	providers[id] = own
	raw["agents"] = providers
	if selectAgent {
		raw["agent"] = id
	}
	body, err := json.MarshalIndent(raw, "", "  ")
	if err != nil {
		return err
	}
	if err = transport.AtomicWrite(file, append(body, '\n')); err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if selectAgent {
		c.Config.Agent = id
	}
	all := make(map[string]agents.Config, len(cfg.Agents)+1)
	for k, v := range cfg.Agents {
		all[k] = v
	}
	all[id] = ac
	c.Config.Agents = all
	return nil
}

func (c *Client) allowPreviouslyDenied(j protocol.Job, id string) error {
	c.settingsMu.Lock()
	defer c.settingsMu.Unlock()
	ac := c.configSnapshot().Agents[id]
	c.Publisher.Mu.Lock()
	prev := c.Publisher.Live[protocol.ChatKey(j)]
	c.Publisher.Mu.Unlock()
	accepted := slices.Clone(ac.AllowedTools)
	for _, rule := range j.Allow {
		if slices.Contains(accepted, rule) {
			continue
		}
		if prev.Agent != id || !slices.Contains(prev.Denied, rule) {
			return fmt.Errorf("This permission does not match the previous reply. Retry the original request.")
		}
		accepted = append(accepted, rule)
	}
	if len(accepted) == len(ac.AllowedTools) {
		return nil
	}
	ac.AllowedTools = accepted
	return c.updateProvider(id, ac, map[string]any{"allowedTools": accepted}, false)
}
