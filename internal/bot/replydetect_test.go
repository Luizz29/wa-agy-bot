package bot

import (
	"testing"
	"time"

	waE2E "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

func TestQuotedStanzaIDFromReply(t *testing.T) {
	msg := &waE2E.Message{
		ExtendedTextMessage: &waE2E.ExtendedTextMessage{
			Text: proto.String("halo bot"),
			ContextInfo: &waE2E.ContextInfo{
				StanzaID: proto.String("BOTMSG123"),
			},
		},
	}
	if got := QuotedStanzaID(msg); got != "BOTMSG123" {
		t.Fatalf("quoted stanza ID = %q, want BOTMSG123", got)
	}
	if got := QuotedStanzaID(nil); got != "" {
		t.Fatalf("nil message must yield empty stanza ID, got %q", got)
	}
	if got := QuotedStanzaID(&waE2E.Message{Conversation: proto.String("plain")}); got != "" {
		t.Fatalf("non-reply message must yield empty stanza ID, got %q", got)
	}
}

func TestIsReplyToBot(t *testing.T) {
	c := &Client{sentIDs: map[types.MessageID]time.Time{"BOTMSG123": time.Now()}}
	replyToBot := &events.Message{Message: &waE2E.Message{
		ExtendedTextMessage: &waE2E.ExtendedTextMessage{
			Text:        proto.String("makasih"),
			ContextInfo: &waE2E.ContextInfo{StanzaID: proto.String("BOTMSG123")},
		},
	}}
	if !c.IsReplyToBot(replyToBot) {
		t.Fatal("reply quoting a bot-sent message must be detected")
	}
	replyToOther := &events.Message{Message: &waE2E.Message{
		ExtendedTextMessage: &waE2E.ExtendedTextMessage{
			Text:        proto.String("oi"),
			ContextInfo: &waE2E.ContextInfo{StanzaID: proto.String("USERMSG999")},
		},
	}}
	if c.IsReplyToBot(replyToOther) {
		t.Fatal("reply quoting another user's message must not count as bot-directed")
	}
	if c.IsReplyToBot(nil) {
		t.Fatal("nil event must be safe")
	}
	var nilClient *Client
	if nilClient.IsReplyToBot(replyToBot) {
		t.Fatal("nil client must be safe")
	}
}
