package features

import (
	"testing"

	"go.mau.fi/whatsmeow/types"
)

func TestGroupSlotApproversDeduplicateAndExcludeRequesterAndBot(t *testing.T) {
	requester := types.NewJID("628111", types.DefaultUserServer)
	botJID := types.NewJID("628999", types.DefaultUserServer)
	participants := []types.GroupParticipant{
		{JID: requester, PhoneNumber: requester},
		{JID: botJID, PhoneNumber: botJID},
		{JID: types.NewJID("lid-a", types.HiddenUserServer), PhoneNumber: types.NewJID("628222", types.DefaultUserServer)},
		{JID: types.NewJID("lid-b", types.HiddenUserServer), PhoneNumber: types.NewJID("628222", types.DefaultUserServer)},
		{JID: types.NewJID("lid-c", types.HiddenUserServer)},
	}
	got := groupSlotApprovers(participants, requester, botJID)
	if len(got) != 1 || got[0].JID != "628222@s.whatsapp.net" {
		t.Fatalf("approvers = %+v, want one canonical phone JID", got)
	}
}
