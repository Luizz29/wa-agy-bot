package features

import "testing"

func TestFormatCoinsBalanceShowsOnlyOwnBalance(t *testing.T) {
	got := formatCoinsBalance("Bintang", 1250)
	want := "🪙 *Saldo Coin Bintang*\nKamu punya *1.250 coin*."
	if got != want {
		t.Fatalf("formatCoinsBalance() = %q, want %q", got, want)
	}
}
