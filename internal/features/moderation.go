package features

import (
	"context"
	"fmt"
	"log"
	"strings"

	"go.mau.fi/whatsmeow"
	waE2E "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"

	"wa-agy-bot/internal/bot"
	"wa-agy-bot/internal/moderation"
)

// RegisterModerationFeatures wires `!kick`, `!ban`, `!unban`, `!banlist`,
// `!add`, `!promote`, `!demote`, and `!tagall` + automatic ban enforcement!
func RegisterModerationFeatures(r *bot.Router, banStore *moderation.Store, prefix string) {
	// 1. Auto-kick banned users if they re-join via invite link or get re-added!
	r.OnGroupInfo(func(ctx context.Context, client *bot.Client, evt *events.GroupInfo) {
		if len(evt.Join) == 0 {
			return
		}
		groupKey := evt.JID.ToNonAD().String()
		for _, joined := range evt.Join {
			cleanJID := joined.ToNonAD()
			phoneDigits := ""
			lidUser := ""
			if cleanJID.Server == types.HiddenUserServer {
				lidUser = cleanJID.User
				if client.WA != nil && client.WA.Store != nil && client.WA.Store.LIDs != nil {
					if pn, err := client.WA.Store.LIDs.GetPNForLID(ctx, cleanJID); err == nil && !pn.IsEmpty() {
						phoneDigits = pn.User
					}
				}
			} else {
				phoneDigits = cleanJID.User
			}

			if entry, banned := banStore.IsBanned(groupKey, cleanJID.String(), phoneDigits, lidUser); banned {
				reasonNote := ""
				if entry.Reason != "" {
					reasonNote = fmt.Sprintf(" (Reason: _%s_)", entry.Reason)
				}
				_ = client.SendTextWithMentions(
					ctx,
					evt.JID,
					fmt.Sprintf("🚫 @%s is on this group's ban list%s — removing automatically.", cleanJID.User, reasonNote),
					[]string{cleanJID.String()},
				)
				if _, err := client.WA.UpdateGroupParticipants(ctx, evt.JID, []types.JID{cleanJID}, whatsmeow.ParticipantChangeRemove); err != nil {
					log.Printf("[Moderation] failed auto-removing banned user %s in %s: %v", cleanJID, groupKey, err)
				}
			}
		}
	})

	// 2. Middleware guard: if a banned user is still in the group and sends a message, remove immediately.
	r.Use(func(ctx context.Context, ic *bot.IncomingContext) bool {
		if !ic.Event.Info.IsGroup || ic.IsOwner {
			return true
		}
		rawSender := ic.Event.Info.Sender.ToNonAD()
		lidUser := ""
		if rawSender.Server == types.HiddenUserServer {
			lidUser = rawSender.User
		}
		if _, banned := banStore.IsBanned(ic.ChatKey, rawSender.String(), ic.SenderJID.User, lidUser); banned {
			_, _ = ic.Client.WA.UpdateGroupParticipants(
				ctx,
				ic.Event.Info.Chat,
				[]types.JID{rawSender},
				whatsmeow.ParticipantChangeRemove,
			)
			return false
		}
		return true
	})

	// 3. !kick @user / @08123... (or swipe-reply !kick)
	r.RegisterCommand(bot.Command{
		Name:        "kick",
		Aliases:     []string{"remove"},
		Category:    "🛡️ Group Moderation",
		Usage:       fmt.Sprintf("%skick <@user or @08123... or reply>", prefix),
		Description: "[Group Admin] Kick member(s) from the group",
		Handler: func(ctx context.Context, ic *bot.IncomingContext) error {
			gInfo, ok, err := checkGroupAdmin(ctx, ic, true)
			if err != nil || !ok {
				return err
			}

			targets, _, resolveErr := resolveParticipantTargets(ic, gInfo)
			if resolveErr != nil {
				return ic.Reply(ctx, fmt.Sprintf(
					"⚠️ %v\nUsage: `%skick @user` or `%skick @08123456789` (or swipe-reply `%skick` to their message)",
					resolveErr, prefix, prefix, prefix,
				))
			}

			var toKick []types.JID
			var mentions []string
			var tags []string
			for _, p := range targets {
				if reason := checkProtectedTarget(ic, p); reason != "" {
					return ic.Reply(ctx, reason)
				}
				targetJID := p.JID.ToNonAD()
				toKick = append(toKick, targetJID)
				mentions = append(mentions, targetJID.String())
				tags = append(tags, "@"+displayNumberOrUser(p))
			}

			if _, err := ic.Client.WA.UpdateGroupParticipants(ctx, ic.Event.Info.Chat, toKick, whatsmeow.ParticipantChangeRemove); err != nil {
				return fmt.Errorf("WhatsApp rejected kick request: %w", err)
			}
			return ic.Client.SendTextWithMentions(
				ctx,
				ic.Event.Info.Chat,
				fmt.Sprintf("👢 Kicked %s from the group.", strings.Join(tags, ", ")),
				mentions,
			)
		},
	})

	// 4. !ban @user / @08123... [reason] (or swipe-reply !ban [reason])
	r.RegisterCommand(bot.Command{
		Name:        "ban",
		Category:    "🛡️ Group Moderation",
		Usage:       fmt.Sprintf("%sban <@user or @08123...> [reason]", prefix),
		Description: "[Group Admin] Kick member(s) AND auto-kick if they ever rejoin",
		Handler: func(ctx context.Context, ic *bot.IncomingContext) error {
			gInfo, ok, err := checkGroupAdmin(ctx, ic, true)
			if err != nil || !ok {
				return err
			}

			targets, reason, resolveErr := resolveParticipantTargets(ic, gInfo)
			if resolveErr != nil {
				return ic.Reply(ctx, fmt.Sprintf(
					"⚠️ %v\nUsage: `%sban @user [reason]` or `%sban @08123456789 spam` (or swipe-reply `%sban`)",
					resolveErr, prefix, prefix, prefix,
				))
			}

			var toKick []types.JID
			var mentions []string
			var tags []string
			for _, p := range targets {
				if msg := checkProtectedTarget(ic, p); msg != "" {
					return ic.Reply(ctx, msg)
				}
				targetJID := p.JID.ToNonAD()
				phoneDigits := p.PhoneNumber.User
				if phoneDigits == "" && targetJID.Server == types.DefaultUserServer {
					phoneDigits = targetJID.User
				}
				lidUser := p.LID.User
				if lidUser == "" && targetJID.Server == types.HiddenUserServer {
					lidUser = targetJID.User
				}
				label := displayNumberOrUser(p)

				banStore.Ban(moderation.BanEntry{
					GroupJID:    ic.ChatKey,
					PrimaryJID:  targetJID.String(),
					PhoneDigits: phoneDigits,
					LIDUser:     lidUser,
					DisplayTag:  label,
					Reason:      reason,
					BannedBy:    ic.SenderName,
				})

				toKick = append(toKick, targetJID)
				mentions = append(mentions, targetJID.String())
				tags = append(tags, "@"+label)
			}

			if _, err := ic.Client.WA.UpdateGroupParticipants(ctx, ic.Event.Info.Chat, toKick, whatsmeow.ParticipantChangeRemove); err != nil {
				return fmt.Errorf("saved to ban list, but failed removing from group: %w", err)
			}

			reasonSuffix := ""
			if reason != "" {
				reasonSuffix = fmt.Sprintf("\n📝 *Reason:* %s", reason)
			}
			return ic.Client.SendTextWithMentions(
				ctx,
				ic.Event.Info.Chat,
				fmt.Sprintf("🔨 *BANNED* %s from this group!%s\n_If they rejoin or get re-added, they will be kicked automatically. Use `%sunban <number>` to lift._", strings.Join(tags, ", "), reasonSuffix, prefix),
				mentions,
			)
		},
	})

	// 5. !unban <@user or phone number>
	r.RegisterCommand(bot.Command{
		Name:        "unban",
		Category:    "🛡️ Group Moderation",
		Usage:       fmt.Sprintf("%sunban <@user or phone_number>", prefix),
		Description: "[Group Admin] Remove a user from this group's ban list",
		Handler: func(ctx context.Context, ic *bot.IncomingContext) error {
			_, ok, err := checkGroupAdmin(ctx, ic, false)
			if err != nil || !ok {
				return err
			}

			query := strings.TrimSpace(ic.RawArgs)
			if mentions := extractMentionedJIDs(ic.Event.Message); len(mentions) > 0 {
				query = mentions[0]
			}
			if query == "" {
				return ic.Reply(ctx, fmt.Sprintf("Usage: `%sunban 08123456789` (check `%sbanlist` to see banned numbers)", prefix, prefix))
			}

			removed, found := banStore.Unban(ic.ChatKey, query)
			if !found {
				return ic.Reply(ctx, fmt.Sprintf("ℹ️ No matching ban found for `%s` in this group. Run `%sbanlist` to view active bans.", query, prefix))
			}
			return ic.Reply(ctx, fmt.Sprintf("✅ Unbanned *%s* (`%s`). They can now be added back to the group.", removed.DisplayTag, removed.PrimaryJID))
		},
	})

	// 6. !banlist
	r.RegisterCommand(bot.Command{
		Name:        "banlist",
		Aliases:     []string{"bans"},
		Category:    "🛡️ Group Moderation",
		Usage:       fmt.Sprintf("%sbanlist", prefix),
		Description: "[Group Admin] Show all banned users in this group",
		Handler: func(ctx context.Context, ic *bot.IncomingContext) error {
			_, ok, err := checkGroupAdmin(ctx, ic, false)
			if err != nil || !ok {
				return err
			}
			entries := banStore.List(ic.ChatKey)
			if len(entries) == 0 {
				return ic.Reply(ctx, "✅ No users are currently banned in this group.")
			}
			var b strings.Builder
			b.WriteString(fmt.Sprintf("🚫 *Group Ban List (%d)*\n\n", len(entries)))
			for i, e := range entries {
				reason := e.Reason
				if reason == "" {
					reason = "no reason given"
				}
				b.WriteString(fmt.Sprintf("%d. `%s` — _%s_ (by %s)\n", i+1, e.DisplayTag, reason, e.BannedBy))
			}
			b.WriteString(fmt.Sprintf("\nUse `%sunban <number>` to unban.", prefix))
			return ic.Reply(ctx, b.String())
		},
	})

	// 7. !add <phone_number>
	r.RegisterCommand(bot.Command{
		Name:        "add",
		Category:    "🛡️ Group Moderation",
		Usage:       fmt.Sprintf("%sadd <phone_number>", prefix),
		Description: "[Group Admin] Add a phone number into the group",
		Handler: func(ctx context.Context, ic *bot.IncomingContext) error {
			_, ok, err := checkGroupAdmin(ctx, ic, true)
			if err != nil || !ok {
				return err
			}
			variants := moderation.NormalizePhoneVariants(ic.RawArgs)
			if len(variants) == 0 {
				return ic.Reply(ctx, fmt.Sprintf("Usage: `%sadd 628123456789` or `%sadd 08123456789`", prefix, prefix))
			}
			// Prefer international format (e.g. 628... rather than 08...)
			intl := variants[0]
			for _, v := range variants {
				if !strings.HasPrefix(v, "0") {
					intl = v
					break
				}
			}
			targetJID := types.NewJID(intl, types.DefaultUserServer)
			if _, err := ic.Client.WA.UpdateGroupParticipants(ctx, ic.Event.Info.Chat, []types.JID{targetJID}, whatsmeow.ParticipantChangeAdd); err != nil {
				return fmt.Errorf("failed to add %s: %w", intl, err)
			}
			return ic.Reply(ctx, fmt.Sprintf("✅ Added `%s` to the group!", intl))
		},
	})

	// 8. !promote & !demote
	r.RegisterCommand(bot.Command{
		Name:        "promote",
		Category:    "🛡️ Group Moderation",
		Usage:       fmt.Sprintf("%spromote <@user or @08123...>", prefix),
		Description: "[Group Admin] Promote member(s) to Group Admin",
		Handler: func(ctx context.Context, ic *bot.IncomingContext) error {
			return changeAdminRole(ctx, ic, prefix, whatsmeow.ParticipantChangePromote, "👑 Promoted %s to *Group Admin*!")
		},
	})

	r.RegisterCommand(bot.Command{
		Name:        "demote",
		Category:    "🛡️ Group Moderation",
		Usage:       fmt.Sprintf("%sdemote <@user or @08123...>", prefix),
		Description: "[Group Admin] Demote admin(s) back to regular member",
		Handler: func(ctx context.Context, ic *bot.IncomingContext) error {
			return changeAdminRole(ctx, ic, prefix, whatsmeow.ParticipantChangeDemote, "⬇️ Demoted %s from Group Admin.")
		},
	})

	// 9. !tagall [announcement]
	r.RegisterCommand(bot.Command{
		Name:        "tagall",
		Aliases:     []string{"everyone"},
		Category:    "🛡️ Group Moderation",
		Usage:       fmt.Sprintf("%stagall [announcement message]", prefix),
		Description: "[Group Admin] Mention all group members in an announcement",
		Handler: func(ctx context.Context, ic *bot.IncomingContext) error {
			gInfo, ok, err := checkGroupAdmin(ctx, ic, false)
			if err != nil || !ok {
				return err
			}
			header := strings.TrimSpace(ic.RawArgs)
			if header == "" {
				header = "📢 *Group Announcement*"
			} else {
				header = "📢 *" + header + "*"
			}

			var b strings.Builder
			b.WriteString(header + "\n\n")
			mentions := make([]string, 0, len(gInfo.Participants))
			for _, p := range gInfo.Participants {
				j := p.JID.ToNonAD()
				mentions = append(mentions, j.String())
				b.WriteString(fmt.Sprintf("@%s ", j.User))
			}
			return ic.Client.SendTextWithMentions(ctx, ic.Event.Info.Chat, strings.TrimSpace(b.String()), mentions)
		},
	})
}

