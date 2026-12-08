package bot

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/mdp/qrterminal/v3"
	"go.mau.fi/whatsmeow"
	waE2E "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/store/sqlstore"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	waLog "go.mau.fi/whatsmeow/util/log"
	"google.golang.org/protobuf/proto"
	_ "modernc.org/sqlite"

	"wa-agy-bot/internal/config"
)

// Client wraps whatsmeow.Client with convenience helpers for custom WhatsApp features.
type Client struct {
	WA        *whatsmeow.Client
	Cfg       *config.Config
	StartedAt time.Time
	History   *ChatHistory

	sentMu  sync.Mutex
	sentIDs map[types.MessageID]time.Time
}

// OpenSQLStore initializes a pure-Go SQLite container (no CGO / gcc required on Windows).
func OpenSQLStore(ctx context.Context, dbPath string, logger waLog.Logger) (*sqlstore.Container, error) {
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		return nil, fmt.Errorf("create session directory: %w", err)
	}
	slashPath := filepath.ToSlash(dbPath)
	dsn := fmt.Sprintf("file:%s?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)", slashPath)
	return sqlstore.New(ctx, "sqlite", dsn, logger)
}

// NewClient initializes the SQLite session store and creates a whatsmeow Client.
func NewClient(ctx context.Context, cfg *config.Config) (*Client, error) {
	dbLog := waLog.Stdout("Database", "WARN", true)
	container, err := OpenSQLStore(ctx, cfg.SessionDBPath, dbLog)
	if err != nil {
		return nil, fmt.Errorf("open whatsmeow sqlstore: %w", err)
	}

	deviceStore, err := container.GetFirstDevice(ctx)
	if err != nil {
		return nil, fmt.Errorf("get device store: %w", err)
	}

	clientLog := waLog.Stdout("WhatsApp", "INFO", true)
	waClient := whatsmeow.NewClient(deviceStore, clientLog)

	return &Client{
		WA:        waClient,
		Cfg:       cfg,
		StartedAt: time.Now(),
		History:   NewChatHistory(100),
		sentIDs:   make(map[types.MessageID]time.Time),
	}, nil
}

// ConnectAndAuthenticate connects to WhatsApp and handles QR code or 8-digit phone pairing.
func (c *Client) ConnectAndAuthenticate(ctx context.Context) error {
	if c.WA.Store.ID != nil {
		return c.WA.Connect()
	}

	qrChan, err := c.WA.GetQRChannel(ctx)
	if err != nil {
		return fmt.Errorf("get QR channel: %w", err)
	}

	if err := c.WA.Connect(); err != nil {
		return fmt.Errorf("connect to WhatsApp: %w", err)
	}

	pairedViaCode := false
	go func() {
		for item := range qrChan {
			switch item.Event {
			case "code":
				if c.Cfg.PairPhoneNumber != "" && !pairedViaCode {
					code, pairErr := c.WA.PairPhone(
						ctx,
						c.Cfg.PairPhoneNumber,
						true,
						whatsmeow.PairClientChrome,
						"Chrome (Windows)",
					)
					if pairErr != nil {
						fmt.Printf("\n[Auth] Failed to generate pairing code for %s: %v\nFalling back to QR code:\n", c.Cfg.PairPhoneNumber, pairErr)
					} else {
						pairedViaCode = true
						fmt.Printf("\n======================================================\n")
						fmt.Printf("  WHATSAPP PAIRING CODE:  %s\n", code)
						fmt.Printf("  Open WhatsApp -> Linked Devices -> Link with phone #\n")
						fmt.Printf("======================================================\n\n")
						continue
					}
				}
				if !pairedViaCode {
					fmt.Println("\nScan this QR code with WhatsApp (Linked Devices -> Link a Device):")
					qrterminal.GenerateHalfBlock(item.Code, qrterminal.L, os.Stdout)
					fmt.Println()
				}
			case "success":
				fmt.Println("\n[Auth] Successfully linked WhatsApp device!")
			case "timeout":
				fmt.Println("\n[Auth] QR / pairing session timed out. Restart the bot to try again.")
			default:
				fmt.Printf("\n[Auth] Login event: %s\n", item.Event)
			}
		}
	}()

	return nil
}

// SendText sends a plain message to any JID string or types.JID and records the outgoing ID.
func (c *Client) SendText(ctx context.Context, to types.JID, text string) error {
	id := c.WA.GenerateMessageID()
	c.trackSentID(id)

	msg := &waE2E.Message{
		Conversation: proto.String(text),
	}
	_, err := c.WA.SendMessage(ctx, to, msg, whatsmeow.SendRequestExtra{ID: id})
	return err
}

