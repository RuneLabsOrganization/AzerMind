package gamecontext

import (
	"fmt"
	"strings"
	"testing"
)

func v2(t *testing.T, kind, scope string, rev, base, epoch int, body ...string) string {
	t.Helper()
	return strings.Replace(packetFor(t, kind, scope, rev, base, epoch, body...), Prefix, PrefixV2, 1)
}

func TestV2LostBaseAndEviction(t *testing.T) {
	c := New()
	c.ApplyV2("s", 1, v2(t, "F", "aa", 1, 0, 0, "zone", "Barrens"))
	if c.ApplyV2("s", 3, v2(t, "D", "aa", 3, 2, 0)) || c.ApplyV2("s", 4, v2(t, "D", "aa", 4, 1, 0)) {
		t.Fatal("missing delta did not require full repair")
	}
	if !c.ApplyV2("s", 4, v2(t, "F", "aa", 4, 0, 0, "zone", "Booty Bay")) {
		t.Fatal("full repair rejected")
	}
	for id := 5; id < 21; id++ {
		scope := fmt.Sprintf("%x", id)
		if !c.ApplyV2("s", id, v2(t, "F", scope, id, 0, 0, "character", scope)) {
			t.Fatalf("could not switch character at %d", id)
		}
	}
	if c.ApplyV2("s", 21, v2(t, "D", "aa", 21, 4, 0)) {
		t.Fatal("evicted character retained its base")
	}
}

func TestV2RecoveryDecisionAcrossConcurrentChats(t *testing.T) {
	c := New()
	check := func(id int, wire string, want Admission) {
		t.Helper()
		if _, result := c.AdmitV2("s", id, wire); result != want {
			t.Fatalf("admission for %d = %v, want %v", id, result, want)
		}
	}
	first := v2(t, "F", "aa", 1, 0, 1, "zone", "Barrens")
	check(1, first, Applied)
	check(3, v2(t, "D", "aa", 3, 2, 1), NeedFull)
	check(3, v2(t, "F", "bb", 3, 0, 1, "zone", "wrong character"), Obsolete)
	check(3, v2(t, "F", "aa", 3, 0, 2, "zone", "changed consent"), Obsolete)
	check(4, v2(t, "F", "aa", 4, 0, 2, "zone", "Booty Bay"), Applied)
	check(3, v2(t, "F", "aa", 3, 0, 1, "zone", "old"), Obsolete)
	check(3, v2(t, "D", "aa", 3, 1, 1), Obsolete)
	check(5, v2(t, "D", "aa", 5, 4, 1), Obsolete)
	check(4, v2(t, "D", "aa", 4, 3, 2), Obsolete)
	if c.Bind("s").Read("zone").Text != "Booty Bay" {
		t.Fatal("late request overwrote an admitted request from the other chat")
	}
}

func TestV1FallbackCannotReviveRevokedV2Views(t *testing.T) {
	c := New()
	old := v2(t, "F", "aa", 1, 0, 2, "equipment", "private")
	c.ApplyV2("s", 1, old)
	held := c.ForJob("s", &old)
	revoke := v2(t, "F", "aa", 2, 0, 3, "zone", "public")
	c.ApplyV2("s", 2, revoke)
	c.Apply("s", 3, packetFor(t, "F", "aa", 3, 0, 2, "equipment", "expired v1 permission"))
	if c.Bind("s").Read("equipment").Status != "denied" || c.Bind("s").Read("zone").Text != "public" {
		t.Fatal("old v1 epoch weakened live v2 policy")
	}
	legacy := packetFor(t, "F", "aa", 4, 0, 3, "zone", "legacy zone")
	c.Apply("s", 4, legacy)
	if c.Bind("s").Read("zone").Text != "legacy zone" {
		t.Fatal("authorized v1 fallback failed")
	}
	if held.Read("equipment").Status != "denied" || c.Matches("s", old) || c.Matches("s", revoke) {
		t.Fatal("old v2 views regained access during downgrade")
	}
	if _, result := c.AdmitV2("s", 5, v2(t, "D", "aa", 5, 2, 3)); result != NeedFull {
		t.Fatal("upgrade reused a base across v1 fallback", result)
	}
	recovery := v2(t, "F", "aa", 5, 0, 3, "zone", "new v2")
	if !c.ApplyV2("s", 5, recovery) || held.Read("equipment").Status != "denied" || c.Matches("s", revoke) {
		t.Fatal("old authorization returned after v2 recovery")
	}
}

