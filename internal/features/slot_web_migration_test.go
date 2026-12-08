package features

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSlotWebTransferIsReservedOnceAndPersists(t *testing.T) {
	path := filepath.Join(t.TempDir(), "social.json")
	store, err := NewSocialStore(path)
	if err != nil {
		t.Fatal(err)
	}

	first, ok := store.PrepareSlotWebTransfer("628123456789@s.whatsapp.net", "Bendu", "bendo")
	if !ok || first.Amount != 200 || first.Username != "bendo" || first.Status != "pending" || first.ID == "" {
		t.Fatalf("unexpected prepared transfer: %+v ok=%v", first, ok)
	}
	if got := store.GetProfile("628123456789@s.whatsapp.net", "Bendu").Coins; got != 0 {
		t.Fatalf("source balance after reserve = %d, want 0", got)
	}

	reloaded, err := NewSocialStore(path)
	if err != nil {
		t.Fatal(err)
	}
	retry, ok := reloaded.PrepareSlotWebTransfer("628123456789@s.whatsapp.net", "Bendu", "bendo")
	if !ok || retry.ID != first.ID || retry.Amount != first.Amount {
		t.Fatalf("retry created a different transfer: %+v ok=%v", retry, ok)
	}
	if !reloaded.CompleteSlotWebTransfer("628123456789@s.whatsapp.net", first.ID) {
		t.Fatal("expected transfer completion to persist")
	}
	if !reloaded.WebWalletMigrated("628123456789@s.whatsapp.net") {
		t.Fatal("expected wallet migration tombstone")
	}
	again, ok := reloaded.PrepareSlotWebTransfer("628123456789@s.whatsapp.net", "Bendu", "bendo")
	if !ok || again.ID != first.ID || again.Status != "complete" {
		t.Fatalf("completed migration was not idempotent: %+v ok=%v", again, ok)
	}
}

func TestPartialSlotWebTransfersDeductOnlyRequestedAmountAndAllowAnotherTransfer(t *testing.T) {
	path := filepath.Join(t.TempDir(), "social.json")
	store, err := NewSocialStore(path)
	if err != nil {
		t.Fatal(err)
	}
	jid := "628123456789@s.whatsapp.net"
	store.GetProfile(jid, "Bendu") // initializes the test wallet with 200 coins

	first, ok := store.PrepareSlotWebTransferAmount(jid, "Bendu", "bendo", 50)
	if !ok || first.Amount != 50 || first.Status != "pending" {
		t.Fatalf("first partial transfer = %+v ok=%v", first, ok)
	}
	if got := store.GetProfile(jid, "Bendu").Coins; got != 150 {
		t.Fatalf("source balance after moving 50 = %d, want 150", got)
	}
	retry, ok := store.PrepareSlotWebTransferAmount(jid, "Bendu", "bendo", 50)
	if !ok || retry.ID != first.ID {
		t.Fatalf("retry did not reuse pending transfer: %+v ok=%v", retry, ok)
	}
	if !store.CompleteSlotWebTransfer(jid, first.ID) {
		t.Fatal("first transfer should complete")
	}
	second, ok := store.PrepareSlotWebTransferAmount(jid, "Bendu", "bendo", 60)
	if !ok || second.ID == first.ID || second.Amount != 60 {
		t.Fatalf("second transfer = %+v ok=%v", second, ok)
	}
	if got := store.GetProfile(jid, "Bendu").Coins; got != 90 {
		t.Fatalf("source balance after second move = %d, want 90", got)
	}
}

func TestPartialSlotWebTransferCannotSpendBelowMinimum(t *testing.T) {
	store, err := NewSocialStore(filepath.Join(t.TempDir(), "social.json"))
	if err != nil {
		t.Fatal(err)
	}
	jid := "628123456789@s.whatsapp.net"
	store.GetProfile(jid, "Bendu")
	if _, ok := store.PrepareSlotWebTransferAmount(jid, "Bendu", "bendo", 191); ok {
		t.Fatal("transfer should preserve the 10-coin minimum")
	}
	if got := store.GetProfile(jid, "Bendu").Coins; got != 200 {
		t.Fatalf("balance changed after rejected transfer: %d", got)
	}
}

func TestTransferredZeroBalanceIsNotReinitializedOnRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "social.json")
	store, err := NewSocialStore(path)
	if err != nil {
		t.Fatal(err)
	}
	transfer, ok := store.PrepareSlotWebTransfer("628987654321@s.whatsapp.net", "Agos", "agos")
	if !ok || transfer.Amount != 200 {
		t.Fatalf("new account transfer = %+v ok=%v", transfer, ok)
	}
	reloaded, err := NewSocialStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := reloaded.GetProfile("628987654321@s.whatsapp.net", "Agos").Coins; got != 0 {
		t.Fatalf("transferred zero balance became %d after restart", got)
	}
}

func TestSlotMigrationStoreFileIsPrivate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "social.json")
	store, err := NewSocialStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := store.PrepareSlotWebTransfer("628123456789@s.whatsapp.net", "Bendo", "bendo"); !ok {
		t.Fatal("expected transfer reservation")
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Fatalf("social store permissions = %04o, want 0600", got)
	}
}
