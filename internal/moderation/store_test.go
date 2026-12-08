package moderation

import (
	"path/filepath"
	"testing"
)

func TestBanUnbanAndPhoneNormalization(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "bans.json"))
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}

	group := "120363001@g.us"
	store.Ban(BanEntry{
		GroupJID:    group,
		PrimaryJID:  "123456789@lid",
		PhoneDigits: "62897217612",
		LIDUser:     "123456789",
		DisplayTag:  "62897217612",
		Reason:      "spamming links",
		BannedBy:    "Admin",
	})

	// Matches by LID
	if _, ok := store.IsBanned(group, "123456789@lid", "", "123456789"); !ok {
		t.Fatal("expected ban match by LID")
	}

	// Matches by local 08... phone format!
	if _, ok := store.IsBanned(group, "", "0897217612", ""); !ok {
		t.Fatal("expected ban match by 08... local phone format")
	}

	// Unban using 08... format removes the entry!
	removed, ok := store.Unban(group, "@0897217612")
	if !ok || removed.Reason != "spamming links" {
		t.Fatalf("expected unban via @08... to succeed, got %+v %v", removed, ok)
	}

	if _, stillBanned := store.IsBanned(group, "123456789@lid", "62897217612", "123456789"); stillBanned {
		t.Fatal("expected user to no longer be banned after Unban")
	}
}
