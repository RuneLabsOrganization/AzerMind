package bridge

import "testing"

func TestCursorObservationsRemovedWithoutLosingExplicitSelections(t *testing.T) {
	prompt := "Cursor item: [[item:10:Hidden]]\nCompare with [[item:2:Explicit]].\nCursor npc: [[npc:11:Private]]\nThanks!"
	want := "Compare with [[item:2:Explicit]].\nThanks!"
	if got := withoutObservations(prompt); got != want {
		t.Errorf("redacted text = %q, want %q", got, want)
	}
}
