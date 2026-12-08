package features

import (
	"testing"

	"go.mau.fi/whatsmeow/types"

	"wa-agy-bot/internal/bot"
)

func TestFilterRouletteParticipantsByNativeMentions(t *testing.T) {
	phone := types.NewJID("628000000002", types.DefaultUserServer)
	lid := types.NewJID("1234567890", types.HiddenUserServer)
	other := types.NewJID("628000000003", types.DefaultUserServer)
	participants := []types.GroupParticipant{
		{JID: lid, PhoneNumber: phone, LID: lid},
		{JID: other, PhoneNumber: other},
	}
	got := filterRouletteParticipantsByMention(participants, []string{phone.String()})
	if len(got) != 1 || got[0].JID != lid {
		t.Fatalf("filtered participants=%v, want LID participant %s", got, lid)
	}
}

func TestRouletteCommandIsRegistered(t *testing.T) {
	router := bot.NewRouter(nil, nil, nil, nil)
	registerRouletteCommand(router, "!")
	commands := router.AllCommands()
	if len(commands) != 1 || commands[0].Name != "roulete" {
		t.Fatalf("registered commands = %#v", commands)
	}
	if commands[0].Usage != "!roulete <kata/kriteria> [@anggota ...]" {
		t.Fatalf("usage = %q", commands[0].Usage)
	}
}

func TestPickRouletteParticipantChoosesFromGroupWithoutBot(t *testing.T) {
	bot := types.NewJID("628000000001", types.DefaultUserServer)
	first := types.NewJID("628000000002", types.DefaultUserServer)
	second := types.NewJID("628000000003", types.DefaultUserServer)
	participants := []types.GroupParticipant{
		{JID: bot},
		{JID: first},
		{JID: second},
	}
	winner, ok := pickRouletteParticipant(participants, bot, func(n int) int { return n - 1 })
	if !ok {
		t.Fatal("expected a group member to be selected")
	}
	if winner.JID.ToNonAD() != second {
		t.Fatalf("winner=%s, want %s", winner.JID, second)
	}
}

func TestPickRouletteParticipantDeduplicatesAndHandlesNoCandidates(t *testing.T) {
	bot := types.NewJID("628000000001", types.DefaultUserServer)
	member := types.NewJID("628000000002", types.DefaultUserServer)
	participants := []types.GroupParticipant{{JID: bot}, {JID: member}, {JID: member}}
	winner, ok := pickRouletteParticipant(participants, bot, func(int) int { return 1 })
	if !ok || winner.JID.ToNonAD() != member {
		t.Fatalf("winner=%v ok=%v", winner.JID, ok)
	}
	if _, ok := pickRouletteParticipant([]types.GroupParticipant{{JID: bot}}, bot, nil); ok {
		t.Fatal("bot must not be selected as a roulette target")
	}
}

func TestRouletteKeywordStripsQuotedKeywordsAndMentionTokens(t *testing.T) {
	cases := map[string]string{
		`  "hama paling"  `: "hama paling",
		`hama @69277956702277 @252123371536407 @103311193681953 @Cueng`: "hama",
		`"hama paling" @Edi Torokss @Cueng`:                             "hama paling",
	}
	for input, want := range cases {
		if got := normalizeRouletteKeyword(input); got != want {
			t.Errorf("normalizeRouletteKeyword(%q) = %q, want %q", input, got, want)
		}
	}
}