func changeAdminRole(ctx context.Context, ic *bot.IncomingContext, prefix string, action whatsmeow.ParticipantChange, tmpl string) error {
	gInfo, ok, err := checkGroupAdmin(ctx, ic, true)
	if err != nil || !ok {
		return err
	}
	targets, _, resolveErr := resolveParticipantTargets(ic, gInfo)
	if resolveErr != nil {
		return ic.Reply(ctx, fmt.Sprintf("⚠️ %v\nUsage: `%s%s @user`", resolveErr, prefix, ic.Command))
	}
	var jids []types.JID
	var mentions []string
	var tags []string
	for _, p := range targets {
		if p.IsSuperAdmin && action == whatsmeow.ParticipantChangeDemote {
			return ic.Reply(ctx, "⛔ Cannot demote the group creator.")
		}
		j := p.JID.ToNonAD()
		jids = append(jids, j)
		mentions = append(mentions, j.String())
		tags = append(tags, "@"+j.User)
	}
	if _, err := ic.Client.WA.UpdateGroupParticipants(ctx, ic.Event.Info.Chat, jids, action); err != nil {
		return fmt.Errorf("WhatsApp rejected %s: %w", ic.Command, err)
	}
	return ic.Client.SendTextWithMentions(ctx, ic.Event.Info.Chat, fmt.Sprintf(tmpl, strings.Join(tags, ", ")), mentions)
}

