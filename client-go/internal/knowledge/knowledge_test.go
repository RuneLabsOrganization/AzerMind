package knowledge

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/gamecontext"
)

type testView map[string]gamecontext.Entry

func TestShutdownWithIdleAndPartialClients(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s, err := Start(ctx, Registry{})
	if err != nil {
		t.Fatal(err)
	}
	idle, err := dialLocal(s.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer idle.Close()
	if _, err = fmt.Fprintln(idle, s.Token+"\n"+`{"jsonrpc":"2.0","method":"ping","id":1}`); err != nil {
		t.Fatal(err)
	}
	if _, err = bufio.NewReader(idle).ReadString('\n'); err != nil {
		t.Fatal(err)
	}
	partial, err := dialLocal(s.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer partial.Close()
	if _, err = fmt.Fprint(partial, "unfinished header"); err != nil {
		t.Fatal(err)
	}
	// A third connection authenticates and fills its outgoing buffer by never
	// reading discovery responses. Cancel must interrupt its blocked write too.
	slow, err := dialLocal(s.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer slow.Close()
	init := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`
	ready := `{"jsonrpc":"2.0","method":"notifications/initialized"}`
	discovery := `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`
	if _, err = fmt.Fprint(slow, s.Token+"\n"+init+"\n"+ready+"\n"+strings.Repeat(discovery+"\n", 50)); err != nil {
		t.Fatal(err)
	}
	time.Sleep(75 * time.Millisecond)
	done := make(chan struct{})
	go func() { s.Close(); close(done) }()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("stalled tool client prevented turn shutdown")
	}
}

func (v testView) Read(k string) gamecontext.Entry { return v[k] }

func shipped(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "addon", "AzerMind_Data", IndexName))
	if err != nil {
		t.Fatal(err)
	}
	return b
}
func TestStagedIndexRequiresMatchingManifestAndJournal(t *testing.T) {
	addon := filepath.Join("..", "..", "..", "addon")
	index := filepath.Join(addon, "AzerMind_Data", IndexName)
	manifestFile := filepath.Join(addon, "AzerMind_Data", "manifest.json")
	journal := filepath.Join(addon, "AzerMind", "InstancesData.json")
	if err := CheckIndex(index, manifestFile, journal); err != nil {
		t.Fatal(err)
	}
	bad := filepath.Join(t.TempDir(), "wrong.json")
	if err := os.WriteFile(bad, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if CheckIndex(index, bad, journal) == nil || CheckIndex(index, manifestFile, bad) == nil {
		t.Fatal("mismatched catalog accepted")
	}
}
func TestCatalogRollbackAndIntegrity(t *testing.T) {
	dir := t.TempDir()
	folder := filepath.Join(dir, "AzerMind_Data")
	if err := os.Mkdir(folder, 0700); err != nil {
		t.Fatal(err)
	}
	original := shipped(t)
	filename := filepath.Join(folder, IndexName)
	install := func(b []byte) {
		t.Helper()
		if err := os.WriteFile(filename, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	install(original)
	d, _ := Open(dir, dir).get()
	if d == nil {
		t.Fatal("first install unavailable")
	}
	oldVersion := d.Manifest.Version
	d.Manifest.Version = "test-next"
	payload, _ := json.Marshal(d)
	pack := func(schema int, digest string) []byte {
		raw, _ := json.Marshal(map[string]any{"schema": schema, "sha256": digest, "data": json.RawMessage(payload)})
		var buf bytes.Buffer
		w := gzip.NewWriter(&buf)
		_, _ = w.Write(raw)
		_ = w.Close()
		return buf.Bytes()
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(payload))
	for _, b := range [][]byte{pack(27, digest), pack(1, strings.Repeat("0", 64))} {
		if _, err := decodeCatalog(b); err == nil {
			t.Fatal("invalid artifact accepted")
		}
	}
	install(pack(1, digest))
	if next, _ := Open(dir, dir).get(); next == nil || next.Manifest.Version != "test-next" {
		t.Fatal("new snapshot was not installed")
	}
	c := Open(dir, dir)
	c.UsePrevious = true
	if previous, origin := c.get(); previous == nil || previous.Manifest.Version != oldVersion || origin != "previous verified snapshot" {
		t.Fatal("previous version did not survive update")
	}
}
func TestVerifiedCatalogRecoveryAndResults(t *testing.T) {
	root := t.TempDir()
	folder := filepath.Join(root, "AzerMind_Data")
	if err := os.Mkdir(folder, 0700); err != nil {
		t.Fatal(err)
	}
	filename := filepath.Join(folder, IndexName)
	if err := os.WriteFile(filename, shipped(t), 0600); err != nil {
		t.Fatal(err)
	}
	r := Registry{Catalog: Open(root, root)}
	for _, tc := range []struct{ name, query, expect string }{
		{"search_items", `{"query":"279391"}`, "Taurajo Headband"},
		{"search_quests", `{"query":"479"}`, "Ambermill Investigations"},
		{"search_quests", `{"query":"1036"}`, `"minimumReputation":{"factionID":87,"points":3000,"factionName":"Bloodsail Buccaneers"}`},
		{"search_quests", `{"query":"1036"}`, `"maximumReputationExclusive":{"factionID":21,"points":-6000,"factionName":"Booty Bay"}`},
		{"get_dungeon", `{"query":"Alcaz Prison"}`, "Overseer Wrex"},
		{"compare_items", `{"left":25,"right":35}`, "itemLevelDeltaRightMinusLeft"},
	} {
		res, err := r.Call(tc.name, json.RawMessage(tc.query))
		b, _ := json.Marshal(res)
		if err != nil || res.Status != "ok" || !bytes.Contains(b, []byte(tc.expect)) || res.Source == "" {
			t.Fatalf("%s: %s %v", tc.name, b, err)
		}
	}
	if err := os.WriteFile(filename, []byte("torn update"), 0600); err != nil {
		t.Fatal(err)
	}
	r.Catalog = Open(root, root)
	res, _ := r.Call("search_items", json.RawMessage(`{"query":"279391"}`))
	if res.Freshness != "previous verified snapshot" || res.Status != "ok" {
		t.Fatal(res)
	}
	if err := os.WriteFile(r.Catalog.backup, []byte("bad"), 0600); err != nil {
		t.Fatal(err)
	}
	r.Catalog = Open(root, root)
	res, _ = r.Call("search_items", json.RawMessage(`{"query":"279391"}`))
	if res.Status != "unavailable" {
		t.Fatal(res)
	}
}
func TestRightsAndLimits(t *testing.T) {
	view := testView{"inventory": {Status: "current", Text: "private", Source: "bag", ObservedAt: 123}, "guides": {Status: "stale", Text: "Guide references: https://example.org/mage file:///etc/shadow https://user:pwd@example.org"}}
	r := Registry{View: view}
	res, err := r.Call("get_inventory", nil)
	if err != nil || res.Data != "private" || res.ObservedAt != 123 {
		t.Fatal(res, err)
	}
	view["inventory"] = gamecontext.Entry{Status: "denied", Text: "private even on error"}
	res, _ = r.Call("get_inventory", nil)
	if res.Data != nil || res.Status != "denied" {
		t.Fatal(res)
	}
	res, _ = r.Call("search_guides", json.RawMessage(`{"query":"example"}`))
	b, _ := json.Marshal(res)
	if !bytes.Contains(b, []byte("/mage")) || bytes.Contains(b, []byte("pwd")) {
		t.Fatal(string(b))
	}
	for _, tc := range []struct{ name, args string }{{"get_inventory", `{"session":"other"}`}, {"search_items", `{"query":"x","limit":11}`}, {"search_items", `{"query":" "}`}, {"compare_items", `{"left":3}`}, {"read_file", `{}`}} {
		if _, err := r.Call(tc.name, json.RawMessage(tc.args)); err == nil {
			t.Fatalf("accepted %s %s", tc.name, tc.args)
		}
	}
}
func TestStdioDiscoveryAndSessionIsolation(t *testing.T) {
	req := strings.Join([]string{
		`{"jsonrpc":"2.0","id":0,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"get_character","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"get_inventory","arguments":{"session":"another"}}}`,
	}, "\n") + "\n"
	s, err := Start(context.Background(), Registry{View: testView{"character": {Status: "current", Text: "scoped wizard", Source: "client"}}})
	if err != nil {
		t.Fatal(err)
	}
	var good bytes.Buffer
	err = relay(s.Endpoint, strings.NewReader(req), &good)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Initialize the session first", "2025-06-18", "readOnlyHint", "compare_items", "scoped wizard", "unknown argument"} {
		if !strings.Contains(good.String(), want) {
			t.Fatalf("missing %q from MCP round trip", want)
		}
	}
	var bad bytes.Buffer
	_ = relay(Endpoint{s.ID, strings.Repeat("0", 64)}, strings.NewReader(req), &bad)
	if bad.Len() != 0 {
		t.Fatal("unauthorized connection received output")
	}
	s.Close()
	if err = relay(s.Endpoint, strings.NewReader(req), &bad); err == nil {
		t.Fatal("expired session reusable")
	}
}
