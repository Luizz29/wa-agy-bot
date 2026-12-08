package features

import (
	"path/filepath"
	"testing"
)

func TestSlotWinOnceIsConsumedOnlyByTargetAllInAndSurvivesRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "one-shot-win.json")
	store, err := NewSlotWinOnceStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Arm("085109530999"); err != nil {
		t.Fatal(err)
	}

	if consumeSlotWinForBet(store, "6285109530999", "x64", SlotBet{AllIn: false}) {
		t.Fatal("ordinary wager must not consume the one-time win")
	}
	if consumeSlotWinForBet(store, "6285111111111", "all-in", SlotBet{AllIn: true}) {
		t.Fatal("another player must not receive the one-time win")
	}
	if consumeSlotWinForBet(store, "6285109530999", "all", SlotBet{AllIn: true}) {
		t.Fatal("alternate all-in spellings must not consume the one-time win")
	}
	if !consumeSlotWinForBet(store, "6285109530999", "all-in", SlotBet{AllIn: true}) {
		t.Fatal("target's explicit all-in should consume the armed win")
	}

	reloaded, err := NewSlotWinOnceStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if consumeSlotWinForBet(reloaded, "6285109530999", "all-in", SlotBet{AllIn: true}) {
		t.Fatal("the one-time win must not be reusable after restart")
	}
}

func TestSlotWinOnceRecognizesOnlyExactAllInSpelling(t *testing.T) {
	for _, raw := range []string{"all-in", " ALL-IN "} {
		if !isExplicitSlotAllIn(raw) {
			t.Errorf("%q should be the one-time all-in trigger", raw)
		}
	}
	for _, raw := range []string{"all", "allin", "x64", ""} {
		if isExplicitSlotAllIn(raw) {
			t.Errorf("%q must not trigger the one-time win", raw)
		}
	}
}
