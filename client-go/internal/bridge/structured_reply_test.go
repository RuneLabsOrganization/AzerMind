package bridge

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/agents"
	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/config"
	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/gamecontext"
	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/protocol"
	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/transport"
)

func TestStructuredReplyAcrossProviderAndSlots(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("Node required only for fixture provider")
	}
	root := t.TempDir()
	addon := filepath.Join(root, "Interface", "AddOns")
	bridgeDir := filepath.Join(root, "bridge")
	if err := os.MkdirAll(bridgeDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(addon, "AzerMind"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(addon, "AzerMind", "AzerMind.toc"), []byte("## Interface: 16001"), 0600); err != nil {
		t.Fatal(err)
	}
	mock := filepath.Join(root, "fixture.js")
	source := "const fs=require('fs'); process.stdin.resume(); process.stdin.on('end',()=>{\n" +
		"fs.appendFileSync(process.env.AZERMIND_MAP_FILE,JSON.stringify({op:'set',layer:'road',points:[{m:1,x:12,y:34,kind:'flight'}]}));\n" +
		"const result=['```wowmacro Ride scope=character icon=123','/cast Mount','```','TL;DR: Ready'].join('\\n');\n" +
		"console.log(JSON.stringify({type:'result',session_id:'fixture-session',result})); });"
	if err := os.WriteFile(mock, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{AddonDir: addon, InboxFile: filepath.Join(addon, "AzerMind", "Inbox.lua"), Agent: "claude", Agents: map[string]agents.Config{"claude": {Path: mock}}, Slots: 2, MaxParallel: 1, TimeoutMs: 30000}
	if _, _, err := transport.InstallSlots(cfg.Transport()); err != nil {
		t.Fatal(err)
	}
	c, err := New(cfg, bridgeDir, root)
	if err != nil {
		t.Fatal(err)
	}
	c.Submit(protocol.Job{ID: 19, Benchmark: true, Session: "roundtrip", Chat: "player", Text: "Show the map and macro"})
	c.Wait()
	for _, name := range []string{"AzerMind", "AzerMind_S001", "AzerMind_S002"} {
		body, err := os.ReadFile(filepath.Join(addon, name, "Inbox.lua"))
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{`status = "done"`, `session = "fixture-session"`, `providerMs = `, `receivedAtMs = `, `readyAtMs = `, `name = "Ride"`, `body = "/cast Mount"`, `char = true`, `icon = 123`, `name = "road"`, `12,34`} {
			if !strings.Contains(string(body), want) {
				t.Fatalf("%s missing %s: %s", name, want, body)
			}
		}
	}
	files, err := os.ReadDir(filepath.Join(bridgeDir, "mapjobs"))
	if err != nil || len(files) > 0 {
		t.Fatalf("map scratch files: %v %v", files, err)
	}
	restarted, err := New(cfg, bridgeDir, root)
	if err != nil {
		t.Fatal(err)
	}
	if restarted.Publisher.Opts.Map == nil || len(restarted.Publisher.Opts.Map.Layers["road"].Points) != 1 {
		t.Fatal("missing map after restart")
	}
}
func TestForeverReferencesAndPolicy(t *testing.T) {
	ctx := "World of Warcraft: Forever\n" + promptSections.GuideHeading + "\nhttps://example.org/guide"
	p := systemPrompt(ctx, "my primer")
	for _, part := range []string{promptSections.Guide, promptSections.Forever, ctx, "my primer", "wowmacro", "wowmap"} {
		if part == "" || !strings.Contains(p, part) {
			t.Fatal("missing shared prompt section")
		}
	}
	text := "Test\n--- Linked from the game ---\n[Weapon] item 99\n[Weapon] item 99"
	if s := researchPrompt(ctx, text); strings.Count(s, "forever/item=99") != 1 {
		t.Fatal(s)
	}
	if s := researchPrompt("", text); s != text {
		t.Fatal("unexpected enrichment")
	}
	if s := systemPrompt("", "private primer"); s != promptSections.Base {
		t.Fatal("context disabled")
	}
}

type guideTestView struct{ freshness string }

func (v guideTestView) Read(category string) gamecontext.Entry {
	if category == "guides" {
		return gamecontext.Entry{Text: "https://example.org/warlock", Status: v.freshness}
	}
	return gamecontext.Entry{Status: "denied"}
}

func TestSelectedGuidePolicyInProviderPrompt(t *testing.T) {
	for _, freshness := range []string{"current", "stale"} {
		selected := gamecontext.Select(guideTestView{freshness}, "Which talent should I pick?")
		prompt := systemPrompt(selected, "")
		if !strings.Contains(prompt, promptSections.Guide) || !strings.Contains(prompt, "https://example.org/warlock") {
			t.Fatalf("%s guide did not activate policy: %q", freshness, selected)
		}
	}
}

func TestSummaryMatchesPlayerVisibleMarkers(t *testing.T) {
	for _, prefix := range []string{"TL;DR:", "## TL;DR", "**TL;DR:**", "__TLDR__:", " ### tldr: "} {
		if got := splitSummary("TL;DR: first\nBody\n" + prefix + " final"); got != "final" {
			t.Fatalf("%q yielded %q", prefix, got)
		}
	}
}
