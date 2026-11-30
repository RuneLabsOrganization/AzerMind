package agents

import (
	"strings"
	"testing"
)

func TestMCPActivity(t *testing.T) {
	parser := NewParser("codex")
	for _, tc := range []struct{ event, want string }{
		{`{"type":"item.started","item":{"type":"mcp_tool_call","server":"azermind","tool":"get_quests"}}`, "tool: azermind.get_quests"},
		{`{"type":"item.completed","item":{"type":"mcp_tool_call","server":"azermind","tool":"get_quests","result":{"isError":true}}}`, "tool failed: azermind.get_quests"},
		{`{"type":"item.completed","item":{"type":"mcp_tool_call","server":"azermind","tool":"get_quests","status":"completed"}}`, "tool finished: azermind.get_quests"},
	} {
		event, err := parser.Feed([]byte(tc.event))
		if err != nil || strings.Join(event.Progress, "\n") != tc.want {
			t.Fatalf("progress = %q, err = %v, want %q", event.Progress, err, tc.want)
		}
	}
}