// SendTextWithMentions sends a message highlighting @mentions (e.g. `@628123...`) in a group.
func (c *Client) SendTextWithMentions(ctx context.Context, to types.JID, text string, mentionedJIDs []string) error {
	id := c.WA.GenerateMessageID()
	c.trackSentID(id)

	msg := &waE2E.Message{
		ExtendedTextMessage: &waE2E.ExtendedTextMessage{
			Text: proto.String(text),
			ContextInfo: &waE2E.ContextInfo{
				MentionedJID: mentionedJIDs,
			},
		},
	}
	_, err := c.WA.SendMessage(ctx, to, msg, whatsmeow.SendRequestExtra{ID: id})
	return err
}

// SendTextJIDString parses a JID string and sends a text message.
func (c *Client) SendTextJIDString(ctx context.Context, rawJID, text string) error {
	jid, err := types.ParseJID(rawJID)
	if err != nil {
		return fmt.Errorf("parse JID %q: %w", rawJID, err)
	}
	return c.SendText(ctx, jid, text)
}

// ReplyText sends a quoted reply referencing the incoming message event.
func (c *Client) ReplyText(ctx context.Context, evt *events.Message, text string) error {
	id := c.WA.GenerateMessageID()
	c.trackSentID(id)

	participant := evt.Info.Sender.ToNonAD().String()
	msg := &waE2E.Message{
		ExtendedTextMessage: &waE2E.ExtendedTextMessage{
			Text: proto.String(text),
			ContextInfo: &waE2E.ContextInfo{
				StanzaID:      proto.String(string(evt.Info.ID)),
				Participant:   proto.String(participant),
				QuotedMessage: evt.Message,
			},
		},
	}
	_, err := c.WA.SendMessage(ctx, evt.Info.Chat, msg, whatsmeow.SendRequestExtra{ID: id})
	return err
}

// React adds (or clears with "") an emoji reaction on an incoming message.
func (c *Client) React(ctx context.Context, evt *events.Message, emoji string) error {
	id := c.WA.GenerateMessageID()
	c.trackSentID(id)

	reactionMsg := c.WA.BuildReaction(evt.Info.Chat, evt.Info.Sender, evt.Info.ID, emoji)
	_, err := c.WA.SendMessage(ctx, evt.Info.Chat, reactionMsg, whatsmeow.SendRequestExtra{ID: id})
	return err
}

// SendImage uploads raw image bytes to WhatsApp and sends them with an optional caption.
func (c *Client) SendImage(ctx context.Context, to types.JID, imageBytes []byte, mimeType, caption string) error {
	up, err := c.WA.Upload(ctx, imageBytes, whatsmeow.MediaImage)
	if err != nil {
		return fmt.Errorf("upload image: %w", err)
	}
	if mimeType == "" {
		mimeType = "image/png"
	}
	id := c.WA.GenerateMessageID()
	c.trackSentID(id)

	msg := &waE2E.Message{
		ImageMessage: &waE2E.ImageMessage{
			Caption:       proto.String(caption),
			Mimetype:      proto.String(mimeType),
			URL:           &up.URL,
			DirectPath:    &up.DirectPath,
			MediaKey:      up.MediaKey,
			FileEncSHA256: up.FileEncSHA256,
			FileSHA256:    up.FileSHA256,
			FileLength:    &up.FileLength,
		},
	}
	_, err = c.WA.SendMessage(ctx, to, msg, whatsmeow.SendRequestExtra{ID: id})
	return err
}

// ReplySticker uploads a 512x512 WebP sticker and sends it as a quoted reply.
func (c *Client) ReplySticker(ctx context.Context, evt *events.Message, webpBytes []byte) error {
	up, err := c.WA.Upload(ctx, webpBytes, whatsmeow.MediaImage)
	if err != nil {
		return fmt.Errorf("upload sticker: %w", err)
	}
	id := c.WA.GenerateMessageID()
	c.trackSentID(id)

	dim := uint32(512)
	participant := evt.Info.Sender.ToNonAD().String()
	msg := &waE2E.Message{
		StickerMessage: &waE2E.StickerMessage{
			URL:           &up.URL,
			DirectPath:    &up.DirectPath,
			MediaKey:      up.MediaKey,
			FileEncSHA256: up.FileEncSHA256,
			FileSHA256:    up.FileSHA256,
			FileLength:    &up.FileLength,
			Mimetype:      proto.String("image/webp"),
			Width:         &dim,
			Height:        &dim,
			IsAnimated:    proto.Bool(false),
			ContextInfo: &waE2E.ContextInfo{
				StanzaID:      proto.String(string(evt.Info.ID)),
				Participant:   proto.String(participant),
				QuotedMessage: evt.Message,
			},
		},
	}
	_, err = c.WA.SendMessage(ctx, evt.Info.Chat, msg, whatsmeow.SendRequestExtra{ID: id})
	return err
}

