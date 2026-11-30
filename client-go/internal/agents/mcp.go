package agents

import (
	"encoding/json"

	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/knowledge"
)

type ToolServer struct {
	Executable string
	Endpoint   knowledge.Endpoint
}

func enableTools(id string, inv *Invocation, s *ToolServer) {
	if s == nil || (id != "claude" && id != "codex") {
		return
	}
	if inv.Env == nil {
		inv.Env = map[string]string{}
	}
	for k, v := range s.Endpoint.Environment() {
		inv.Env[k] = v
	}
	switch id {
	case "codex":
		bin, _ := json.Marshal(s.Executable)
		flags := []string{
			"-c", "mcp_servers.azermind.command=" + string(bin),
			"-c", `mcp_servers.azermind.args=["mcp-stdio"]`,
			"-c", `mcp_servers.azermind.env_vars=["AZERMIND_TOOL_PIPE","AZERMIND_TOOL_TOKEN"]`,
		}
		inv.Args = append(flags, inv.Args...)
	case "claude":
		env := map[string]string{}
		for k := range s.Endpoint.Environment() {
			env[k] = "${" + k + "}"
		}
		server := map[string]any{"type": "stdio", "command": s.Executable, "args": []string{"mcp-stdio"}, "env": env}
		conf := map[string]any{"mcpServers": map[string]any{"azermind": server}}
		b, _ := json.Marshal(conf)
		inv.Args = append(inv.Args, "--mcp-config", string(b))
	}
}
