package features

import (
	"context"
	"fmt"
	"strings"

	"wa-agy-bot/internal/agy"
	"wa-agy-bot/internal/bot"
)

// RegisterAgyFeatures wires `!ask` / `!agy`, `!reset`, and `!autoreply` into the router.
func RegisterAgyFeatures(r *bot.Router, bridge *agy.Bridge, prefix string) {
	r.RegisterCommand(bot.Command{
		Name:        "ask",
		Aliases:     []string{"agy", "ai"},
		Category:    "🤖 Hermes AI (Codex)",
		Usage:       fmt.Sprintf("%sask <question> (supports images, PDFs, audio & quoted media!)", prefix),
		Description: "Send a message to Hermes with Codex and get a reply",
		Handler: func(ctx context.Context, ic *bot.IncomingContext) error {
			hasMedia := bot.HasMediaOrQuotedMedia(ic.Event.Message)
			if strings.TrimSpace(ic.RawArgs) == "" && !hasMedia {
				return ic.Reply(ctx, fmt.Sprintf(
					"Usage: `%sask <your question>`\n"+
						"• Text: `%sask explain goroutines in 3 bullet points`\n"+
						"• Image/File: attach an image with caption `%sask ini gambar apa` (or reply to any image with `%sask ...`)",
					prefix, prefix, prefix, prefix,
				))
			}
			_ = ic.React(ctx, "🤖")
			r.ForwardToAgy(ctx, ic, ic.RawArgs)
			return nil
		},
	})

	r.RegisterCommand(bot.Command{
		Name:        "reset",
		Aliases:     []string{"newchat"},
		Category:    "🤖 Hermes AI (Codex)",
		Usage:       fmt.Sprintf("%sreset", prefix),
		Description: "Clear your conversation memory with Hermes/Codex and start fresh",
		Handler: func(ctx context.Context, ic *bot.IncomingContext) error {
			had := bridge.State().ResetConversation(ic.SenderJID.String())
			if had {
				return ic.Reply(ctx, "🧹 Your Hermes (Codex) conversation history has been reset! Next message starts a fresh session.")
			}
			return ic.Reply(ctx, "ℹ️ You didn't have an active Hermes/Codex session yet — ready whenever you ask!")
		},
	})

	r.RegisterCommand(bot.Command{
		Name:        "autoreply",
		Category:    "🤖 Hermes AI (Codex)",
		Usage:       fmt.Sprintf("%sautoreply <status | contacts on|off | on|off|default [phone]>", prefix),
		Description: "[Owner] Control automatic Hermes/Codex replies for saved contacts or specific chats",
		AdminOnly:   true,
		Handler: func(ctx context.Context, ic *bot.IncomingContext) error {
			state := bridge.State()
			if len(ic.Args) == 0 || strings.EqualFold(ic.Args[0], "status") {
				autoContacts, enabled, muted := state.StatusSummary()
				contactsStatus := "OFF ❌"
				if autoContacts {
					contactsStatus = "ON ✅ (all saved WhatsApp contacts auto-forwarded to Hermes/Codex)"
				}
				return ic.Reply(ctx, fmt.Sprintf(
					"⚙️ *Hermes (Codex) Auto-Reply Status*\n\n"+
						"• *Saved Contacts Auto-Reply:* %s\n"+
						"• *Explicitly Enabled Chats (%d):* %s\n"+
						"• *Muted Chats (%d):* %s\n\n"+
						"*Commands:*\n"+
						"• `%sautoreply contacts on|off`\n"+
						"• `%sautoreply on [phone]`\n"+
						"• `%sautoreply off [phone]`\n"+
						"• `%sautoreply default [phone]`",
					contactsStatus,
					len(enabled), formatListOrNone(enabled),
					len(muted), formatListOrNone(muted),
					prefix, prefix, prefix, prefix,
				))
			}

			sub := strings.ToLower(ic.Args[0])
			if sub == "contacts" {
				if len(ic.Args) < 2 {
					return ic.Reply(ctx, fmt.Sprintf("Usage: `%sautoreply contacts on` or `%sautoreply contacts off`", prefix, prefix))
				}
				switch strings.ToLower(ic.Args[1]) {
				case "on", "true", "enable":
					state.SetAutoReplyContacts(true)
					return ic.Reply(ctx, "✅ *Saved-Contacts Auto-Reply is now ON.*\nWhenever a saved contact sends you a DM, Hermes with Codex will answer automatically!")
				case "off", "false", "disable":
					state.SetAutoReplyContacts(false)
					return ic.Reply(ctx, "⏸️ *Saved-Contacts Auto-Reply is now OFF.*\nPeople can still ask Hermes with Codex using `"+prefix+"ask <question>` or in explicitly enabled chats.")
				default:
					return ic.Reply(ctx, fmt.Sprintf("Specify `on` or `off`: `%sautoreply contacts on|off`", prefix))
				}
			}

			targetKey := ic.ChatKey
			if len(ic.Args) >= 2 {
				digits := onlyDigits(ic.Args[1])
				if digits == "" {
					return ic.Reply(ctx, "Provide a valid phone number with country code, e.g. `628123456789`.")
				}
				targetKey = digits + "@s.whatsapp.net"
			}

			switch sub {
			case "on", "enable":
				state.SetChatMode(targetKey, agy.ChatModeEnabled)
				return ic.Reply(ctx, fmt.Sprintf("✅ Auto-reply *ENABLED* for `%s`.", targetKey))
			case "off", "mute", "disable":
				state.SetChatMode(targetKey, agy.ChatModeMuted)
				return ic.Reply(ctx, fmt.Sprintf("🔇 Auto-reply *MUTED* for `%s`.", targetKey))
			case "default", "clear":
				state.SetChatMode(targetKey, agy.ChatModeDefault)
				return ic.Reply(ctx, fmt.Sprintf("↩️ Auto-reply reset to global default for `%s`.", targetKey))
			default:
				return ic.Reply(ctx, fmt.Sprintf("Unknown option `%s`. Run `%sautoreply status` for usage.", sub, prefix))
			}
		},
	})
}

func formatListOrNone(items []string) string {
	if len(items) == 0 {
		return "_none_"
	}
	return strings.Join(items, ", ")
}

func onlyDigits(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}
