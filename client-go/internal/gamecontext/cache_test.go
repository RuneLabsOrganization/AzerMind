package gamecontext

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func packetFor(t *testing.T, kind, scope string, rev, base, epoch int, body ...string) string {
	t.Helper()
	wire := fmt.Sprintf("AMCTX1 %s %s %d %d %d %d\n", kind, scope, rev, base, time.Now().Unix(), epoch)
	for i := 0; i < len(body); i += 2 {
		wire += fmt.Sprintf("%s %d\n%s", body[i], len(body[i+1]), body[i+1])
	}
	return wire
}
func TestConsentScopeRevisionAndReconnect(t *testing.T) {
	c := New()
	first := packetFor(t, "F", "abc", 1, 0, 0, "character", "Ana", "zone", "São Paulo", "equipment", "it\nem", "quests", "")
	c.Apply("client", 1, first)
	v := c.ForJob("client", &first)
	if got := v.Read("zone"); got.Status != "current" || got.Text != "São Paulo" || got.ObservedAt == 0 {
		t.Fatal(got)
	}
	if e := v.Read("inventory"); e.Status != "denied" {
		t.Fatal(e)
	}
	if e := v.Read("quests"); e.Status != "unavailable" {
		t.Fatal(e)
	}
	if e := c.Bind("other").Read("zone"); e.Status != "denied" {
		t.Fatal(e)
	}
	if q := Select(v, "where"); !strings.Contains(q, "São Paulo") || strings.Contains(q, "it\nem") {
		t.Fatal(q)
	}
	c.Apply("client", 2, packetFor(t, "D", "abc", 2, 1, 0, "zone", "Orgrimmar"))
	if got := v.Read("zone").Text; got != "Orgrimmar" {
		t.Fatal(got)
	}
	c.Apply("client", 4, packetFor(t, "D", "abc", 4, 3, 0, "zone", "Barrens"))
	if got := v.Read("zone"); got.Status != "denied" {
		t.Fatal(got)
	}
	c.Apply("client", 3, first)
	if got := v.Read("character"); got.Status != "denied" {
		t.Fatal(got)
	}
	recovered := packetFor(t, "F", "abc", 5, 0, 0, "zone", "Barrens", "equipment", "staff")
	c.Apply("client", 5, recovered)
	if got := c.Bind("client").Read("zone").Text; got != "Barrens" {
		t.Fatal(got)
	}
	revoke := packetFor(t, "F", "abc", 6, 0, 1, "zone", "Barrens")
	c.Apply("client", 6, revoke)
	if e := v.Read("zone"); e.Status != "denied" {
		t.Fatal(e)
	}
	current := c.ForJob("client", &revoke)
	if e := current.Read("equipment"); e.Status != "denied" {
		t.Fatal(e)
	}
	if PolicyKey("client", &revoke) == PolicyKey("client", &first) {
		t.Fatal("provider session survived revocation")
	}
	c.Apply("client", 7, packetFor(t, "F", "def", 7, 0, 1, "zone", "New character"))
	if got := current.Read("zone"); got.Status != "denied" {
		t.Fatal(got)
	}
}
func TestContextRejectsOversizeDuplicatesAndUnauthorizedDelta(t *testing.T) {
	c := New()
	c.Apply("s", 1, packetFor(t, "F", "ab", 1, 0, 0, "zone", "old"))
	c.Apply("s", 2, packetFor(t, "D", "ab", 2, 1, 0, "equipment", "private"))
	if e := c.Bind("s").Read("zone"); e.Status != "denied" {
		t.Fatal(e)
	}
	for i, raw := range []string{"zone 10\nA", "zone 0\nzone 0\n", "zone 1\n" + "é", "unknown 0\n", "zone 14001\n" + strings.Repeat("x", 14001)} {
		id := 3 + i
		c.Apply("s", id, packetFor(t, "F", "ab", id, 0, 0)+raw)
		if e := c.Bind("s").Read("zone"); e.Status != "denied" {
			t.Fatalf("%d: %+v", i, e)
		}
	}
	old := "AMCTX1 F ab 9 0 1 0\nzone 3\nold"
	c.Apply("s", 9, old)
	if e := c.Bind("s").Read("zone"); e.Status != "stale" {
		t.Fatal(e)
	}
	if got := New().ForJob("s", &old).Read("zone"); got.Status != "denied" {
		t.Fatal(got)
	}
}
func TestPortugueseRotationSelectsSpellAndGuideWithoutPrivateRoute(t *testing.T) {
	c := New()
	wire := packetFor(t, "F", "a", 1, 0, 0, "position", "private coordinates", "quests", "private log", "spells", "shadow bolt", "guides", "https://example.org/guide")
	c.Apply("s", 1, wire)
	result := Select(c.Bind("s"), "Qual rotação eu uso?")
	if !strings.Contains(result, "shadow bolt") || !strings.Contains(result, "https://example.org/guide") || strings.Contains(result, "private") {
		t.Fatal(result)
	}
}
