package features

import (
	"context"
	"fmt"
	"strings"
	"time"

	"wa-agy-bot/internal/bot"
)

// RegisterCustomFeatures adds general utility commands (`!help`, `!ping`, `!whoami`)
// and demonstrates how easy it is to plug in your own custom WhatsApp features!
func RegisterCustomFeatures(r *bot.Router, prefix string) {
	r.RegisterCommand(bot.Command{
		Name:        "help",
		Aliases:     []string{"menu", "commands"},
		Category:    "🛠️ Core & Custom Features",
		Usage:       fmt.Sprintf("%shelp [keyword]", prefix),
		Description: "Display all available bot commands (or filter by keyword)",
		Handler: func(ctx context.Context, ic *bot.IncomingContext) error {
			cmds := r.Commands()
			filter := strings.ToLower(strings.TrimSpace(ic.RawArgs))

			var b strings.Builder
			b.WriteString("✨ *WhatsApp + Antigravity (`agy`) Superbot Menu*\n")

			currentCat := ""
			shown := 0
			for _, c := range cmds {
				if c.AdminOnly && !ic.IsOwner {
					continue
				}
				if filter != "" {
					haystack := strings.ToLower(c.Name + " " + strings.Join(c.Aliases, " ") + " " + c.Category + " " + c.Description)
					if !strings.Contains(haystack, filter) {
						continue
					}
				}
				if c.Category != currentCat {
					currentCat = c.Category
					b.WriteString(fmt.Sprintf("\n*%s*\n", currentCat))
				}
				b.WriteString(fmt.Sprintf("• `%s` — %s\n", c.Usage, c.Description))
				shown++
			}
			if shown == 0 {
				return ic.Reply(ctx, fmt.Sprintf("🔍 No commands matched `%s`. Run `%shelp` to view all commands.", filter, prefix))
			}
			b.WriteString(fmt.Sprintf("\n💡 _Total: %d commands | Filter anytime with `%shelp <keyword>`_!", shown, prefix))
			return ic.Reply(ctx, b.String())
		},
	})

	r.RegisterCommand(bot.Command{
		Name:        "ping",
		Category:    "🛠️ Core & Custom Features",
		Usage:       fmt.Sprintf("%sping", prefix),
		Description: "Check bot responsiveness and uptime",
		Handler: func(ctx context.Context, ic *bot.IncomingContext) error {
			_ = ic.React(ctx, "⚡")
			uptime := time.Since(ic.Client.StartedAt).Round(time.Second)
			return ic.Reply(ctx, fmt.Sprintf("🏓 *Pong!* Bot is online.\n⏱️ Uptime: `%s`", uptime))
		},
	})

	r.RegisterCommand(bot.Command{
		Name:        "whoami",
		Aliases:     []string{"me", "id"},
		Category:    "🛠️ Core & Custom Features",
		Usage:       fmt.Sprintf("%swhoami", prefix),
		Description: "Inspect your WhatsApp JID, chat key, and contact status",
		Handler: func(ctx context.Context, ic *bot.IncomingContext) error {
			return ic.Reply(ctx, fmt.Sprintf(
				"🪪 *Your WhatsApp Info*\n\n"+
					"• *Name:* %s\n"+
					"• *Canonical JID:* `%s`\n"+
					"• *Chat Key:* `%s`\n"+
					"• *Saved Contact:* `%v`\n"+
					"• *Bot Owner:* `%v`",
				ic.SenderName,
				ic.SenderJID.String(),
				ic.ChatKey,
				ic.IsSavedContact,
				ic.IsOwner,
			))
		},
	})

	// =========================================================================
	// EXAMPLE: Adding your own custom non-prefix trigger!
	// Uncomment or copy this pattern to build auto-responders, media/sticker
	// converters, anti-link moderation, webhook forwarders, etc.
	// =========================================================================
	/*
		r.RegisterTrigger(func(ctx context.Context, ic *bot.IncomingContext) (bool, error) {
			if strings.EqualFold(ic.Text, "bot") {
				return true, ic.Reply(ctx, "👋 Hi! Type `!help` to see everything I can do.")
			}
			return false, nil
		})
	*/
}
