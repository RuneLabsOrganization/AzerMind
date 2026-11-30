package bridge

import (
	"context"
	"encoding/json"
	"os"
	"strings"

	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/agents"
	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/knowledge"
	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/protocol"
)

func (c *Client) tools(j protocol.Job) knowledge.Registry {
	c.catalogOnce.Do(func() {
		c.catalog = knowledge.Open(c.Config.AddonDir, c.BridgeDir)
		c.catalog.UsePrevious = c.Config.UsePreviousCatalog
	})
	return knowledge.Registry{Catalog: c.catalog, View: c.ContextForJob(j)}
}
func (c *Client) startTools(ctx context.Context, j protocol.Job, req *agents.Request) func() {
	if req.Agent != "codex" && req.Agent != "claude" || c.Config.GameTools != nil && !*c.Config.GameTools {
		return nil
	}
	executable, err := os.Executable()
	if err != nil {
		return nil
	}
	registry := c.tools(j)
	registry.Activity = func(name, status string) {
		if ctx.Err() == nil {
			label := "tool finished: "
			switch status {
			case "started":
				label = "tool: "
			case "denied", "unavailable":
				label = "tool failed: "
			}
			c.publish(j, "working", label+"azermind."+name, req.Resume, req.Agent, nil, true)
		}
	}
	server, err := knowledge.Start(ctx, registry)
	if err != nil {
		return nil
	}
	req.Tools = &agents.ToolServer{Executable: executable, Endpoint: server.Endpoint}
	return server.Close
}

// Explicit native adapter, also available to users of providers without MCP.
func (c *Client) toolCommand(j protocol.Job) (text string, handled bool) {
	// Only the player's command line is input. Lua can append multiline tooltip/gear observations.
	line, _, _ := strings.Cut(j.Text, "\n")
	command := strings.TrimSpace(line)
	if command != "/tool" && !strings.HasPrefix(command, "/tool ") {
		return "", false
	}
	if c.Config.GameTools != nil && !*c.Config.GameTools {
		return "AzerMind tools are disabled in the Go companion configuration.", true
	}
	r := c.tools(j)
	tail := strings.TrimSpace(strings.TrimPrefix(command, "/tool"))
	if tail == "" {
		names := []string{}
		for _, tool := range r.List() {
			names = append(names, tool.Name)
		}
		return "Read-only AzerMind tools: " + strings.Join(names, ", ") + ". Example: /tool search_items {\"query\":\"Taurajo\"}", true
	}
	name, arguments, _ := strings.Cut(tail, " ")
	result, err := r.Call(name, json.RawMessage(strings.TrimSpace(arguments)))
	if err != nil {
		return "AzerMind tool: " + err.Error(), true
	}
	raw, _ := json.Marshal(result)
	return string(raw), true
}
