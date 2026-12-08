package features

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestInjectCoinsAddsToExistingWhatsAppProfileAndPersists(t *testing.T) {
	path := filepath.Join(t.TempDir(), "social.json")
	raw, _ := json.Marshal(socialData{Users: map[string]*UserProfile{"628123456789@s.whatsapp.net": {JID: "628123456789@s.whatsapp.net", Name: "Target", Coins: 550}}, AFK: map[string]*AFKState{}, Groups: map[string]*GroupSettings{}, Redeems: map[string]*RedeemRequest{}})
	if err := os.WriteFile(path, raw, 0644); err != nil {
		t.Fatal(err)
	}
	store, err := NewSocialStore(path)
	if err != nil {
		t.Fatal(err)
	}

	profile, ok := store.InjectCoins("628123456789@s.whatsapp.net", 150)
	if !ok || profile.Coins != 700 {
		t.Fatalf("profile=%+v ok=%v; want 700 coins", profile, ok)
	}
	reloaded, err := NewSocialStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := reloaded.GetProfile("628123456789@s.whatsapp.net", "").Coins; got != 700 {
		t.Fatalf("persisted coins=%d, want 700", got)
	}
}

func TestInjectCoinsRejectsInvalidAmountAndJID(t *testing.T) {
	store, err := NewSocialStore(filepath.Join(t.TempDir(), "social.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		jid    string
		amount int
	}{{"628123456789@s.whatsapp.net", 0}, {"628123456789@s.whatsapp.net", -1}, {"bad@s.whatsapp.net", 10}, {"99887766@lid", 10}} {
		if _, ok := store.InjectCoins(tc.jid, tc.amount); ok {
			t.Fatalf("accepted jid=%q amount=%d", tc.jid, tc.amount)
		}
	}
}
