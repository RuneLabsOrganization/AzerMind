package protocol

import (
	"strings"
	"testing"
	"time"
)

func TestRouteCommandsAndFallback(t *testing.T) {
	raw := "{\"op\":\"set\",\"layer\":\"a\",\"points\":[{\"m\":1,\"x\":105,\"y\":-4,\"label\":\"a|b\"},{\"m\":2}]}"
	text, cmds, invalid := RouteCommands("OK\n```wowmap\n"+raw+"\nnot-json\n```", "")
	if text != "OK" || len(cmds) != 1 || invalid != 1 {
		t.Fatal(text, cmds, invalid)
	}
	m, invalid, changed := UpdatedRoutes(nil, cmds, time.Now())
	if invalid != 1 || !changed || m.Version != 1 {
		t.Fatal(m, invalid)
	}
	p := m.Layers["a"].Points[0]
	if p.X != 100 || p.Y != 0 || p.Label != "a b" || p.Kind != "poi" {
		t.Fatal(p)
	}
	_, cmds, _ = RouteCommands("", "{\"op\":\"clearall\"}")
	m2, _, _ := UpdatedRoutes(m, cmds, time.Now())
	if len(m.Layers) != 1 || len(m2.Layers) != 0 || m2.Version != 2 || m2.Epoch != m.Epoch {
		t.Fatal("snapshot mutation")
	}
}
func TestMacroLimitsAndRisk(t *testing.T) {
	block := func(body string) string {
		return "```wowmacro name=\"A Ring\" icon=123 scope=character\n" + body + "\n```"
	}
	s, m := ExtractMacros(block("/run test") + "\n" + block(strings.Repeat("é", 128)))
	if len(m) != 1 || !m[0].Risky || !m[0].Character || m[0].Name != "A Ring" || m[0].Icon != "123" || !strings.Contains(s, "255-byte") {
		t.Fatal(s, m)
	}
	if WithoutMacros(" summary\n"+block("/cast X")) != "summary" {
		t.Fatal("macro body in summary")
	}
}
