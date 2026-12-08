package bot

import (
	"context"
	"fmt"
	"log"
	"sort"
	"strings"
	"time"

	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"

	"wa-agy-bot/internal/agy"
	"wa-agy-bot/internal/config"
	"wa-agy-bot/internal/games"
)

// IncomingContext bundles all parsed metadata & helpers for a single incoming WhatsApp message.
type IncomingContext struct {
	Client         *Client
	Event          *events.Message
	Text           string
	Command        string   // Lowercase command name without prefix (empty if not a command)
	Args           []string // Whitespace-split arguments
	RawArgs        string   // Unsplit remainder after the command token
	SenderJID      types.JID
	ChatKey        string // Canonical chat key (user@s.whatsapp.net or group@g.us)
	SenderName     string
	IsSavedContact bool
	IsOwner        bool
	BotDirected    bool // Message addresses the bot (command, reply to bot, DM, or active game); only these are rate-limited.
}

// Reply sends a quoted reply to the message that triggered this context.
func (ic *IncomingContext) Reply(ctx context.Context, text string) error {
	return ic.Client.ReplyText(ctx, ic.Event, text)
}

// React attaches an emoji reaction to the message.
func (ic *IncomingContext) React(ctx context.Context, emoji string) error {
	return ic.Client.React(ctx, ic.Event, emoji)
}

// CommandFunc handles a prefix command (e.g. `!ping`, `!ask`, `!game`).
type CommandFunc func(ctx context.Context, ic *IncomingContext) error

// Command describes a registered bot command.
type Command struct {
	Name        string
	Aliases     []string
	Category    string
	Usage       string
	Description string
	AdminOnly   bool
	Handler     CommandFunc
}

// Middleware wraps message execution (return false to stop processing).
type Middleware func(ctx context.Context, ic *IncomingContext) bool

// TriggerFunc allows custom non-prefix features (keyword bots, media handlers, etc.).
// Return handled=true to stop further pipeline stages (such as auto-reply).
type TriggerFunc func(ctx context.Context, ic *IncomingContext) (handled bool, err error)

// GroupInfoFunc reacts to WhatsApp group membership/metadata events (e.g. auto-enforcing bans on join).
type GroupInfoFunc func(ctx context.Context, client *Client, evt *events.GroupInfo)

// Router dispatches incoming WhatsApp events across commands, multiplayer games,
// custom triggers, and Antigravity (`agy`) auto-replies.
type Router struct {
	client            *Client
	cfg               *config.Config
	agyBridge         *agy.Bridge
	gameMgr           *games.Manager
	featureStore      *FeatureStore
	commands          map[string]*Command
	uniqueCmds        []*Command
	middlewares       []Middleware
	triggers          []TriggerFunc
	groupInfoHandlers []GroupInfoFunc
	accessGate        *accessGate
}

func NewRouter(client *Client, cfg *config.Config, agyBridge *agy.Bridge, gameMgr *games.Manager) *Router {
	if cfg == nil {
		cfg = &config.Config{DataDir: "./data", CommandPrefix: "!"}
	}
	r := &Router{client: client, cfg: cfg, agyBridge: agyBridge, gameMgr: gameMgr, commands: make(map[string]*Command)}
	r.accessGate = newAccessGate(cfg.AccessToken, cfg.DMAccessToken, cfg.DataDir+"/authorized_users.json")
	r.Use(func(ctx context.Context, ic *IncomingContext) bool {
		if ic.IsOwner || r.accessGate.Authorized(ic.SenderJID, ic.Event != nil && ic.Event.Info.IsGroup) {
			return true
		}
		if ic.Command == "akses" {
			if len(ic.Args) != 1 {
				_ = ic.Reply(ctx, "Ketik *!akses <token>* untuk membuka akses.")
				return false
			}
			switch r.accessGate.Authorize(ic.SenderJID, ic.Args[0], ic.Event != nil && ic.Event.Info.IsGroup) {
			case accessAuthorized:
				_ = ic.Reply(ctx, "Akses berhasil dibuka. Semua fitur sekarang bisa dipakai.")
			case accessUnavailable:
				_ = ic.Reply(ctx, "Akses belum disiapkan admin. Hubungi pemilik bot.")
			default:
				_ = ic.Reply(ctx, "Token aksesnya salah. Coba lagi dengan *!akses <token>*.")
			}
			return false
		}
		_ = ic.Reply(ctx, "Akses belum dibuka. Kirim *!akses <token>* dulu.")
		return false
	})
	return r
}