// ReplyImage uploads image bytes and sends them as a quoted reply.
func (c *Client) ReplyImage(ctx context.Context, evt *events.Message, imageBytes []byte, mimeType, caption string) error {
	up, err := c.WA.Upload(ctx, imageBytes, whatsmeow.MediaImage)
	if err != nil {
		return fmt.Errorf("upload image: %w", err)
	}
	id := c.WA.GenerateMessageID()
	c.trackSentID(id)
	if mimeType == "" {
		mimeType = "image/png"
	}
	msg := &waE2E.Message{
		ImageMessage: &waE2E.ImageMessage{
			Caption:       proto.String(caption),
			Mimetype:      proto.String(mimeType),
			URL:           &up.URL,
			DirectPath:    &up.DirectPath,
			MediaKey:      up.MediaKey,
			FileEncSHA256: up.FileEncSHA256,
			FileSHA256:    up.FileSHA256,
			FileLength:    &up.FileLength,
			ContextInfo: &waE2E.ContextInfo{
				StanzaID:      proto.String(string(evt.Info.ID)),
				Participant:   proto.String(evt.Info.Sender.ToNonAD().String()),
				QuotedMessage: evt.Message,
			},
		},
	}
	_, err = c.WA.SendMessage(ctx, evt.Info.Chat, msg, whatsmeow.SendRequestExtra{ID: id})
	return err
}

// ReplyAudio uploads audio bytes and sends them as a quoted, inline-playable
// audio message (PTT=false so it shows as music, not a voice note).
func (c *Client) ReplyAudio(ctx context.Context, evt *events.Message, audioBytes []byte, mimeType string, seconds uint32) error {
	up, err := c.WA.Upload(ctx, audioBytes, whatsmeow.MediaAudio)
	if err != nil {
		return fmt.Errorf("upload audio: %w", err)
	}
	id := c.WA.GenerateMessageID()
	c.trackSentID(id)
	if mimeType == "" {
		mimeType = "audio/mpeg"
	}
	msg := &waE2E.Message{
		AudioMessage: &waE2E.AudioMessage{
			URL:           &up.URL,
			DirectPath:    &up.DirectPath,
			MediaKey:      up.MediaKey,
			FileEncSHA256: up.FileEncSHA256,
			FileSHA256:    up.FileSHA256,
			FileLength:    &up.FileLength,
			Mimetype:      proto.String(mimeType),
			Seconds:       &seconds,
			PTT:           proto.Bool(false),
			ContextInfo: &waE2E.ContextInfo{
				StanzaID:      proto.String(string(evt.Info.ID)),
				Participant:   proto.String(evt.Info.Sender.ToNonAD().String()),
				QuotedMessage: evt.Message,
			},
		},
	}
	_, err = c.WA.SendMessage(ctx, evt.Info.Chat, msg, whatsmeow.SendRequestExtra{ID: id})
	return err
}

// SendPoll creates and sends a native interactive clickable WhatsApp Poll.
func (c *Client) SendPoll(ctx context.Context, to types.JID, question string, options []string, selectableCount int) error {
	if selectableCount < 1 {
		selectableCount = 1
	}
	id := c.WA.GenerateMessageID()
	c.trackSentID(id)

	pollMsg := c.WA.BuildPollCreation(question, options, selectableCount)
	_, err := c.WA.SendMessage(ctx, to, pollMsg, whatsmeow.SendRequestExtra{ID: id})
	return err
}

// WithTyping displays "typing..." in the chat while fn executes.
func (c *Client) WithTyping(ctx context.Context, chat types.JID, fn func() error) error {
	_ = c.WA.SendChatPresence(ctx, chat, types.ChatPresenceComposing, types.ChatPresenceMediaText)
	defer func() {
		_ = c.WA.SendChatPresence(ctx, chat, types.ChatPresencePaused, types.ChatPresenceMediaText)
	}()
	return fn()
}

// CanonicalUserJID resolves LID addresses to standard phone JIDs (@s.whatsapp.net)
// whenever known, ensuring consistent user identity across DMs and Groups.
func (c *Client) CanonicalUserJID(ctx context.Context, info types.MessageInfo) types.JID {
	sender := info.Sender.ToNonAD()
	if sender.Server == types.HiddenUserServer {
		if !info.SenderAlt.IsEmpty() && info.SenderAlt.Server == types.DefaultUserServer {
			return info.SenderAlt.ToNonAD()
		}
		if c.WA != nil && c.WA.Store != nil && c.WA.Store.LIDs != nil {
			if pn, err := c.WA.Store.LIDs.GetPNForLID(ctx, sender); err == nil && !pn.IsEmpty() {
				return pn.ToNonAD()
			}
		}
	}
	return sender
}

