package bot

import (
	"context"
	"errors"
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
	commands          map[string]*Command
	uniqueCmds        []*Command
	middlewares       []Middleware
	triggers          []TriggerFunc
	groupInfoHandlers []GroupInfoFunc
}

func NewRouter(client *Client, cfg *config.Config, agyBridge *agy.Bridge, gameMgr *games.Manager) *Router {
	return &Router{
		client:    client,
		cfg:       cfg,
		agyBridge: agyBridge,
		gameMgr:   gameMgr,
		commands:  make(map[string]*Command),
	}
}

func (r *Router) RegisterCommand(cmd Command) {
	c := cmd
	primary := strings.ToLower(strings.TrimSpace(c.Name))
	c.Name = primary
	r.commands[primary] = &c
	r.uniqueCmds = append(r.uniqueCmds, &c)
	for _, alias := range c.Aliases {
		a := strings.ToLower(strings.TrimSpace(alias))
		if a != "" {
			r.commands[a] = &c
		}
	}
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

	// 2. Run global middlewares
	for _, mw := range r.middlewares {
		if !mw(ctx, ic) {
			return
		}
	}

	// 3. Explicit `!command` dispatch
	if ic.Command != "" {
		cmd, ok := r.commands[ic.Command]
		if !ok {
			return
		}
		if cmd.AdminOnly && !ic.IsOwner {
			_ = ic.Reply(ctx, "⛔ Sepurane sam, perintah iki mek gawe juragane bot (Owner) tok!")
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
	if errors.Is(err, agy.ErrBusy) {
		_ = ic.Reply(ctx, "⏳ Sabar sam, pesenmu sik akeh tho antri. Entenono jawaban sing mau sik.")
		return
	}
	if err != nil {
		log.Printf("[Agy] error answering %s (%s): %v", ic.SenderName, ic.SenderJID, err)
		_ = ic.Reply(ctx, fmt.Sprintf("⚠️ Waduh sam, gagal njupuk balesan teko Antigravity (`agy`): %v", err))
	}
}
