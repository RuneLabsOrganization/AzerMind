// Package models exposes compatible model choices and local CLI/account catalogs.
package models

import (
	_ "embed"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/agents"
	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/config"
	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/protocol"
)

var modelID = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_./:@+\[\]-]{0,199}$`)
var codexID = regexp.MustCompile(`^[a-zA-Z0-9_.-]{1,100}$`)
var modelColumns = regexp.MustCompile(`^(\S+)(?:\s{2,}|\t+)(\S.*)$`)
var efforts = map[string][]string{
	"codex":  {"none", "minimal", "low", "medium", "high", "xhigh", "max", "ultra"},
	"claude": {"low", "medium", "high", "xhigh", "max"},
	"grok":   {"none", "minimal", "low", "medium", "high", "xhigh", "max"},
	"agy":    {"low", "medium", "high", "xhigh", "max"},
	"hermes": {"none", "minimal", "low", "medium", "high", "xhigh", "max", "ultra"},
}

//go:embed compatibility.json
var compatibilityJSON []byte
var compatibility = func() map[string][]protocol.Model {
	var c map[string][]protocol.Model
	if err := json.Unmarshal(compatibilityJSON, &c); err != nil {
		panic(err)
	}
	return c
}()

func ValidID(s string) bool { return modelID.MatchString(s) }
func ValidEffort(id, effort string) bool {
	if effort == "" {
		return true
	}
	for _, e := range efforts[id] {
		if e == effort {
			return true
		}
	}
	return false
}
func Parse(output []byte) []protocol.Model {
	var rows []protocol.Model
	var data struct {
		Models []protocol.Model `json:"models"`
		Data   []protocol.Model `json:"data"`
	}
	if json.Unmarshal(output, &rows) != nil {
		if json.Unmarshal(output, &data) == nil {
			rows = data.Models
			if len(rows) == 0 {
				rows = data.Data
			}
		}
	}
	if len(rows) == 0 {
		columns := modelColumns
		for _, line := range strings.Split(string(output), "\n") {
			m := columns.FindStringSubmatch(strings.TrimSpace(line))
			if len(m) > 0 && m[1] != "model-id" && strings.ContainsAny(m[1], "-/.:") && !strings.HasPrefix(m[1], "http") {
				rows = append(rows, protocol.Model{Model: m[1], Name: m[2]})
			}
		}
	}
	seen := map[string]bool{}
	result := make([]protocol.Model, 0, len(rows))
	for _, r := range rows {
		if ValidID(r.Model) && !seen[r.Model] {
			seen[r.Model] = true
			result = append(result, r)
			if len(result) >= 80 {
				break
			}
		}
	}
	return result
}
func CodexCache() []protocol.Model {
	home := os.Getenv("CODEX_HOME")
	if home == "" {
		h, _ := os.UserHomeDir()
		home = filepath.Join(h, ".codex")
	}
	b, err := os.ReadFile(filepath.Join(home, "models_cache.json"))
	if err != nil {
		return nil
	}
	var doc struct {
		Models []struct {
			Slug       string `json:"slug"`
			Visibility string `json:"visibility"`
			Levels     []struct {
				Effort string `json:"effort"`
			} `json:"supported_reasoning_levels"`
		} `json:"models"`
	}
	if json.Unmarshal(b, &doc) != nil {
		return nil
	}
	result := []protocol.Model{}
	for _, m := range doc.Models {
		if !ValidID(m.Slug) || m.Visibility == "hide" || m.Slug == "codex-auto-review" {
			continue
		}
		known := m.Levels != nil
		r := protocol.Model{Model: m.Slug, Name: m.Slug, Efforts: []string{}, EffortsKnown: &known}
		for _, x := range m.Levels {
			if ValidEffort("codex", x.Effort) {
				r.Efforts = append(r.Efforts, x.Effort)
			}
		}
		result = append(result, r)
		if len(result) >= 40 {
			break
		}
	}
	return result
}
func Snapshot(c config.Config) (map[string]protocol.AgentSetting, []protocol.Model) {
	return snapshot(c, nil)
}
func snapshot(c config.Config, cache map[string]discovery) (map[string]protocol.AgentSetting, []protocol.Model) {
	codex := CodexCache()
	result := map[string]protocol.AgentSetting{}
	for _, id := range agents.Names {
		ac := c.Agents[id]
		live := cache[id]
		base := compatibility[id]
		source, status := "Compatibility choices (account access not verified)", "compatibility"
		if len(live.Models) > 0 {
			base = live.Models
			source = "Installed provider catalog"
		}
		if id == "codex" && len(codex) > 0 {
			base = codex
			source = "Local account catalog"
			status = "local"
		}
		if len(ac.Models) > 0 && status == "compatibility" {
			status = "configured"
			source = "Configured and compatibility choices"
		}
		if live.Status != "" {
			status = live.Status
		}
		seen := map[string]bool{}
		all := append(append([]protocol.Model{}, ac.Models...), base...)
		if ac.Model != "" {
			all = append(all, protocol.Model{Model: ac.Model, Name: ac.Model})
		}
		var rows []protocol.Model
		for _, m := range all {
			if !ValidID(m.Model) || seen[m.Model] {
				continue
			}
			seen[m.Model] = true
			if m.EffortsKnown == nil || (id == "grok" && !live.EffortFlag) {
				k := false
				m.EffortsKnown = &k
			}
			if id == "grok" && !live.EffortFlag {
				m.Efforts = nil
			}
			m.Name = strings.Map(func(r rune) rune {
				if r < 32 || r == '|' {
					return -1
				}
				return r
			}, m.Name)
			if len([]rune(m.Name)) > 100 {
				m.Name = string([]rune(m.Name)[:100])
			}
			if m.Model == ac.Model {
				rows = append([]protocol.Model{m}, rows...)
			} else if len(rows) < 80 {
				rows = append(rows, m)
			}
		}
		result[id] = protocol.AgentSetting{Model: ac.Model, Reasoning: ac.Reasoning, Efforts: efforts[id], Models: rows[:min(len(rows), 80)], CatalogStatus: status, CatalogSource: source, EffortFlag: live.EffortFlag}
	}
	return result, codex
}
func Validate(id, model, reasoning string, settings map[string]protocol.AgentSetting) error {
	if !agents.IsAgent(id) {
		return &ValidationError{"Invalid agent."}
	}
	if model != "" && (!ValidID(model) || (id == "codex" && !codexID.MatchString(model))) {
		return &ValidationError{"Invalid model identifier."}
	}
	if !ValidEffort(id, reasoning) {
		return &ValidationError{"Unsupported reasoning effort."}
	}
	if reasoning != "" {
		s := settings[id]
		if id == "grok" && !s.EffortFlag {
			return &ValidationError{"Grok CLI has not reported support for --effort. Refresh models."}
		}
		for _, m := range s.Models {
			if m.Model == model && m.EffortsKnown != nil && *m.EffortsKnown {
				found := false
				for _, e := range m.Efforts {
					if e == reasoning {
						found = true
					}
				}
				if !found {
					return &ValidationError{"Selected model does not support this effort."}
				}
			}
		}
	}
	return nil
}

type ValidationError struct{ Message string }

func (e *ValidationError) Error() string { return strings.TrimSpace(e.Message) }
