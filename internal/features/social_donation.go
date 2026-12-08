package features

import (
	"strings"

	"go.mau.fi/whatsmeow/types"
)

// resolveDonationRecipientJID maps a native group mention to the phone JID used
// as the canonical key in SocialStore. Returning an unmapped LID would create a
// second profile and make the credit appear missing to the recipient.
func resolveDonationRecipientJID(participants []types.GroupParticipant, rawMention string) (types.JID, bool) {
	mentioned, err := types.ParseJID(strings.TrimPrefix(strings.TrimSpace(rawMention), "@"))
	if err != nil || mentioned.IsEmpty() {
		return types.JID{}, false
	}
	participant, ok := findParticipant(participants, mentioned.User)
	if !ok {
		return types.JID{}, false
	}
	if !participant.PhoneNumber.IsEmpty() && participant.PhoneNumber.Server == types.DefaultUserServer {
		return participant.PhoneNumber.ToNonAD(), true
	}
	if !participant.JID.IsEmpty() && participant.JID.Server == types.DefaultUserServer {
		return participant.JID.ToNonAD(), true
	}
	return types.JID{}, false
}
