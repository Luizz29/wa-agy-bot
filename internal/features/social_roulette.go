package features

import (
	"context"
	"fmt"
	"strings"

	"go.mau.fi/whatsmeow/types"

	"wa-agy-bot/internal/bot"
)

func registerRouletteCommand(r *bot.Router, prefix string) {
	r.RegisterCommand(bot.Command{
		Name:        "roulete",
		Aliases:     []string{"roulette"},
		Category:    "🏆 XP, Fun & Mini-Games",
		Usage:       fmt.Sprintf("%sroulete <kata/kriteria> [@anggota ...]", prefix),
		Description: "Mention satu anggota secara acak; jika ada mention, kandidat berasal dari daftar itu, jika tidak dari seluruh grup",
		Handler: func(ctx context.Context, ic *bot.IncomingContext) error {
			if ic.Event == nil {
				return fmt.Errorf("roulete requires an incoming message event")
			}
			if !ic.Event.Info.IsGroup {
				return ic.Reply(ctx, "Fitur roulete hanya bisa dipakai di grup.")
			}
			keyword := normalizeRouletteKeyword(ic.RawArgs)
			if keyword == "" {
				return ic.Reply(ctx, fmt.Sprintf("Cara pakai: %sroulete <kata/kriteria>, contoh: %sroulete hama", prefix, prefix))
			}

			groupInfo, err := ic.Client.WA.GetGroupInfo(ctx, ic.Event.Info.Chat)
			if err != nil || groupInfo == nil {
				return ic.Reply(ctx, "Gagal mengambil daftar anggota grup. Coba lagi sebentar.")
			}
			participants := groupInfo.Participants
			if mentioned := extractMentionedJIDs(ic.Event.Message); len(mentioned) > 0 {
				participants = filterRouletteParticipantsByMention(participants, mentioned)
				if len(participants) == 0 {
					return ic.Reply(ctx, "Mention yang kamu masukkan tidak cocok dengan anggota grup.")
				}
			}
			var botJID types.JID
			if ic.Client.WA.Store != nil && ic.Client.WA.Store.ID != nil {
				botJID = ic.Client.WA.Store.ID.ToNonAD()
			}
			winner, ok := pickRouletteParticipant(participants, botJID, randInt)
			if !ok {
				return ic.Reply(ctx, "Belum ada anggota grup lain yang bisa dipilih.")
			}

			mentionJID := winner.JID.ToNonAD()
			displayNumber := winner.PhoneNumber.User
			if displayNumber == "" {
				displayNumber = mentionJID.User
			}
			text := fmt.Sprintf("🎲 Yang paling *%s* adalah @%s!", keyword, displayNumber)
			return ic.Client.SendTextWithMentions(ctx, ic.Event.Info.Chat, text, []string{mentionJID.String()})
		},
	})
}

func normalizeRouletteKeyword(raw string) string {
	keyword := strings.TrimSpace(raw)
	if mentionIndex := strings.Index(keyword, "@"); mentionIndex >= 0 {
		keyword = strings.TrimSpace(keyword[:mentionIndex])
	}
	if len(keyword) >= 2 {
		first, last := keyword[0], keyword[len(keyword)-1]
		if (first == '"' && last == '"') || (first == '\'' && last == '\'') || (first == '`' && last == '`') {
			keyword = keyword[1 : len(keyword)-1]
		}
	}
	return strings.Join(strings.Fields(keyword), " ")
}

func filterRouletteParticipantsByMention(participants []types.GroupParticipant, mentioned []string) []types.GroupParticipant {
	targets := make(map[string]bool, len(mentioned)*2)
	for _, raw := range mentioned {
		jid, err := types.ParseJID(strings.TrimPrefix(strings.TrimSpace(raw), "@"))
		if err != nil || jid.IsEmpty() {
			continue
		}
		jid = jid.ToNonAD()
		targets[jid.String()] = true
		targets["user:"+jid.User] = true
	}
	if len(targets) == 0 {
		return nil
	}

	filtered := make([]types.GroupParticipant, 0, len(mentioned))
	seen := make(map[string]bool, len(mentioned))
	for _, participant := range participants {
		ids := []types.JID{participant.JID, participant.PhoneNumber, participant.LID}
		matched := false
		for _, jid := range ids {
			if jid.IsEmpty() {
				continue
			}
			jid = jid.ToNonAD()
			if targets[jid.String()] || targets["user:"+jid.User] {
				matched = true
				break
			}
		}
		key := participant.JID.ToNonAD().String()
		if matched && !seen[key] {
			seen[key] = true
			filtered = append(filtered, participant)
		}
	}
	return filtered
}

func pickRouletteParticipant(participants []types.GroupParticipant, botJID types.JID, index func(int) int) (types.GroupParticipant, bool) {
	candidates := make([]types.GroupParticipant, 0, len(participants))
	seen := make(map[string]bool, len(participants))
	botJID = botJID.ToNonAD()
	for _, participant := range participants {
		jid := participant.JID.ToNonAD()
		if jid.IsEmpty() {
			jid = participant.PhoneNumber.ToNonAD()
		}
		if jid.IsEmpty() {
			jid = participant.LID.ToNonAD()
		}
		if jid.IsEmpty() || (!botJID.IsEmpty() && (jid == botJID || participant.PhoneNumber.ToNonAD() == botJID)) {
			continue
		}
		key := jid.String()
		if !participant.PhoneNumber.IsEmpty() {
			key = participant.PhoneNumber.ToNonAD().String()
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		participant.JID = jid
		candidates = append(candidates, participant)
	}
	if len(candidates) == 0 {
		return types.GroupParticipant{}, false
	}
	if index == nil {
		index = randInt
	}
	picked := index(len(candidates))
	if picked < 0 || picked >= len(candidates) {
		picked = 0
	}
	return candidates[picked], true
}
