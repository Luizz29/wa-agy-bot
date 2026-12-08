package features

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"wa-agy-bot/internal/bot"
)

func RegisterSlotApprovalCommand(r *bot.Router, social *SocialStore, prefix string) {
	r.RegisterCommand(bot.Command{
		Name: "approve", Category: "🏆 XP, Fun & Mini-Games",
		Usage:       prefix + "approve <jumlah|id:request>",
		Description: "Approve a pending slot coin request directed to you in this group",
		Handler: func(ctx context.Context, ic *bot.IncomingContext) error {
			if ic.Event == nil || !ic.Event.Info.IsGroup {
				return ic.Reply(ctx, "Persetujuan request coin hanya tersedia di grup asal.")
			}
			if len(ic.Args) != 1 {
				return ic.Reply(ctx, "Format: "+prefix+"approve <jumlah> atau "+prefix+"approve id:<request>")
			}
			var req SlotCoinRequest
			var ok bool
			if strings.HasPrefix(strings.ToLower(ic.Args[0]), "id:") {
				id := strings.TrimSpace(ic.Args[0][3:])
				if id == "" {
					return ic.Reply(ctx, "Format: "+prefix+"approve id:<request>")
				}
				req, ok = social.ApproveSlotCoinRequestByID(ic.SenderJID.ToNonAD().String(), ic.Event.Info.Chat.ToNonAD().String(), id)
			} else {
				amount, err := strconv.Atoi(ic.Args[0])
				if err != nil || amount < 1 || amount > 1_000_000 {
					return ic.Reply(ctx, "Jumlah harus antara 1 sampai 1.000.000 coin, atau gunakan id:<request>.")
				}
				req, ok = social.ApproveSlotCoinRequest(ic.SenderJID.ToNonAD().String(), ic.Event.Info.Chat.ToNonAD().String(), amount)
			}
			if !ok {
				return ic.Reply(ctx, "Tidak ada request cocok, request ambigu, saldo approver harus tersisa 10 coin, atau saldo penerima tidak tersedia.")
			}
			text := fmt.Sprintf("✅ Request #%s disetujui. %d coin dipindahkan dari approver ke @%s.", req.ID, req.Amount, strings.TrimSuffix(req.RequesterJID, "@s.whatsapp.net"))
			return ic.Client.SendTextWithMentions(ctx, ic.Event.Info.Chat, text, []string{req.RequesterJID})
		},
	})
	r.RegisterCommand(bot.Command{
		Name: "slotrequests", Category: "🏆 XP, Fun & Mini-Games",
		Usage:       prefix + "slotrequests",
		Description: "List pending slot coin requests directed to you in this group",
		Handler: func(ctx context.Context, ic *bot.IncomingContext) error {
			if ic.Event == nil || !ic.Event.Info.IsGroup {
				return ic.Reply(ctx, "Daftar request coin hanya tersedia di grup asal.")
			}
			pending := social.PendingSlotCoinRequestsForApprover(ic.SenderJID.ToNonAD().String(), ic.Event.Info.Chat.ToNonAD().String())
			if len(pending) == 0 {
				return ic.Reply(ctx, "Tidak ada request coin slots yang menunggu persetujuanmu di grup ini.")
			}
			var b strings.Builder
			b.WriteString("🪙 *Request coin slots untukmu:*\n")
			for _, req := range pending {
				b.WriteString(fmt.Sprintf("\n• #%s — %s meminta %d coin. Setujui: `%sapprove id:%s`", req.ID, req.RequesterName, req.Amount, prefix, req.ID))
			}
			return ic.Reply(ctx, b.String())
		},
	})
}
