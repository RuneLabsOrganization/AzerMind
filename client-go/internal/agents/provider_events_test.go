package agents

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestInstalledProviderRecordings(t *testing.T) {
	dir := filepath.Join("..", "..", "..", "tests", "fixtures", "agents")
	for _, name := range []string{"agy-pong", "agy-resume", "agy-tools"} {
		data, err := os.ReadFile(filepath.Join(dir, name+".jsonl"))
		if err != nil {
			t.Fatal(err)
		}
		p := NewParser("agy")
		var result *Result
		var session string
		var progress []string
		for _, line := range bytes.Split(bytes.TrimSpace(data), []byte("\n")) {
			e, err := p.Feed(line)
			if err != nil {
				t.Fatal(err)
			}
			if e.Session != "" {
				session = e.Session
			}
			progress = append(progress, e.Progress...)
			if e.Done != nil {
				result = e.Done
			}
		}
		if result == nil || result.Error || result.Text == "" || session == "" {
			t.Fatal(name, result, session)
		}
		if name == "agy-tools" && !slices.Contains(progress, "read sample.txt") {
			t.Fatal(progress)
		}
	}
	out, err := os.ReadFile(filepath.Join(dir, "hermes-pong.stdout"))
	if err != nil {
		t.Fatal(err)
	}
	diag, err := os.ReadFile(filepath.Join(dir, "hermes-pong.stderr"))
	if err != nil {
		t.Fatal(err)
	}
	e := NewParser("hermes").Finish(string(out), string(diag), 0)
	if e.Session == "" || e.Done.Text == "" || e.Done.Error {
		t.Fatal(e)
	}
}

func TestGrokDenialRequiresAPolicyFailure(t *testing.T) {
	p := NewParser("grok")
	_, _ = p.Feed([]byte(`{"type":"tool_call","toolName":"run_terminal_command","toolCallId":"A","rawInput":{"command":"git status"}}`))
	ordinary, _ := p.Feed([]byte(`{"type":"tool_call_update","toolCallId":"A","status":"failed","content":[{"text":"command failed with exit 1"}]}`))
	if len(ordinary.Denied) != 0 {
		t.Fatal(ordinary)
	}
	refused, _ := p.Feed([]byte(`{"type":"tool_call_update","toolCallId":"A","status":"failed","content":[{"content":{"text":"Tool was not executed: Denied by permission policy"}}]}`))
	if !slices.Equal(refused.Denied, []string{"Bash(git:*)"}) {
		t.Fatal(refused)
	}
}