func TestV2ReferencesPatchesAndExactReceipt(t *testing.T) {
	c := New()
	full := v2(t, "F", "a", 1, 0, 1, "equipment", "Helm\nGloves", "quests", "1,2", "progress", "Money: 3", "evidence", "first gear")
	if evidence, accepted := c.ApplyV2WithEvidence("s", 1, full); !accepted || evidence != "first gear" {
		t.Fatalf("initial receipt %v %q", accepted, evidence)
	}
	original := c.ForJob("s", &full).Read("quests")
	delta := v2(t, "D", "a", 2, 1, 1, "equipment@", "+3\nHat=4:7\n", "progress@", "=0:7\n+1\n0", "evidence", "next gear")
	captured, ok := c.ApplyV2WithEvidence("s", 2, delta)
	if !ok || captured != "next gear" || !c.ApplyV2("s", 2, delta) {
		t.Fatal("valid delta or exact retransmission rejected")
	}
	if c.ApplyV2("s", 2, v2(t, "D", "a", 2, 1, 1, "evidence", "other gear")) {
		t.Fatal("acknowledged different payload with reused ID")
	}
	view := c.ForJob("s", &delta)
	if e := view.Read("equipment"); e.Text != "Hat\nGloves" || e.Status != "current" {
		t.Fatal(e)
	}
	if view.Read("progress").Text != "Money: 0" || view.Read("quests") != original || !c.Matches("s", delta) {
		t.Fatal("did not apply values or preserve original observation")
	}
	if e := view.Read("evidence"); e.Status != "denied" {
		t.Fatal("evidence accessible through tool view", e)
	}
	ref := v2(t, "D", "a", 3, 2, 1)
	if !c.ApplyV2("s", 3, ref) || c.ForJob("s", &ref).Read("equipment") != view.Read("equipment") {
		t.Fatal("unchanged reference lost existing observation")
	}
	if text, ok := c.ApplyV2WithEvidence("s", 4, v2(t, "D", "a", 4, 3, 1, "evidence", "")); !ok || text != "" || captured != "next gear" {
		t.Fatal("evidence changed across requests")
	}
	if c.ApplyV2("s", 3, ref) || c.ApplyV2("other", 3, ref) {
		t.Fatal("accepted old revision or leaked cache across addon sessions")
	}
}

func TestV2ScopeReturnAndRevocation(t *testing.T) {
	c := New()
	f := v2(t, "F", "aa", 1, 0, 0, "character", "Alex", "equipment", "staff")
	c.ApplyV2("s", 1, f)
	oldView := c.ForJob("s", &f)
	if !c.ApplyV2("s", 2, v2(t, "F", "bb", 2, 0, 0, "character", "Alex", "equipment", "dagger")) {
		t.Fatal("alt admission")
	}
	if oldView.Read("equipment").Status != "denied" || c.Bind("s").Read("equipment").Text != "dagger" {
		t.Fatal("character scopes mixed")
	}
	again := v2(t, "D", "aa", 3, 1, 0)
	if !c.ApplyV2("s", 3, again) || c.ForJob("s", &again).Read("equipment").Text != "staff" {
		t.Fatal("confirmed first character base was not restored")
	}
	if c.Matches("s", f) || oldView.Read("equipment").Status != "denied" {
		t.Fatal("provider from previous activation revived")
	}
	newPolicy := v2(t, "F", "bb", 4, 0, 1, "character", "Alex")
	if !c.ApplyV2("s", 4, newPolicy) || c.ApplyV2("s", 5, v2(t, "D", "aa", 5, 3, 0)) {
		t.Fatal("a previously authorized character revived after revocation")
	}
	if c.ApplyV2("s", 5, v2(t, "F", "aa", 5, 0, 0, "equipment", "old")) {
		t.Fatal("late full snapshot under retired policy accepted")
	}
	if !c.ApplyV2("s", 5, v2(t, "F", "aa", 5, 0, 1, "character", "Alex")) || c.Bind("s").Read("equipment").Status != "denied" {
		t.Fatal("authorized full repair failed")
	}
}

func TestV2RejectsMalformedUpdatesAndAllowsFullRepair(t *testing.T) {
	for name, body := range map[string][]string{
		"bad copy": {"zone@", "=999:2\n"}, "truncated literal": {"zone@", "+5\nx"},
		"unknown opcode": {"zone@", "-2\n"}, "duplicate key": {"zone", "one", "zone@", "=0:1\n"},
		"unauthorized category": {"equipment", "private"}, "invalid output UTF-8": {"zone@", "+1\n\xff"},
		"negative length": {"zone@", "+-2\n"}, "oversize copy": {"zone@", "=3:99999999999999999\n"},
	} {
		t.Run(name, func(t *testing.T) {
			c := New()
			c.ApplyV2("s", 1, v2(t, "F", "a", 1, 0, 0, "zone", "A"))
			if c.ApplyV2("s", 2, v2(t, "D", "a", 2, 1, 0, body...)) || c.Bind("s").Read("zone").Status != "denied" {
				t.Fatal("broken delta granted access")
			}
			repair := v2(t, "F", "a", 2, 0, 0, "zone", "B")
			if !c.ApplyV2("s", 2, repair) || c.Bind("s").Read("zone").Text != "B" {
				t.Fatal("same-ID repair did not resolve failed admission")
			}
		})
	}
	// Expanding a short patch must stay bounded both per category and in total.
	c := New()
	c.ApplyV2("s", 1, v2(t, "F", "a", 1, 0, 0, "zone", strings.Repeat("x", 6000), "quests", strings.Repeat("q", 6000)))
	if c.ApplyV2("s", 2, v2(t, "D", "a", 2, 1, 0, "zone@", "=0:6000\n=0:6000\n")) {
		t.Fatal("oversized complete state accepted")
	}
	if _, ok := applyPatch(strings.Repeat("z", 8000), "=0:8000\n=0:8000\n"); ok {
		t.Fatal("oversized field accepted")
	}
	// The prefix of é and the suffix of ê fit together as one valid rune.
	if got, ok := applyPatch("é", "=0:1\n+1\n\xaa"); !ok || got != "ê" {
		t.Fatalf("byte offsets failed, got %q", got)
	}
}