func checkGroupAdmin(ctx context.Context, ic *bot.IncomingContext, requireBotAdmin bool) (*types.GroupInfo, bool, error) {
	if !ic.Event.Info.IsGroup {
		return nil, false, ic.Reply(ctx, "ℹ️ This command can only be used inside a *WhatsApp Group*.")
	}
	gInfo, err := ic.Client.WA.GetGroupInfo(ctx, ic.Event.Info.Chat)
	if err != nil {
		return nil, false, fmt.Errorf("fetch group info: %w", err)
	}

	callerIsAdmin := ic.IsOwner
	botIsAdmin := false

	var botPhone, botLID string
	if ic.Client.WA.Store != nil {
		if ic.Client.WA.Store.ID != nil {
			botPhone = ic.Client.WA.Store.ID.User
		}
		botLID = ic.Client.WA.Store.LID.User
	}

	callerRaw := ic.Event.Info.Sender.ToNonAD()
	for _, p := range gInfo.Participants {
		if participantMatchesUser(p, callerRaw.User, ic.SenderJID.User) && (p.IsAdmin || p.IsSuperAdmin) {
			callerIsAdmin = true
		}
		if participantMatchesUser(p, botPhone, botLID) && (p.IsAdmin || p.IsSuperAdmin) {
			botIsAdmin = true
		}
	}

	if !callerIsAdmin {
		return nil, false, ic.Reply(ctx, "⛔ Only *Group Admins* (or the Bot Owner) can run this command.")
	}
	if requireBotAdmin && !botIsAdmin {
		return nil, false, ic.Reply(ctx, "⚠️ Please make this bot's WhatsApp account a *Group Admin* first so it can manage members!")
	}
	return gInfo, true, nil
}

