package models

import (
	"context"
	"encoding/json"
	"os"
	"regexp"
	"sync"
	"time"

	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/agents"
	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/config"
	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/protocol"
	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/transport"
)

type discovery struct {
	Models     []protocol.Model `json:"models"`
	Status     string           `json:"status"`
	EffortFlag bool             `json:"effortFlag"`
	UpdatedAt  int64            `json:"updatedAt"`
}
type Catalog struct {
	mu      sync.Mutex
	refresh sync.Mutex
	file    string
	entries map[string]discovery
	last    time.Time
}

func Open(file string) *Catalog {
	c := &Catalog{file: file, entries: map[string]discovery{}}
	if info, err := os.Stat(file); err != nil || info.Size() > 512*1024 {
		return c
	}
	b, err := os.ReadFile(file)
	if err != nil {
		return c
	}
	var saved map[string]discovery
	if json.Unmarshal(b, &saved) != nil {
		return c
	}
	for k, d := range saved {
		if age := time.Since(time.UnixMilli(d.UpdatedAt)); agents.IsAgent(k) && age >= 0 && age < 7*24*time.Hour {
			d.Status = "cached"
			c.entries[k] = d
		}
	}
	return c
}
func (c *Catalog) Snapshot(cfg config.Config) (map[string]protocol.AgentSetting, []protocol.Model) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return snapshot(cfg, c.entries)
}

var effortOption = regexp.MustCompile(`(?:^|\s)--effort\b`)

func (c *Catalog) Refresh(ctx context.Context, cfg config.Config) {
	c.refresh.Lock()
	defer c.refresh.Unlock()
	if time.Since(c.last) < 10*time.Second {
		return
	}
	c.last = time.Now()
	results := make(chan struct {
		id string
		d  discovery
	}, len(agents.Names))
	for _, id := range agents.Names {
		go func(id string) {
			ac := cfg.Agents[id]
			d := discovery{Status: "compatibility", UpdatedAt: time.Now().UnixMilli()}
			if id == "codex" {
				d.Models = CodexCache()
				d.Status = "local"
				if len(d.Models) == 0 {
					d.Status = "unavailable"
				}
			} else if _, _, err := agents.Resolve(id, ac.Path); err != nil {
				d.Status = "not-installed"
			} else {
				probe := func(arg string) ([]byte, error) {
					p, cancel := context.WithTimeout(ctx, 3500*time.Millisecond)
					defer cancel()
					return agents.Probe(p, id, ac, arg)
				}
				if help, err := probe("--help"); err == nil {
					d.EffortFlag = effortOption.Match(help)
					if id == "grok" || id == "agy" {
						if raw, err := probe("models"); err == nil {
							d.Models = Parse(raw)
							if len(d.Models) > 0 {
								d.Status = "discovered"
							}
						}
					}
				}
			}
			results <- struct {
				id string
				d  discovery
			}{id, d}
		}(id)
	}
	next := map[string]discovery{}
	for range agents.Names {
		r := <-results
		c.mu.Lock()
		prev := c.entries[r.id]
		c.mu.Unlock()
		if len(r.d.Models) == 0 && len(prev.Models) > 0 {
			prev.Status = "stale"
			r.d = prev
		}
		next[r.id] = r.d
	}
	if ctx.Err() != nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries = next
	if b, err := json.Marshal(next); err == nil {
		_ = transport.AtomicWrite(c.file, b)
	}
}
