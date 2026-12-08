package features

import (
	"path/filepath"
	"testing"
)

func TestSlotWinRatesTrackPerPlayerAndGroupAndPersist(t *testing.T) {
	path := filepath.Join(t.TempDir(), "social.json")
	store, err := NewSocialStore(path)
	if err != nil {
		t.Fatal(err)
	}
	store.RecordSlotResult("group-a@g.us", "alice@s.whatsapp.net", "Alice", true)
	store.RecordSlotResult("group-a@g.us", "alice@s.whatsapp.net", "Alice", false)
	store.RecordSlotResult("group-a@g.us", "bob@s.whatsapp.net", "Bob", true)
	store.RecordSlotResult("group-b@g.us", "alice@s.whatsapp.net", "Alice", true)

	got := store.SlotWinRates("group-a@g.us")
	if len(got) != 2 {
		t.Fatalf("players in group A = %d, want 2", len(got))
	}
	if got[0].JID != "bob@s.whatsapp.net" || got[0].Games != 1 || got[0].Wins != 1 {
		t.Fatalf("first stats = %+v, want Bob 1/1", got[0])
	}
	if got[1].JID != "alice@s.whatsapp.net" || got[1].Games != 2 || got[1].Wins != 1 {
		t.Fatalf("second stats = %+v, want Alice 1/2", got[1])
	}
	reloaded, err := NewSocialStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := reloaded.SlotWinRates("group-a@g.us"); len(got) != 2 || got[1].Wins != 1 || got[1].Games != 2 {
		t.Fatalf("persisted stats = %+v", got)
	}
}
