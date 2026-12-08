package features

import (
	"context"
	"crypto/rand"
	"fmt"
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"time"

	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"

	"wa-agy-bot/internal/bot"
)

var waInviteLinkRe = regexp.MustCompile(`(?i)chat\.whatsapp\.com/[A-Za-z0-9]{10,}`)

var eightBallAnswers = []string{
	"🎱 Sudah pasti 100%!",
	"🎱 Tanda-tandanya sangat positif!",
	"🎱 Gas terus, jangan ragu!",
	"🎱 Kemungkinan besar iya.",
	"🎱 Masih abu-abu, coba tanya lagi nanti.",
	"🎱 Fokus dulu ngopi, baru pikirkan lagi.",
	"🎱 Jangan terlalu berharap dulu.",
	"🎱 Kayaknya kurang bagus idenya 😅",
	"🎱 Lebih baik cari rencana cadangan!",
}

var slotSymbols = []string{"🍒", "🍋", "🍇", "🔔", "💎", "7️⃣"}

// RegisterSocialAndFunFeatures wires:
// `!daily`, `!rank`, `!leaderboard` (`!top`), `!suit` (`!rps`), `!slots` (`!spin`),
// `!decide`, `!roulete` (`!roulette`), `!8ball`, `!afk`, `!welcome`, and `!antilink`!
func RegisterSocialAndFunFeatures(r *bot.Router, social *SocialStore, slots *SlotConfigStore, slotWinOnce *SlotWinOnceStore, prefix string) {
	registerRouletteCommand(r, prefix)

	// !reedem — choose a reward; coins are charged only on admin approval.
	r.RegisterCommand(bot.Command{
		Name:        "reedem",
		Aliases:     []string{"redeem"},
		Category:    "🏆 XP, Fun & Mini-Games",
		Usage:       fmt.Sprintf("%sreedem [1-4]", prefix),
		Description: "Request a reward for 50,000 coins; pending admin approval",
		Handler: func(ctx context.Context, ic *bot.IncomingContext) error {
			rewards := []string{"AI Gemini Pro", "AI Gemini Plus", "AI Mocin Uncensored", "ChatGPT $50 credit"}
			if len(ic.Args) == 0 {
				return ic.Reply(ctx, "🎁 *Hadiah redeem (50.000 coin)*\n1. AI Gemini Pro\n2. AI Gemini Plus\n3. AI Mocin Uncensored\n4. Credit ChatGPT $50\n\nPilih dengan `"+prefix+"reedem <nomor>`. Permintaan menunggu persetujuan admin; coin baru dipotong jika disetujui. Hadiah tidak dikirim otomatis oleh bot.")
			}
			choice, err := strconv.Atoi(ic.Args[0])
			if err != nil || choice < 1 || choice > len(rewards) {
				return ic.Reply(ctx, fmt.Sprintf("Pilih nomor 1–4: `%sreedem 1` sampai `%sreedem 4`.", prefix, prefix))
			}
			req, prof, ok := social.CreateRedeemRequest(ic.SenderJID.String(), ic.SenderName, rewards[choice-1])
			if !ok {
				if prof.Coins < RedeemCost {
					return ic.Reply(ctx, fmt.Sprintf("Saldo belum cukup. Butuh 50.000 coin; saldo kamu %d.", prof.Coins))
				}
				return ic.Reply(ctx, "Kamu masih punya permintaan redeem yang menunggu keputusan admin.")
			}
			adminJID := types.NewJID("6285109530999", types.DefaultUserServer)
			adminText := fmt.Sprintf("🎁 Permintaan redeem #%s\nUser: %s (%s)\nHadiah: %s\nSaldo saat request: %d coin\nSetujui dan potong coin dengan `%sredeemapprove %s`.", req.ID, req.Name, req.JID, req.Reward, prof.Coins, prefix, req.ID)
			if err := ic.Client.SendText(ctx, adminJID, adminText); err != nil {
				return ic.Reply(ctx, fmt.Sprintf("Permintaan #%s tersimpan, tetapi notifikasi admin gagal dikirim. Hubungi admin langsung; coin belum dipotong.", req.ID))
			}
			return ic.Reply(ctx, fmt.Sprintf("Permintaan #%s untuk *%s* dikirim ke admin dan menunggu persetujuan. Coin belum dipotong; bot tidak mengirim hadiah otomatis.", req.ID, req.Reward))
		},
	})

	r.RegisterCommand(bot.Command{
		Name:        "redeemapprove",
		Category:    "🏆 XP, Fun & Mini-Games",
		Usage:       fmt.Sprintf("%sredeemapprove <id>", prefix),
		Description: "Approve a pending redeem request (admin only)",
		Handler: func(ctx context.Context, ic *bot.IncomingContext) error {
			if !isRedeemAdmin(ic.SenderJID.User) {
				return ic.Reply(ctx, "Perintah ini khusus admin redeem.")
			}
			if len(ic.Args) != 1 {
				return ic.Reply(ctx, fmt.Sprintf("Gunakan `%sredeemapprove <id>`.", prefix))
			}
			req, prof, ok := social.ApproveRedeemRequest(ic.Args[0])
			if !ok {
				return ic.Reply(ctx, "Permintaan tidak ditemukan, sudah diproses, atau saldo user tidak lagi cukup.")
			}
			if err := ic.Client.SendText(ctx, types.NewJID(strings.TrimSuffix(req.JID, "@s.whatsapp.net"), types.DefaultUserServer), fmt.Sprintf("Permintaan redeem #%s disetujui untuk *%s*. 50.000 coin telah dipotong (saldo: %d). Silakan hubungi admin untuk pemenuhan hadiah; bot tidak mengirimnya otomatis.", req.ID, req.Reward, prof.Coins)); err != nil {
				return ic.Reply(ctx, fmt.Sprintf("Redeem #%s disetujui dan coin dipotong, tetapi notifikasi user gagal.", req.ID))
			}
			return ic.Reply(ctx, fmt.Sprintf("Redeem #%s disetujui. 50.000 coin dipotong; saldo user sekarang %d. Pastikan hadiah dipenuhi manual.", req.ID, prof.Coins))
		},
	})

	// Group Join Hook: Welcome Banner (`!welcome on`)
	r.OnGroupInfo(func(ctx context.Context, client *bot.Client, evt *events.GroupInfo) {
		if len(evt.Join) == 0 {
			return
		}
		groupKey := evt.JID.ToNonAD().String()
		gs := social.GetGroupSettings(groupKey)
		if !gs.WelcomeEnabled {
			return
		}
		tmpl := gs.WelcomeText
		if strings.TrimSpace(tmpl) == "" {
			tmpl = "👋 Selamat datang {user} di grup! Ketik `" + prefix + "help` untuk melihat fitur bot."
		}
		for _, joined := range evt.Join {
			j := joined.ToNonAD()
			tag := "@" + j.User
			msg := strings.ReplaceAll(tmpl, "{user}", tag)
			if !strings.Contains(msg, tag) {
				msg = tag + " — " + msg
			}
			_ = client.SendTextWithMentions(ctx, evt.JID, msg, []string{j.String()})
		}
	})

	// Middleware:
	// 1) Group Anti-Invite-Link Guard (`!antilink on`)
	// 2) AFK Auto-Return + AFK Mention/Reply Auto-Responder!
	r.Use(func(ctx context.Context, ic *bot.IncomingContext) bool {
		// Anti-Invite-Link check for non-admins in groups
		if ic.Event.Info.IsGroup && !ic.IsOwner && waInviteLinkRe.MatchString(ic.Text) {
			gs := social.GetGroupSettings(ic.ChatKey)
			if gs.AntiLink {
				if gInfo, err := ic.Client.WA.GetGroupInfo(ctx, ic.Event.Info.Chat); err == nil {
					isAdmin := false
					rawSender := ic.Event.Info.Sender.ToNonAD()
					for _, p := range gInfo.Participants {
						if participantMatchesUser(p, rawSender.User, ic.SenderJID.User) && (p.IsAdmin || p.IsSuperAdmin) {
							isAdmin = true
							break
						}
					}
					if !isAdmin {
						_ = ic.Reply(ctx, "🚫 *Anti-Link Active!* Sharing WhatsApp group invite links is not allowed here.")
						return false
					}
				}
			}
		}

		// Clear sender's AFK if they speak (unless they are currently running `!afk`!)
		if ic.Command != "afk" {
			if prev, wasAFK := social.ClearAFK(ic.SenderJID.String()); wasAFK {
				dur := time.Since(prev.Since).Round(time.Second)
				_ = ic.Reply(ctx, fmt.Sprintf("👋 Welcome back, *%s*! Your AFK status was cleared (away for `%s`).", ic.SenderName, dur))
			}
		}

		// Notify if anyone @mentioned or replied to an AFK user
		notified := make(map[string]bool)
		var targets []string
		targets = append(targets, extractMentionedJIDs(ic.Event.Message)...)
		if qp := extractQuotedParticipant(ic.Event.Message); qp != "" {
			targets = append(targets, qp)
		}
		for _, t := range targets {
			if st, isAFK := social.GetAFK(t); isAFK && st.JID != ic.SenderJID.String() && !notified[st.JID] {
				notified[st.JID] = true
				ago := time.Since(st.Since).Round(time.Second)
				_ = ic.Reply(ctx, fmt.Sprintf("💤 *%s* is currently AFK (%s ago):\n_%s_", st.Name, ago, st.Reason))
			}
		}
		return true
	})

	// !coins — show the sender's own coin balance
	r.RegisterCommand(bot.Command{
		Name:        "coins",
		Category:    "🏆 XP, Fun & Mini-Games",
		Usage:       fmt.Sprintf("%scoins", prefix),
		Description: "View your own arcade coin balance",
		Handler: func(ctx context.Context, ic *bot.IncomingContext) error {
			profile := social.GetProfile(ic.SenderJID.String(), ic.SenderName)
			return ic.Reply(ctx, formatCoinsBalance(profile.Name, profile.Coins))
		},
	})

	// 13a. !daily — Daily Check-In Streak & Coins
	r.RegisterCommand(bot.Command{
		Name:        "daily",
		Aliases:     []string{"checkin", "absen"},
		Category:    "🏆 XP, Fun & Mini-Games",
		Usage:       fmt.Sprintf("%sdaily", prefix),
		Description: "Claim your daily XP & Arcade Coins check-in streak",
		Handler: func(ctx context.Context, ic *bot.IncomingContext) error {
			prof, ok, wait := social.ClaimDaily(ic.SenderJID.String(), ic.SenderName, time.Now())
			if !ok {
				return ic.Reply(ctx, fmt.Sprintf("⏳ You already claimed your daily reward! Come back in *%s*.", wait.Round(time.Minute)))
			}
			return ic.Reply(ctx, fmt.Sprintf(
				"🎁 *Daily Check-In Claimed!*\n\n"+
					"• *Streak:* 🔥 `%d day(s)`\n"+
					"• *XP:* `%d XP` (Level %d)\n"+
					"• *Balance:* `🪙 %d Coins`",
				prof.Streak, prof.XP, levelFromXP(prof.XP), prof.Coins,
			))
		},
	})

	// 13b. !rank & !leaderboard (!top)
	r.RegisterCommand(bot.Command{
		Name:        "rank",
		Aliases:     []string{"profile", "level", "xp"},
		Category:    "🏆 XP, Fun & Mini-Games",
		Usage:       fmt.Sprintf("%srank", prefix),
		Description: "View your XP level, arcade coins, daily streak, and trivia wins",
		Handler: func(ctx context.Context, ic *bot.IncomingContext) error {
			p := social.GetProfile(ic.SenderJID.String(), ic.SenderName)
			return ic.Reply(ctx, fmt.Sprintf(
				"🏅 *Player Profile — %s*\n\n"+
					"• *Level:* `%d` (`%d XP`)\n"+
					"• *Coins:* `🪙 %d`\n"+
					"• *Daily Streak:* 🔥 `%d`\n"+
					"• *Trivia Wins:* 🧠 `%d`",
				p.Name, levelFromXP(p.XP), p.XP, p.Coins, p.Streak, p.QuizWins,
			))
		},
	})

	r.RegisterCommand(bot.Command{
		Name:        "leaderboard",
		Aliases:     []string{"top", "lb"},
		Category:    "🏆 XP, Fun & Mini-Games",
		Usage:       fmt.Sprintf("%sleaderboard", prefix),
		Description: "Show the top 10 XP & Coin players",
		Handler: func(ctx context.Context, ic *bot.IncomingContext) error {
			top := social.TopUsers(10)
			if len(top) == 0 {
				return ic.Reply(ctx, fmt.Sprintf("🏆 Leaderboard is empty! Claim `%sdaily` or play `%squiz` to get on the board!", prefix, prefix))
			}
			medals := []string{"🥇", "🥈", "🥉"}
			var b strings.Builder
			b.WriteString("🏆 *Global XP Leaderboard*\n\n")
			for i, u := range top {
				badge := fmt.Sprintf("*%d.*", i+1)
				if i < len(medals) {
					badge = medals[i]
				}
				b.WriteString(fmt.Sprintf("%s *%s* — Lv.%d (`%d XP` | `🪙 %d`)\n", badge, u.Name, levelFromXP(u.XP), u.XP, u.Coins))
			}
			return ic.Reply(ctx, strings.TrimSpace(b.String()))
		},
	})

	// 14. !suit / !rps (Rock-Paper-Scissors)
	r.RegisterCommand(bot.Command{
		Name:        "suit",
		Aliases:     []string{"rps"},
		Category:    "🏆 XP, Fun & Mini-Games",
		Usage:       fmt.Sprintf("%ssuit <batu|gunting|kertas>", prefix),
		Description: "Play Rock-Paper-Scissors (Suit) against the bot to earn XP & Coins",
		Handler: func(ctx context.Context, ic *bot.IncomingContext) error {
			if len(ic.Args) == 0 {
				return ic.Reply(ctx, fmt.Sprintf("Usage: `%ssuit batu` | `%ssuit gunting` | `%ssuit kertas` (or `rock`/`paper`/`scissors`)", prefix, prefix, prefix))
			}
			userMove, ok := normalizeRPS(ic.Args[0])
			if !ok {
				return ic.Reply(ctx, "⚠️ Choose `batu` (`rock`), `gunting` (`scissors`), or `kertas` (`paper`).")
			}
			choices := [3]string{"rock", "paper", "scissors"}
			botMove := choices[randInt(3)]

			outcome := rpsOutcome(userMove, botMove)
			var resultLine string
			switch outcome {
			case 1:
				p := social.AddReward(ic.SenderJID.String(), ic.SenderName, 25, 30, false)
				resultLine = fmt.Sprintf("🎉 *You Win!* (+25 XP, +30 Coins → `🪙 %d`)", p.Coins)
			case 0:
				social.AddReward(ic.SenderJID.String(), ic.SenderName, 5, 0, false)
				resultLine = "🤝 *Draw!* (+5 XP)"
			default:
				p := social.AddReward(ic.SenderJID.String(), ic.SenderName, 5, -10, false)
				resultLine = fmt.Sprintf("🤖 *Bot Wins!* (+5 XP, -10 Coins → `🪙 %d`)", p.Coins)
			}

			return ic.Reply(ctx, fmt.Sprintf(
				"✊✋✌️ *Suit / Rock-Paper-Scissors*\n\n"+
					"• *You:* %s\n"+
					"• *Bot:* %s\n\n%s",
				rpsEmoji(userMove), rpsEmoji(botMove), resultLine,
			))
		},
	})

	// !winrates — group leaderboard for slots win percentage
	r.RegisterCommand(bot.Command{
		Name:        "winrates",
		Category:    "🏆 XP, Fun & Mini-Games",
		Usage:       fmt.Sprintf("%swinrates", prefix),
		Description: "Show slots win rates for players who have spun in this group",
		Handler: func(ctx context.Context, ic *bot.IncomingContext) error {
			if ic.Event == nil || !ic.Event.Info.IsGroup {
				return ic.Reply(ctx, "`!winrates` hanya tersedia di grup.")
			}
			return ic.Reply(ctx, formatSlotWinRates(social.SlotWinRates(ic.Event.Info.Chat.ToNonAD().String())))
		},
	})

	// 15. !slots / !spin (Emoji Arcade Slot Machine)
	r.RegisterCommand(bot.Command{
		Name:        "slots",
		Aliases:     []string{"spin"},
		Category:    "🏆 XP, Fun & Mini-Games",
		Usage:       fmt.Sprintf("%sslots [x1|x2|x4|...|all-in] | inbrowser move <jumlah>", prefix),
		Description: "Spin the arcade machine with dashboard-configured bid costs and multipliers",
		Handler: func(ctx context.Context, ic *bot.IncomingContext) error {
			args := strings.TrimSpace(ic.RawArgs)
			if strings.EqualFold(args, "inbrowser") || strings.HasPrefix(strings.ToLower(args), "inbrowser ") {
				amount, err := parseSlotWebMoveAmount(args)
				if err != nil {
					return ic.Reply(ctx, err.Error())
				}
				phone := ic.SenderJID.ToNonAD().User
				account, ok := slotWebAccountForPhone(phone)
				if !ok {
					return ic.Reply(ctx, "Akun Slots web belum dipetakan untuk nomor WhatsApp ini.")
				}
				if err := migrateSlotWalletToWeb(ctx, social, ic.SenderJID.ToNonAD().String(), phone, ic.SenderName, account, amount); err != nil {
					return ic.Reply(ctx, "Pemindahan belum terkonfirmasi dan tidak boleh diulang dengan jumlah lain dulu. Ulangi perintah yang sama setelah beberapa saat.")
				}
				return ic.Reply(ctx, fmt.Sprintf("🎰 %d coin sudah dipindahkan ke akun web `%s`. Saldo bot yang tersisa tetap bisa dimainkan. Masuk di https://slots.luizz.my.id/.", amount, account.Username))
			}
			if ic.RawArgs == "" {
				return ic.Reply(ctx, "🎰 Buka Slots Lounge: https://slots.luizz.my.id/\nPindahkan coin ke web dengan `!slots inbrowser move <jumlah>`. Saldo bot tersisa tetap di bot.")
			}
			if strings.HasPrefix(strings.ToLower(strings.TrimSpace(ic.RawArgs)), "request") {
				if !ic.Event.Info.IsGroup {
					return ic.Reply(ctx, "Request coin hanya tersedia di grup.")
				}
				mentioned := extractMentionedJIDs(ic.Event.Message)
				amount, err := parseSlotCoinRequest(ic.RawArgs, len(mentioned))
				if err != nil {
					return ic.Reply(ctx, err.Error())
				}
				groupInfo, err := ic.Client.WA.GetGroupInfo(ctx, ic.Event.Info.Chat)
				if err != nil || groupInfo == nil {
					return ic.Reply(ctx, "Gagal memeriksa anggota grup; request tidak dibuat.")
				}
				target, ok := resolveDonationRecipientJID(groupInfo.Participants, mentioned[0])
				if !ok {
					return ic.Reply(ctx, "Tidak bisa memastikan akun approver. Request tidak dibuat.")
				}
				if target == ic.SenderJID.ToNonAD() {
					return ic.Reply(ctx, "Kamu tidak bisa meminta coin kepada diri sendiri.")
				}
				_, ok = social.CreateSlotCoinRequest(ic.SenderJID.ToNonAD().String(), ic.SenderName, target.String(), "", ic.Event.Info.Chat.ToNonAD().String(), amount)
				if !ok {
					return ic.Reply(ctx, "Request serupa masih menunggu, atau gagal disimpan.")
				}
				text := fmt.Sprintf("🪙 @%s meminta %d coin dari @%s. Belum ada coin yang dipindahkan. Approver dapat menyetujui dengan `%sapprove %d` di grup ini; saldo approver harus tersisa minimal 10 coin.", ic.SenderJID.User, amount, target.User, prefix, amount)
				return ic.Client.SendTextWithMentions(ctx, ic.Event.Info.Chat, text, []string{ic.SenderJID.ToNonAD().String(), target.String()})
			}
			if isSlotHelpRequest(ic.RawArgs) {
				if ic.Event == nil || !ic.Event.Info.IsGroup {
					return ic.Reply(ctx, "Permintaan bantuan coin hanya tersedia di grup.")
				}
				amount, err := parseSlotHelpRequest(ic.RawArgs)
				if err != nil {
					return ic.Reply(ctx, err.Error())
				}
				groupInfo, err := ic.Client.WA.GetGroupInfo(ctx, ic.Event.Info.Chat)
				if err != nil || groupInfo == nil {
					return ic.Reply(ctx, "Gagal mengambil anggota grup; request tidak dibuat.")
				}
				var botJID types.JID
				if ic.Client.WA.Store != nil && ic.Client.WA.Store.ID != nil {
					botJID = ic.Client.WA.Store.ID.ToNonAD()
				}
				targets := groupSlotApprovers(groupInfo.Participants, ic.SenderJID, botJID)
				requests, _, ok := social.CreateSlotCoinRequests(
					ic.SenderJID.ToNonAD().String(), ic.SenderName, ic.Event.Info.Chat.ToNonAD().String(), amount, targets,
				)
				if !ok || len(requests) == 0 {
					return ic.Reply(ctx, "Request gagal dibuat. Pastikan ada anggota yang bisa menerima request dan tidak ada request berbeda yang masih pending.")
				}
				const maxHelpMentions = 50
				mentionJIDs := []string{ic.SenderJID.ToNonAD().String()}
				mentionText := make([]string, 0, maxHelpMentions-1)
				for _, req := range requests {
					if len(mentionJIDs) >= maxHelpMentions {
						break
					}
					mentionJIDs = append(mentionJIDs, req.ApproverJID)
					if parsed, parseErr := types.ParseJID(req.ApproverJID); parseErr == nil {
						mentionText = append(mentionText, fmt.Sprintf("@%s: `%sapprove id:%s`", parsed.User, prefix, req.ID))
					}
				}
				text := fmt.Sprintf("🪙 @%s meminta bantuan %d coin dari anggota grup. Terdapat %d request aktif; coin hanya berpindah setelah approver masing-masing menyetujui. Jika notifikasi terlewat, cek `%sslotrequests` atau ulangi `%sslots help %d`.\n%s",
					ic.SenderJID.User, amount, len(requests), prefix, prefix, amount, strings.Join(mentionText, " "))
				if err := ic.Client.SendTextWithMentions(ctx, ic.Event.Info.Chat, text, mentionJIDs); err != nil {
					return fmt.Errorf("request tersimpan, tetapi notifikasi gagal; ulangi `%sslots help %d` untuk mencoba lagi: %w", prefix, amount, err)
				}
				return nil
			}
			if strings.EqualFold(strings.TrimSpace(ic.RawArgs), "donate") || strings.HasPrefix(strings.ToLower(strings.TrimSpace(ic.RawArgs)), "donate ") {
				if !ic.Event.Info.IsGroup {
					return ic.Reply(ctx, "Fitur donasi hanya tersedia di grup.")
				}
				mentioned := extractMentionedJIDs(ic.Event.Message)
				parts := strings.Fields(strings.TrimSpace(ic.RawArgs))
				if len(mentioned) == 0 || len(ic.Args) < 3 || len(parts) < 2 {
					return ic.Reply(ctx, fmt.Sprintf("Format: %sslots donate @anggota jumlah", prefix))
				}
				amount, err := strconv.Atoi(parts[len(parts)-1])
				if err != nil || amount < 1 {
					return ic.Reply(ctx, "Jumlah donasi harus angka positif.")
				}
				groupInfo, err := ic.Client.WA.GetGroupInfo(ctx, ic.Event.Info.Chat)
				if err != nil || groupInfo == nil {
					return ic.Reply(ctx, "Gagal mengambil data anggota grup; donasi tidak diproses.")
				}
				targetJID, ok := resolveDonationRecipientJID(groupInfo.Participants, mentioned[0])
				if !ok {
					return ic.Reply(ctx, "Tidak bisa memastikan akun penerima. Donasi tidak diproses.")
				}
				if targetJID == ic.SenderJID.ToNonAD() {
					return ic.Reply(ctx, "Kamu tidak bisa donasi ke akun sendiri.")
				}
				from, to, ok := social.TransferCoins(ic.SenderJID.String(), ic.SenderName, targetJID.String(), "", amount)
				if !ok {
					return ic.Reply(ctx, fmt.Sprintf("Donasi gagal. Minimal 10 coin harus tersisa; saldo kamu %d coin.", from.Coins))
				}
				text := fmt.Sprintf("🎁 @%s mendonasikan %d coin kepada @%s. Saldo pengirim: %d coin; saldo penerima: %d coin.", ic.SenderJID.User, amount, targetJID.User, from.Coins, to.Coins)
				return ic.Client.SendTextWithMentions(ctx, ic.Event.Info.Chat, text, []string{ic.SenderJID.ToNonAD().String(), targetJID.String()})
			}
			if social.WebWalletMigrated(ic.SenderJID.ToNonAD().String()) {
				return ic.Reply(ctx, "Saldo akun ini sudah dipindahkan ke web. Lanjutkan bermain di https://slots.luizz.my.id/.")
			}
			cfg := slots.Current()
			prof := social.GetProfile(ic.SenderJID.String(), ic.SenderName)
			bet, err := parseSlotBet(ic.RawArgs, cfg, prof.Coins)
			if err != nil {
				return ic.Reply(ctx, fmt.Sprintf("🪙 %v. Pilihan aktif: `%s`. Saldo: `%d` coin.", err, slotOptionText(cfg), prof.Coins))
			}

			r1 := slotSymbols[randInt(len(slotSymbols))]
			r2 := slotSymbols[randInt(len(slotSymbols))]
			r3 := slotSymbols[randInt(len(slotSymbols))]

			if consumeSlotWinForBet(slotWinOnce, ic.SenderJID.User, ic.RawArgs, bet) {
				r1, r2, r3 = slotSymbols[0], slotSymbols[0], slotSymbols[0]
			} else if slotForcedLoss(ic.SenderJID.User, bet.Multiplier, cfg.PrankEnabled) {
				r1, r2, r3 = slotSymbols[0], slotSymbols[1], slotSymbols[2]
			}

			outcome := slotLoss
			deltaXP := 5
			if r1 == r2 && r2 == r3 {
				outcome = slotJackpot
				deltaXP = 100
			} else if r1 == r2 || r2 == r3 || r1 == r3 {
				outcome = slotPair
				deltaXP = 20
			}
			deltaCoins := slotCoinDelta(bet.Stake, outcome)
			updated, applied := social.ApplyRewardIfBalanceAtLeast(
				ic.SenderJID.String(), ic.SenderName, bet.Stake, deltaXP, deltaCoins,
			)
			if !applied {
				return ic.Reply(ctx, "Saldo berubah sebelum spin diproses. Coba lagi dengan bid yang lebih kecil.")
			}
			if updated.Coins < 10 {
				updated = social.SetMinimumBalance(ic.SenderJID.String(), 10)
			}
			if ic.Event.Info.IsGroup && !social.RecordSlotResult(
				ic.Event.Info.Chat.ToNonAD().String(), ic.SenderJID.ToNonAD().String(), ic.SenderName, outcome != slotLoss,
			) {
				return ic.Reply(ctx, "Spin selesai dan saldo coin sudah diperbarui, tetapi pencatatan winrate gagal disimpan.")
			}

			verdict := fmt.Sprintf("Tidak cocok — rugi %d coin.", bet.Stake)
			if outcome == slotJackpot {
				verdict = fmt.Sprintf("*JACKPOT — tiga simbol sama!* Menang bersih %d coin dan +100 XP.", deltaCoins)
			} else if outcome == slotPair {
				verdict = fmt.Sprintf("*Dua simbol sama.* Menang bersih %d coin dan +20 XP.", deltaCoins)
			}
			return ic.Reply(ctx, fmt.Sprintf(
				"🎰 *Arcade Spin*\n\n"+
					"╔═══════════╗\n"+
					"║  %s │ %s │ %s  ║\n"+
					"╚═══════════╝\n\n"+
					"Bid: `%s` · `%d coin`\n%s\n🪙 Saldo: `%d coin`%s",
				r1, r2, r3, bet.Label, bet.Stake, verdict, updated.Coins, slotBalanceTaunt(updated.Coins),
			))
		},
	})

	// 16a. !decide <opt1 | opt2 | ...>
	r.RegisterCommand(bot.Command{
		Name:        "decide",
		Aliases:     []string{"pick", "pilih"},
		Category:    "🏆 XP, Fun & Mini-Games",
		Usage:       fmt.Sprintf("%sdecide <Option 1 | Option 2 | ...>", prefix),
		Description: "Randomly pick between multiple options when you can't decide",
		Handler: func(ctx context.Context, ic *bot.IncomingContext) error {
			var opts []string
			raw := ic.RawArgs
			sep := "|"
			if !strings.Contains(raw, "|") && strings.Contains(raw, ",") {
				sep = ","
			}
			for _, part := range strings.Split(raw, sep) {
				if s := strings.TrimSpace(part); s != "" {
					opts = append(opts, s)
				}
			}
			if len(opts) < 2 {
				return ic.Reply(ctx, fmt.Sprintf("Usage: `%sdecide Ngopi | Tidur | Ngoding Go`", prefix))
			}
			chosen := opts[randInt(len(opts))]
			return ic.Reply(ctx, fmt.Sprintf("🎯 *Decision Wheel Picked:*\n👉 *%s*", chosen))
		},
	})

	// 16b. !8ball <question>
	r.RegisterCommand(bot.Command{
		Name:        "8ball",
		Aliases:     []string{"kerang", "kerangajaib"},
		Category:    "🏆 XP, Fun & Mini-Games",
		Usage:       fmt.Sprintf("%s8ball <yes/no question>", prefix),
		Description: "Ask the Magic 8-Ball / Kerang Ajaib a question",
		Handler: func(ctx context.Context, ic *bot.IncomingContext) error {
			if strings.TrimSpace(ic.RawArgs) == "" {
				return ic.Reply(ctx, fmt.Sprintf("Usage: `%s8ball apakah hari ini deploy lancar?`", prefix))
			}
			ans := eightBallAnswers[randInt(len(eightBallAnswers))]
			return ic.Reply(ctx, ans)
		},
	})

	// 17. !afk [reason]
	r.RegisterCommand(bot.Command{
		Name:        "afk",
		Category:    "🛠️ Core & Custom Features",
		Usage:       fmt.Sprintf("%safk [reason]", prefix),
		Description: "Set AFK auto-responder when someone @mentions or replies to you",
		Handler: func(ctx context.Context, ic *bot.IncomingContext) error {
			reason := strings.TrimSpace(ic.RawArgs)
			if reason == "" {
				reason = "Sedang AFK sebentar"
			}
			social.SetAFK(ic.SenderJID.String(), ic.SenderName, reason)
			return ic.Reply(ctx, fmt.Sprintf("💤 *%s* is now AFK: _%s_\n_(I'll notify anyone who tags/replies to you, and clear AFK when you chat next!)_", ic.SenderName, reason))
		},
	})

	// 18. !welcome <on | off | set <template>>
	r.RegisterCommand(bot.Command{
		Name:        "welcome",
		Category:    "🛡️ Group Moderation",
		Usage:       fmt.Sprintf("%swelcome <on | off | set <message with {user}>>", prefix),
		Description: "[Group Admin] Configure automatic welcome greetings for new members",
		Handler: func(ctx context.Context, ic *bot.IncomingContext) error {
			_, ok, err := checkGroupAdmin(ctx, ic, false)
			if err != nil || !ok {
				return err
			}
			if len(ic.Args) == 0 {
				gs := social.GetGroupSettings(ic.ChatKey)
				return ic.Reply(ctx, fmt.Sprintf(
					"👋 *Group Welcome Status:* `%v`\nTemplate: _%s_\n\nUsage:\n• `%swelcome on` / `%swelcome off`\n• `%swelcome set Halo {user}, selamat bergabung!`",
					gs.WelcomeEnabled, nonEmptyStr(gs.WelcomeText, "(default)"), prefix, prefix, prefix,
				))
			}
			switch strings.ToLower(ic.Args[0]) {
			case "on", "enable":
				social.UpdateGroupSettings(ic.ChatKey, func(gs *GroupSettings) { gs.WelcomeEnabled = true })
				return ic.Reply(ctx, "✅ *Group Welcome Greeting is now ON!*")
			case "off", "disable":
				social.UpdateGroupSettings(ic.ChatKey, func(gs *GroupSettings) { gs.WelcomeEnabled = false })
				return ic.Reply(ctx, "⏸️ *Group Welcome Greeting is now OFF.*")
			case "set":
				tmpl := strings.TrimSpace(strings.TrimPrefix(ic.RawArgs, ic.Args[0]))
				if tmpl == "" {
					return ic.Reply(ctx, fmt.Sprintf("Usage: `%swelcome set Selamat datang {user} di grup kami!`", prefix))
				}
				social.UpdateGroupSettings(ic.ChatKey, func(gs *GroupSettings) {
					gs.WelcomeEnabled = true
					gs.WelcomeText = tmpl
				})
				return ic.Reply(ctx, fmt.Sprintf("✅ Welcome message updated & enabled!\nPreview: _%s_", strings.ReplaceAll(tmpl, "{user}", "@"+ic.SenderName)))
			default:
				return ic.Reply(ctx, fmt.Sprintf("Usage: `%swelcome <on | off | set <message>>`", prefix))
			}
		},
	})

	// 19. !antilink <on|off>
	r.RegisterCommand(bot.Command{
		Name:        "antilink",
		Category:    "🛡️ Group Moderation",
		Usage:       fmt.Sprintf("%santilink <on|off>", prefix),
		Description: "[Group Admin] Block non-admins from posting WhatsApp group invite links",
		Handler: func(ctx context.Context, ic *bot.IncomingContext) error {
			_, ok, err := checkGroupAdmin(ctx, ic, false)
			if err != nil || !ok {
				return err
			}
			if len(ic.Args) == 0 {
				gs := social.GetGroupSettings(ic.ChatKey)
				return ic.Reply(ctx, fmt.Sprintf("🛡️ *Anti-Link Status:* `%v`\nUsage: `%santilink on` or `%santilink off`", gs.AntiLink, prefix, prefix))
			}
			switch strings.ToLower(ic.Args[0]) {
			case "on", "enable":
				social.UpdateGroupSettings(ic.ChatKey, func(gs *GroupSettings) { gs.AntiLink = true })
				return ic.Reply(ctx, "🛡️ *Anti-Link is now ON!* Non-admins posting `chat.whatsapp.com` links will be warned.")
			case "off", "disable":
				social.UpdateGroupSettings(ic.ChatKey, func(gs *GroupSettings) { gs.AntiLink = false })
				return ic.Reply(ctx, "⏸️ *Anti-Link is now OFF.*")
			default:
				return ic.Reply(ctx, fmt.Sprintf("Usage: `%santilink on` or `%santilink off`", prefix, prefix))
			}
		},
	})
}