func checkProtectedTarget(ic *bot.IncomingContext, p types.GroupParticipant) string {
	if p.IsSuperAdmin {
		return "⛔ Cannot kick or ban the *Group Creator*."
	}
	var botPhone, botLID string
	if ic.Client.WA.Store != nil {
		if ic.Client.WA.Store.ID != nil {
			botPhone = ic.Client.WA.Store.ID.User
		}
		botLID = ic.Client.WA.Store.LID.User
	}
	if participantMatchesUser(p, botPhone, botLID) {
		return "😅 I can't kick myself!"
	}
	if p.PhoneNumber.User != "" && ic.Client.Cfg.OwnerPhones[p.PhoneNumber.User] {
		return "⛔ Cannot kick or ban a configured Bot Owner."
	}
	return ""
}

// resolveParticipantTargets finds target GroupParticipants from:
// 1) @mentions (MentionedJID), 2) typed numbers like `@08123456` / `628123456`, or 3) quoted message sender!
func resolveParticipantTargets(ic *bot.IncomingContext, gInfo *types.GroupInfo) ([]types.GroupParticipant, string, error) {
	var matched []types.GroupParticipant
	seen := make(map[string]bool)
	addUnique := func(p types.GroupParticipant) {
		k := p.JID.ToNonAD().String()
		if !seen[k] {
			seen[k] = true
			matched = append(matched, p)
		}
	}

	// 1. Check native WhatsApp @mentions
	for _, rawMention := range extractMentionedJIDs(ic.Event.Message) {
		mUser := strings.Split(strings.TrimPrefix(rawMention, "@"), "@")[0]
		if p, ok := findParticipant(gInfo.Participants, mUser); ok {
			addUnique(p)
		}
	}

	// 2. Parse typed @number / phone arguments and collect trailing reason words
	var reasonWords []string
	for _, tok := range ic.Args {
		digits := moderation.ExtractDigits(tok)
		if (strings.HasPrefix(tok, "@") || strings.HasPrefix(tok, "+") || len(digits) >= 7) && len(digits) >= 6 {
			if p, ok := findParticipant(gInfo.Participants, digits); ok {
				addUnique(p)
				continue
			}
			// If it was an @mention token whose JID was already resolved via MentionedJID, skip adding it to reason
			if strings.HasPrefix(tok, "@") && len(matched) > 0 {
				continue
			}
		}
		reasonWords = append(reasonWords, tok)
	}

	// 3. Fallback to quoted/replied message participant (swipe-reply `!kick` or `!ban spam`)
	if len(matched) == 0 {
		if quotedSender := extractQuotedParticipant(ic.Event.Message); quotedSender != "" {
			qUser := strings.Split(quotedSender, "@")[0]
			if p, ok := findParticipant(gInfo.Participants, qUser); ok {
				addUnique(p)
			}
		}
	}

	if len(matched) == 0 {
		return nil, "", fmt.Errorf("couldn't find that member in this group")
	}
	return matched, strings.TrimSpace(strings.Join(reasonWords, " ")), nil
}

