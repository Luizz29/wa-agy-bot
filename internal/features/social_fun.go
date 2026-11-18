package features

import (
	"context"
	"crypto/rand"
	"fmt"
	"math/big"
	"regexp"
	"strings"
	"time"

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
// `!decide`, `!8ball`, `!afk`, `!welcome`, and `!antilink`!
func RegisterSocialAndFunFeatures(r *bot.Router, social *SocialStore, prefix string) {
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

	// 15. !slots / !spin (Emoji Arcade Slot Machine)
	r.RegisterCommand(bot.Command{
		Name:        "slots",
		Aliases:     []string{"spin"},
		Category:    "🏆 XP, Fun & Mini-Games",
		Usage:       fmt.Sprintf("%sslots", prefix),
		Description: "Spin the emoji arcade machine (costs 20 daily arcade coins)",
		Handler: func(ctx context.Context, ic *bot.IncomingContext) error {
			prof := social.GetProfile(ic.SenderJID.String(), ic.SenderName)
			if prof.Coins < 20 {
				return ic.Reply(ctx, fmt.Sprintf("🪙 You need at least 20 arcade coins to spin (you have `%d`). Run `%sdaily` or `%squiz` for free coins!", prof.Coins, prefix, prefix))
			}

			r1 := slotSymbols[randInt(len(slotSymbols))]
			r2 := slotSymbols[randInt(len(slotSymbols))]
			r3 := slotSymbols[randInt(len(slotSymbols))]

			deltaCoins := -20
			deltaXP := 5
			verdict := "💨 No match — try again!"

			if r1 == r2 && r2 == r3 {
				deltaCoins = 250
				deltaXP = 100
				verdict = "🚨 *JACKPOT!! 3-OF-A-KIND!* (+250 Coins, +100 XP!)"
			} else if r1 == r2 || r2 == r3 || r1 == r3 {
				deltaCoins = 35
				deltaXP = 20
				verdict = "✨ *Nice! 2-of-a-Kind!* (+35 Coins, +20 XP!)"
			}

			updated := social.AddReward(ic.SenderJID.String(), ic.SenderName, deltaXP, deltaCoins, false)
			return ic.Reply(ctx, fmt.Sprintf(
				"🎰 *Arcade Spin*\n\n"+
					"╔═══════════╗\n"+
					"║  %s │ %s │ %s  ║\n"+
					"╚═══════════╝\n\n"+
					"%s\n🪙 Balance: `%d Coins`",
				r1, r2, r3, verdict, updated.Coins,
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
