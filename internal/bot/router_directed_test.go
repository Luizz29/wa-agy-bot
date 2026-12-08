package bot

import (
	"testing"
	"time"

	waE2E "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"

	"wa-agy-bot/internal/games"
)

func directedTestRouter(t *testing.T) *Router {
	t.Helper()
	return &Router{
		client:  &Client{sentIDs: map[types.MessageID]time.Time{"BOTMSG123": time.Now()}},
		gameMgr: games.NewManager("!"),
	}
}

func groupChatEvent(text string) *events.Message {
	return &events.Message{
		Info:    types.MessageInfo{MessageSource: types.MessageSource{IsGroup: true}},
		Message: &waE2E.Message{Conversation: proto.String(text)},
	}
}

func TestBotDirectedGroupCommand(t *testing.T) {
	r := directedTestRouter(t)
	ic := &IncomingContext{Command: "ping", SenderJID: types.NewJID("userA", types.DefaultUserServer)}
	if !r.botDirected(ic, groupChatEvent("!ping")) {
		t.Fatal("a prefix command in a group must be bot-directed")
	}
}

func TestBotDirectedPlainGroupChatterIsNotDirected(t *testing.T) {
	r := directedTestRouter(t)
	ic := &IncomingContext{SenderJID: types.NewJID("userA", types.DefaultUserServer)}
	if r.botDirected(ic, groupChatEvent("wkwk lucu banget")) {
		t.Fatal("plain group chatter must not be bot-directed")
	}
}

func TestBotDirectedReplyToBotMessage(t *testing.T) {
	r := directedTestRouter(t)
	ic := &IncomingContext{SenderJID: types.NewJID("userA", types.DefaultUserServer)}
	evt := groupChatEvent("makasih bot")
	evt.Message = &waE2E.Message{
		ExtendedTextMessage: &waE2E.ExtendedTextMessage{
			Text:        proto.String("makasih bot"),
			ContextInfo: &waE2E.ContextInfo{StanzaID: proto.String("BOTMSG123")},
		},
	}
	if !r.botDirected(ic, evt) {
		t.Fatal("a group reply quoting a bot message must be bot-directed")
	}
	evt.Message.ExtendedTextMessage.ContextInfo.StanzaID = proto.String("USERMSG999")
	if r.botDirected(ic, evt) {
		t.Fatal("a group reply quoting another user must not be bot-directed")
	}
}

func TestBotDirectedPrivateChat(t *testing.T) {
	r := directedTestRouter(t)
	ic := &IncomingContext{SenderJID: types.NewJID("userA", types.DefaultUserServer)}
	evt := groupChatEvent("halo")
	evt.Info.IsGroup = false
	if !r.botDirected(ic, evt) {
		t.Fatal("private chat messages must be bot-directed (auto-reply domain)")
	}
}

func TestBotDirectedActiveGamePlayer(t *testing.T) {
	r := directedTestRouter(t)
	jid := types.NewJID("playerA", types.DefaultUserServer)
	groupJID := types.NewJID("group1", types.GroupServer)
	if _, err := r.gameMgr.CreateRoom("ttt", games.Player{ID: jid.String(), Name: "P", ChatID: groupJID.String()}, true); err != nil {
		t.Fatalf("CreateRoom setup failed: %v", err)
	}
	ic := &IncomingContext{SenderJID: jid}
	if !r.botDirected(ic, groupChatEvent("x")) {
		t.Fatal("plain group text from an active game player is game input and must be bot-directed")
	}
	other := &IncomingContext{SenderJID: types.NewJID("bystander", types.DefaultUserServer)}
	if r.botDirected(other, groupChatEvent("x")) {
		t.Fatal("a bystander's chatter must not be bot-directed just because a game is running")
	}
}