func findParticipant(participants []types.GroupParticipant, query string) (types.GroupParticipant, bool) {
	variants := moderation.NormalizePhoneVariants(query)
	if len(variants) == 0 && query != "" {
		variants = []string{query}
	}

	// Exact match pass on JID.User, PhoneNumber.User, or LID.User
	for _, p := range participants {
		for _, v := range variants {
			if participantMatchesUser(p, v, v) {
				return p, true
			}
		}
	}

	// Unambiguous suffix match (handles cases where user typed `@97217612` or local number without country prefix)
	digits := strings.TrimLeft(moderation.ExtractDigits(query), "0")
	if len(digits) >= 7 {
		var suffixHits []types.GroupParticipant
		for _, p := range participants {
			if strings.HasSuffix(p.PhoneNumber.User, digits) || strings.HasSuffix(p.JID.User, digits) {
				suffixHits = append(suffixHits, p)
			}
		}
		if len(suffixHits) == 1 {
			return suffixHits[0], true
		}
	}

	return types.GroupParticipant{}, false
}

func participantMatchesUser(p types.GroupParticipant, u1, u2 string) bool {
	candidates := []string{p.JID.User, p.PhoneNumber.User, p.LID.User}
	for _, c := range candidates {
		if c == "" {
			continue
		}
		if (u1 != "" && c == u1) || (u2 != "" && c == u2) {
			return true
		}
	}
	return false
}

func displayNumberOrUser(p types.GroupParticipant) string {
	if p.PhoneNumber.User != "" {
		return p.PhoneNumber.User
	}
	return p.JID.User
}

func extractMentionedJIDs(msg *waE2E.Message) []string {
	if ci := extractContextInfo(msg); ci != nil {
		return ci.GetMentionedJID()
	}
	return nil
}

func extractQuotedParticipant(msg *waE2E.Message) string {
	if ci := extractContextInfo(msg); ci != nil {
		return ci.GetParticipant()
	}
	return ""
}

func extractContextInfo(msg *waE2E.Message) *waE2E.ContextInfo {
	if msg == nil {
		return nil
	}
	if ext := msg.GetExtendedTextMessage(); ext != nil && ext.GetContextInfo() != nil {
		return ext.GetContextInfo()
	}
	if img := msg.GetImageMessage(); img != nil && img.GetContextInfo() != nil {
		return img.GetContextInfo()
	}
	if vid := msg.GetVideoMessage(); vid != nil && vid.GetContextInfo() != nil {
		return vid.GetContextInfo()
	}
	if doc := msg.GetDocumentMessage(); doc != nil && doc.GetContextInfo() != nil {
		return doc.GetContextInfo()
	}
	return nil
}
