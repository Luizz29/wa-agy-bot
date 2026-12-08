package features

import "testing"

func TestFormatSlotWinRates(t *testing.T) {
	got := formatSlotWinRates([]SlotWinRate{{Name: "Alice", Games: 3, Wins: 2}, {Name: "Bob", Games: 1, Wins: 0}})
	want := "🎰 *Winrate Slots Grup*\n\n1. Alice — *66.7%* (2/3 menang)\n2. Bob — *0.0%* (0/1 menang)"
	if got != want {
		t.Fatalf("formatSlotWinRates() = %q, want %q", got, want)
	}
}
