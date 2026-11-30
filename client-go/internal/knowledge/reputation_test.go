package knowledge

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/gamecontext"
)

func TestCharacterReputationScopeAndFreshness(t *testing.T) {
	now := time.Now().Unix()
	cache := gamecontext.New()
	wire := func(scope string, id, epoch int, at int64, text string) string {
		return fmt.Sprintf("AMCTX2 F %s %d 0 %d %d\nreputation %d\n%s", scope, id, at, epoch, len(text), text)
	}
	data := "609\t0\t4\tCenarion Circle\n92\t-3500\t2\tGelkis"
	apply := func(id int, packet string) Registry {
		t.Helper()
		if !cache.ApplyV2("session", id, packet) {
			t.Fatal("rejected wire packet", id)
		}
		return Registry{View: cache.ForJob("session", &packet)}
	}
	call := func(r Registry, id int) Result {
		t.Helper()
		res, err := r.Call("get_reputation", json.RawMessage(fmt.Sprintf(`{"factionID":%d}`, id)))
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	first := apply(1, wire("aa", 1, 1, now, data))
	for id, points := range map[int]int{609: 0, 92: -3500} {
		res := call(first, id)
		row, ok := res.Data.(factionReputation)
		if !ok || row.Points != points || row.FactionID != id || res.ObservedAt != now || res.Freshness != "current" {
			t.Fatal(res)
		}
	}
	if res := call(first, 999); res.Status != "unavailable" || res.Data != nil {
		t.Fatal(res)
	}
	if s := gamecontext.Select(first.View, "Minha reputação?"); !strings.Contains(s, "Gelkis") || strings.Contains(gamecontext.Select(first.View, "my equipment"), "Gelkis") {
		t.Fatal(s)
	}
	second := apply(2, wire("bb", 2, 1, now-600, data))
	if res := call(first, 609); res.Status != "denied" || res.Data != nil {
		t.Fatal(res)
	}
	if res := call(second, 609); res.Status != "stale" || res.Data != nil || strings.Contains(gamecontext.Select(second.View, "reputation"), "Gelkis") {
		t.Fatal(res)
	}
	revoked := apply(3, fmt.Sprintf("AMCTX2 F bb 3 0 %d 2\n", now))
	for _, r := range []Registry{second, revoked} {
		if res := call(r, 609); res.Status != "denied" || res.Data != nil {
			t.Fatal(res)
		}
	}
}

func TestReputationExactLookupBeyondListingLimit(t *testing.T) {
	var text strings.Builder
	for id := 1; id <= 24; id++ {
		fmt.Fprintf(&text, "%d\t0\t0\tFaction %d\n", id, id)
	}
	r := Registry{View: testView{"reputation": {Status: "current", Text: text.String()}}}
	list, err := r.Call("get_reputation", nil)
	if err != nil || !list.Truncated || len(list.Data.([]factionReputation)) != 20 {
		t.Fatal(list, err)
	}
	one, err := r.Call("get_reputation", json.RawMessage(`{"factionID":24}`))
	if err != nil || one.Truncated || one.Data.(factionReputation).Name != "Faction 24" {
		t.Fatal(one, err)
	}
	for _, raw := range []string{`{"factionID":0}`, `{"factionID":1.1}`, `{"factionID":null}`, `{"session":"other"}`} {
		if _, err := r.Call("get_reputation", json.RawMessage(raw)); err == nil {
			t.Fatal("accepted invalid arguments", raw)
		}
	}
}