func (r *Router) RegisterCommand(cmd Command) {
	c := cmd
	primary := strings.ToLower(strings.TrimSpace(c.Name))
	if primary == "" {
		panic("command name must not be empty")
	}
	c.Name = primary
	tokens := []string{primary}
	seen := map[string]bool{primary: true}
	aliases := make([]string, 0, len(c.Aliases))
	for _, alias := range c.Aliases {
		a := strings.ToLower(strings.TrimSpace(alias))
		if a == "" {
			continue
		}
		if seen[a] {
			panic(fmt.Sprintf("duplicate command token %q in %q", a, primary))
		}
		seen[a] = true
		tokens = append(tokens, a)
		aliases = append(aliases, a)
	}
	for _, token := range tokens {
		if existing, ok := r.commands[token]; ok {
			panic(fmt.Sprintf("command token %q for %q already belongs to %q", token, primary, existing.Name))
		}
	}
	c.Aliases = aliases
	r.commands[primary] = &c
	r.uniqueCmds = append(r.uniqueCmds, &c)
	for _, alias := range aliases {
		r.commands[alias] = &c
	}
}

func (r *Router) SetFeatureStore(store *FeatureStore) {
	r.featureStore = store
}

func (r *Router) lookupEnabledCommand(name string) (*Command, bool) {
	cmd, ok := r.commands[strings.ToLower(strings.TrimSpace(name))]
	if !ok || (r.featureStore != nil && !r.featureStore.Enabled(cmd.Name)) {
		return nil, false
	}
	return cmd, true
}

func (r *Router) Use(mw Middleware) {
	r.middlewares = append(r.middlewares, mw)
}

func (r *Router) RegisterTrigger(fn TriggerFunc) {
	r.triggers = append(r.triggers, fn)
}

func (r *Router) OnGroupInfo(fn GroupInfoFunc) {
	r.groupInfoHandlers = append(r.groupInfoHandlers, fn)
}

func (r *Router) Commands() []*Command {
	all := r.AllCommands()
	out := all[:0]
	for _, cmd := range all {
		if r.featureStore == nil || r.featureStore.Enabled(cmd.Name) {
			out = append(out, cmd)
		}
	}
	return out
}

