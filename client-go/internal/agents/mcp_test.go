package agents

import (
	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/knowledge"
	"strings"
	"testing"
)

func TestScopedMCPProviderArguments(t *testing.T) {
	server := &ToolServer{Executable: `C:\Program Files\AzerMind\azermind.exe`, Endpoint: knowledge.Endpoint{ID: "43111", Token: "test-secret"}}
	for _, id := range Names {
		inv, err := Build(Request{Agent: id, Tools: server})
		if err != nil {
			t.Fatal(err)
		}
		args := strings.Join(inv.Args, " ")
		supported := id == "codex" || id == "claude"
		if strings.Contains(args, "mcp-stdio") != supported || strings.Contains(args, server.Endpoint.Token) || (inv.Env["AZERMIND_TOOL_TOKEN"] == server.Endpoint.Token) != supported {
			t.Fatal(id, args)
		}
	}
}