func formatCoinsBalance(name string, coins int) string {
	value := strconv.Itoa(coins)
	for i := len(value) - 3; i > 0; i -= 3 {
		value = value[:i] + "." + value[i:]
	}
	return fmt.Sprintf("🪙 *Saldo Coin %s*\nKamu punya *%s coin*.", name, value)
}

func levelFromXP(xp int) int {
	if xp <= 0 {
		return 1
	}
	return 1 + xp/150
}

func normalizeRPS(s string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "batu", "rock", "r", "✊":
		return "rock", true
	case "kertas", "paper", "p", "✋":
		return "paper", true
	case "gunting", "scissors", "scissor", "s", "✌️":
		return "scissors", true
	default:
		return "", false
	}
}

func rpsOutcome(user, botChoice string) int {
	if user == botChoice {
		return 0
	}
	if (user == "rock" && botChoice == "scissors") ||
		(user == "paper" && botChoice == "rock") ||
		(user == "scissors" && botChoice == "paper") {
		return 1
	}
	return -1
}

func rpsEmoji(m string) string {
	switch m {
	case "rock":
		return "✊ Batu (Rock)"
	case "paper":
		return "✋ Kertas (Paper)"
	default:
		return "✌️ Gunting (Scissors)"
	}
}

func randInt(max int) int {
	if max <= 1 {
		return 0
	}
	n, err := rand.Int(rand.Reader, big.NewInt(int64(max)))
	if err != nil {
		return 0
	}
	return int(n.Int64())
}

func nonEmptyStr(s, fallback string) string {
	if strings.TrimSpace(s) != "" {
		return s
	}
	return fallback
}