func (r *Router) AllCommands() []*Command {
	out := make([]*Command, len(r.uniqueCmds))
	copy(out, r.uniqueCmds)
	sort.Slice(out, func(i, j int) bool {
		if out[i].Category != out[j].Category {
			return out[i].Category < out[j].Category
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// botDirected reports whether a message addresses the bot and should therefore
// be subject to the anti-spam cooldown: prefix commands, private chats (the
// auto-reply domain), swipe-replies to bot messages, and game input from
// players in an active room. Plain group chatter is never rate-limited.
func (r *Router) botDirected(ic *IncomingContext, evt *events.Message) bool {
	if ic.Command != "" || !evt.Info.IsGroup {
		return true
	}
	if r.client.IsReplyToBot(evt) {
		return true
	}
	return r.gameMgr != nil && r.gameMgr.IsPlayerInActiveRoom(ic.SenderJID.String())
}

// HandleEvent is registered directly on whatsmeow's AddEventHandler.
func (r *Router) HandleEvent(rawEvt any) {
	switch evt := rawEvt.(type) {
	case *events.Message:
		// Process each message in its own goroutine so slow AI queries never block game turns!
		go r.handleMessage(context.Background(), evt)
	case *events.GroupInfo:
		for _, fn := range r.groupInfoHandlers {
			h := fn
			go h(context.Background(), r.client, evt)
		}
	case *events.Connected:
		log.Println("[WhatsApp] Connected and ready to receive messages!")
	}
}

func (r *Router) handleMessage(ctx context.Context, evt *events.Message) {
	// 1. Basic filtering: ignore status broadcasts, newsletters, edits, old history syncs, and our own bot echoes.
	if evt.Info.Chat == types.StatusBroadcastJID || evt.Info.Chat.Server == types.NewsletterServer {
		return
	}
	if evt.IsEdit || r.client.WasSentByBot(evt.Info.ID) {
		return
	}
	if !evt.Info.Timestamp.IsZero() && evt.Info.Timestamp.Before(r.client.StartedAt.Add(-2*time.Minute)) {
		return
	}

	text := strings.TrimSpace(ExtractText(evt.Message))
	hasDirectMedia := HasMedia(evt.Message)
	if text == "" && !hasDirectMedia {
		return
	}

	isPrefixCmd := strings.HasPrefix(text, r.cfg.CommandPrefix) && len(text) > len(r.cfg.CommandPrefix)

	// Ignore messages sent by the user's own account to other people unless it's an explicit `!` command
	// or inside their own "Message Yourself" chat when ALLOW_SELF_CHAT_CMD=true.
	if evt.Info.IsFromMe {
		if !isPrefixCmd && !(r.cfg.AllowSelfChatCmd && r.client.IsSelfChat(evt.Info)) {
			return
		}
		// Even in self-chat, don't auto-forward unprefixed personal notes to agy unless explicitly in a game turn.
	}

	senderJID := r.client.CanonicalUserJID(ctx, evt.Info)
	chatKey := r.client.CanonicalChatKey(ctx, evt.Info)
	isSaved, contactName := r.client.IsSavedContact(ctx, evt.Info)
	displayName := strings.TrimSpace(contactName)
	if displayName == "" {
		displayName = strings.TrimSpace(evt.Info.PushName)
	}
	if displayName == "" {
		displayName = senderJID.User
	}

	ic := &IncomingContext{
		Client:         r.client,
		Event:          evt,
		Text:           text,
		SenderJID:      senderJID,
		ChatKey:        chatKey,
		SenderName:     displayName,
		IsSavedContact: isSaved,
		IsOwner:        r.client.IsOwner(ctx, evt.Info),
	}

	// Record non-command chat messages in bounded memory for `!tldr` & `!snipe`.
	if !isPrefixCmd && text != "" && r.client.History != nil {
		ts := evt.Info.Timestamp
		if ts.IsZero() {
			ts = time.Now()
		}
		r.client.History.Record(chatKey, StoredMessage{
			ID:         string(evt.Info.ID),
			SenderJID:  senderJID.String(),
			SenderName: displayName,
			Text:       text,
			Timestamp:  ts,
		})
	}

	if isPrefixCmd {
		withoutPrefix := strings.TrimSpace(text[len(r.cfg.CommandPrefix):])
		fields := strings.Fields(withoutPrefix)
		if len(fields) > 0 {
			ic.Command = strings.ToLower(fields[0])
			ic.Args = fields[1:]
			ic.RawArgs = strings.TrimSpace(strings.TrimPrefix(withoutPrefix, fields[0]))
		}
	}

	// Mark bot-directed messages before the middlewares run: only these are
	// subject to the anti-spam cooldown. Plain group chatter passes untouched.
	ic.BotDirected = r.botDirected(ic, evt)

	// 2. Run global middlewares
	for _, mw := range r.middlewares {
		if !mw(ctx, ic) {
			return
		}
	}

	// 3. Explicit `!command` dispatch
	if ic.Command != "" {
		registered, exists := r.commands[ic.Command]
		if !exists {
			return
		}
		cmd, enabled := r.lookupEnabledCommand(ic.Command)
		if !enabled {
			_ = ic.Reply(ctx, fmt.Sprintf("Fitur `%s%s` sedang dinonaktifkan lewat dashboard.", r.cfg.CommandPrefix, registered.Name))
			return
		}
		if cmd.AdminOnly && !ic.IsOwner {
			_ = ic.Reply(ctx, "⛔ Perintah ini khusus pemilik bot (Owner).")
			return
		}
		if err := cmd.Handler(ctx, ic); err != nil {
			log.Printf("[Router] command %q error: %v", ic.Command, err)
			_ = ic.Reply(ctx, fmt.Sprintf("⚠️ %v", err))
		}
		return
	}

	// 4. Turn-based multiplayer direct move input (when sender is in an active game & it's their turn)
	if r.gameMgr != nil {
		outMsgs, moveErr, handled := r.gameMgr.TryDirectInput(
			ic.SenderJID.String(),
			evt.Info.Chat.ToNonAD().String(),
			ic.Text,
			evt.Info.IsGroup,
		)
		if handled {
			if moveErr != nil {
				_ = ic.Reply(ctx, fmt.Sprintf("⚠️ %v", moveErr))
				return
			}
			for _, m := range outMsgs {
				if err := r.client.SendTextJIDString(ctx, m.ChatID, m.Text); err != nil {
					log.Printf("[GameBroadcast] failed sending to %s: %v", m.ChatID, err)
				}
			}
			return
		}
	}

	// 5. Custom non-prefix triggers (easy extension hook for custom WhatsApp features!)
	for _, trig := range r.triggers {
		handled, err := trig(ctx, ic)
		if err != nil {
			log.Printf("[Trigger] error: %v", err)
		}
		if handled {
			return
		}
	}

	// 6. Antigravity (`agy`) Auto-Reply for Direct Messages (Saved Contacts / Enabled Chats)
	if !evt.Info.IsGroup && !evt.Info.IsFromMe && r.agyBridge != nil && r.cfg.AgyEnabled {
		// Do not auto-reply with AI if the user is waiting inside an active game lobby/match.
		if r.gameMgr != nil && r.gameMgr.IsPlayerInActiveRoom(ic.SenderJID.String()) {
			return
		}
		if r.agyBridge.State().ShouldAutoReply(ic.ChatKey, ic.IsSavedContact) {
			r.forwardToAgy(ctx, ic, ic.Text)
		}
	}
}

// ForwardToAgy sends promptText to Antigravity (`agy`) with typing indicator and replies to the sender.
func (r *Router) ForwardToAgy(ctx context.Context, ic *IncomingContext, promptText string) {
	r.forwardToAgy(ctx, ic, promptText)
}

func (r *Router) forwardToAgy(ctx context.Context, ic *IncomingContext, promptText string) {
	err := r.client.WithTyping(ctx, ic.Event.Info.Chat, func() error {
		attachments, dlErr := r.client.DownloadMediaForAgy(ctx, ic.Event, r.agyBridge.WorkspaceDir(), true)
		if dlErr != nil {
			log.Printf("[Agy] media download warning for %s: %v", ic.SenderJID, dlErr)
		}
		answer, askErr := r.agyBridge.AskWithAttachments(ctx, ic.SenderJID.String(), ic.SenderName, promptText, attachments)
		if askErr != nil {
			return askErr
		}
		return ic.Reply(ctx, answer)
	})
	if err != nil {
		log.Printf("[Agy] error answering %s (%s): %v", ic.SenderName, ic.SenderJID, err)
		_ = ic.Reply(ctx, fmt.Sprintf("⚠️ Gagal mendapatkan balasan dari Hermes (Codex): %v", err))
	}
}