// CanonicalChatKey resolves a DM chat JID to its canonical user JID string for per-chat settings.
func (c *Client) CanonicalChatKey(ctx context.Context, info types.MessageInfo) string {
	if info.IsGroup {
		return info.Chat.ToNonAD().String()
	}
	chat := info.Chat.ToNonAD()
	if chat.Server == types.HiddenUserServer {
		if !info.RecipientAlt.IsEmpty() && info.RecipientAlt.Server == types.DefaultUserServer {
			return info.RecipientAlt.ToNonAD().String()
		}
		if !info.SenderAlt.IsEmpty() && !info.IsFromMe && info.SenderAlt.Server == types.DefaultUserServer {
			return info.SenderAlt.ToNonAD().String()
		}
		if c.WA != nil && c.WA.Store != nil && c.WA.Store.LIDs != nil {
			if pn, err := c.WA.Store.LIDs.GetPNForLID(ctx, chat); err == nil && !pn.IsEmpty() {
				return pn.ToNonAD().String()
			}
		}
	}
	return chat.String()
}

// IsSavedContact checks whether the sender is saved in your WhatsApp address book.
func (c *Client) IsSavedContact(ctx context.Context, info types.MessageInfo) (bool, string) {
	if c.WA == nil || c.WA.Store == nil || c.WA.Store.Contacts == nil {
		return false, info.PushName
	}

	candidates := []types.JID{c.CanonicalUserJID(ctx, info), info.Sender.ToNonAD()}
	for _, jid := range candidates {
		if jid.IsEmpty() {
			continue
		}
		contact, err := c.WA.Store.Contacts.GetContact(ctx, jid)
		if err == nil && contact.Found && (strings.TrimSpace(contact.FullName) != "" || strings.TrimSpace(contact.FirstName) != "") {
			name := strings.TrimSpace(contact.FullName)
			if name == "" {
				name = strings.TrimSpace(contact.FirstName)
			}
			return true, name
		}
	}
	return false, info.PushName
}

// IsOwner returns true if the message came from your own account or a configured OWNER_PHONES number.
func (c *Client) IsOwner(ctx context.Context, info types.MessageInfo) bool {
	if info.IsFromMe {
		return true
	}
	canon := c.CanonicalUserJID(ctx, info)
	return c.Cfg.OwnerPhones[canon.User]
}

// IsSelfChat returns true when messaging your own "Message Yourself" note-to-self chat.
func (c *Client) IsSelfChat(info types.MessageInfo) bool {
	if info.IsGroup || c.WA == nil || c.WA.Store == nil || c.WA.Store.ID == nil {
		return false
	}
	ownPhone := c.WA.Store.ID.User
	ownLID := c.WA.Store.LID.User
	chatUser := info.Chat.User
	return (ownPhone != "" && chatUser == ownPhone) || (ownLID != "" && chatUser == ownLID)
}

func (c *Client) trackSentID(id types.MessageID) {
	c.sentMu.Lock()
	defer c.sentMu.Unlock()
	now := time.Now()
	c.sentIDs[id] = now
	if len(c.sentIDs) > 500 {
		cutoff := now.Add(-10 * time.Minute)
		for k, ts := range c.sentIDs {
			if ts.Before(cutoff) {
				delete(c.sentIDs, k)
			}
		}
	}
}

// IsReplyToBot reports whether evt is a swipe-reply quoting a message this bot sent.
func (c *Client) IsReplyToBot(evt *events.Message) bool {
	if c == nil || evt == nil || evt.Message == nil {
		return false
	}
	stanza := QuotedStanzaID(evt.Message)
	return stanza != "" && c.WasSentByBot(types.MessageID(stanza))
}

// WasSentByBot prevents infinite loops when testing in your own "Message Yourself" chat.
func (c *Client) WasSentByBot(id types.MessageID) bool {
	c.sentMu.Lock()
	defer c.sentMu.Unlock()
	_, ok := c.sentIDs[id]
	return ok
}

// ExtractText pulls plain text or media captions out of a whatsmeow Message proto.
func ExtractText(msg *waE2E.Message) string {
	if msg == nil {
		return ""
	}
	if s := msg.GetConversation(); s != "" {
		return s
	}
	if ext := msg.GetExtendedTextMessage(); ext != nil && ext.GetText() != "" {
		return ext.GetText()
	}
	if img := msg.GetImageMessage(); img != nil && img.GetCaption() != "" {
		return img.GetCaption()
	}
	if vid := msg.GetVideoMessage(); vid != nil && vid.GetCaption() != "" {
		return vid.GetCaption()
	}
	if doc := msg.GetDocumentMessage(); doc != nil && doc.GetCaption() != "" {
		return doc.GetCaption()
	}
	return ""
}
