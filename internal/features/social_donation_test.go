package features

import (
	"testing"

	"go.mau.fi/whatsmeow/types"
)

func TestResolveDonationRecipientCanonicalizesMentionedLID(t *testing.T) {
	lid := types.NewJID("99887766", types.HiddenUserServer)
	phone := types.NewJID("628123456789", types.DefaultUserServer)
	participants := []types.GroupParticipant{{JID: lid, LID: lid, PhoneNumber: phone}}

	got, ok := resolveDonationRecipientJID(participants, lid.String())
	if !ok {
		t.Fatal("expected mention to resolve")
	}
	if got != phone {
		t.Fatalf("recipient JID=%s, want canonical phone JID %s", got, phone)
	}
}

func TestResolveDonationRecipientKeepsPhoneJIDAndRejectsUnmappedLID(t *testing.T) {
	phone := types.NewJID("628123456789", types.DefaultUserServer)
	got, ok := resolveDonationRecipientJID([]types.GroupParticipant{{JID: phone, PhoneNumber: phone}}, phone.String())
	if !ok || got != phone {
		t.Fatalf("phone recipient=%s ok=%v", got, ok)
	}

	lid := types.NewJID("99887766", types.HiddenUserServer)
	if _, ok := resolveDonationRecipientJID([]types.GroupParticipant{{JID: lid, LID: lid}}, lid.String()); ok {
		t.Fatal("unmapped LID must not create a separate coin profile")
	}
}

func TestDonationCreditsCanonicalRecipientProfile(t *testing.T) {
	store, err := NewSocialStore(t.TempDir() + "/social.json")
	if err != nil {
		t.Fatal(err)
	}
	from := types.NewJID("628000000001", types.DefaultUserServer)
	lid := types.NewJID("99887766", types.HiddenUserServer)
	phone := types.NewJID("628123456789", types.DefaultUserServer)
	store.AddReward(from.String(), "Sender", 0, 800, false)
	store.AddReward(phone.String(), "Receiver", 0, 300, false)

	resolved, ok := resolveDonationRecipientJID([]types.GroupParticipant{{JID: lid, LID: lid, PhoneNumber: phone}}, lid.String())
	if !ok {
		t.Fatal("could not resolve receiver")
	}
	updatedFrom, updatedTo, ok := store.TransferCoins(from.String(), "Sender", resolved.String(), "Receiver", 66)
	if !ok {
		t.Fatal("transfer unexpectedly failed")
	}
	if updatedFrom.Coins != 934 || updatedTo.Coins != 566 {
		t.Fatalf("balances after donation: sender=%d receiver=%d", updatedFrom.Coins, updatedTo.Coins)
	}
	if got := store.GetProfile(phone.String(), "Receiver").Coins; got != 566 {
		t.Fatalf("canonical receiver profile balance=%d, want 566", got)
	}
}
