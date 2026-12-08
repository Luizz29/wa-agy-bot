package games

import (
	"strings"
	"testing"
)

func newStartedMastermind(t *testing.T) (*Mastermind, []Player) {
	t.Helper()
	players := []Player{
		{ID: "alice@s.whatsapp.net", Name: "Alice", ChatID: "alice@s.whatsapp.net"},
		{ID: "bob@s.whatsapp.net", Name: "Bob", ChatID: "bob@s.whatsapp.net"},
	}
	g := &Mastermind{}
	if err := g.Start(players); err != nil {
		t.Fatalf("Start: %v", err)
	}
	g.secrets = [2]string{"1234", "5678"}
	return g, players
}

func TestMastermindSecretsAreFourUniqueDigits(t *testing.T) {
	g := &Mastermind{}
	players := []Player{{ID: "a"}, {ID: "b"}}
	if err := g.Start(players); err != nil {
		t.Fatalf("Start: %v", err)
	}
	for _, s := range g.secrets {
		if len(s) != 4 {
			t.Fatalf("secret must be 4 digits, got %q", s)
		}
		seen := map[rune]bool{}
		for _, r := range s {
			if r < '0' || r > '9' || seen[r] {
				t.Fatalf("secret must be unique digits 0-9, got %q", s)
			}
			seen[r] = true
		}
	}
}

func TestMastermindSecretDMsOnlyRevealOwnNumber(t *testing.T) {
	g, players := newStartedMastermind(t)
	msgs := g.SecretStartMessages(players)
	if len(msgs) != 2 {
		t.Fatalf("expected 2 secret DMs, got %d", len(msgs))
	}
	if msgs[0].ChatID != players[0].ID || !strings.Contains(msgs[0].Text, "1234") || strings.Contains(msgs[0].Text, "5678") {
		t.Fatalf("DM 1 must reveal only Alice's secret: %+v", msgs[0])
	}
	if msgs[1].ChatID != players[1].ID || !strings.Contains(msgs[1].Text, "5678") || strings.Contains(msgs[1].Text, "1234") {
		t.Fatalf("DM 2 must reveal only Bob's secret: %+v", msgs[1])
	}
}

func TestMastermindBullsAndCowsFeedback(t *testing.T) {
	g, players := newStartedMastermind(t)
	// Alice guesses 1256 vs Bob's 5678: 0 bulls, 2 cows (5 and 6 misplaced).
	res, err := g.HandleMove(0, players, "1256")
	if err != nil {
		t.Fatalf("valid guess rejected: %v", err)
	}
	if res.Finished {
		t.Fatal("non-exact guess must not finish")
	}
	if !strings.Contains(res.Summary, "🟨🟨⬛⬛") {
		t.Fatalf("summary must show emoji feedback, got: %s", res.Summary)
	}
	board := g.RenderBoard(players, 1)
	if !strings.Contains(board, "1256") || !strings.Contains(board, "🟨🟨⬛⬛") {
		t.Fatalf("board must record the guess + feedback:\n%s", board)
	}
}

func TestMastermindExactGuessWins(t *testing.T) {
	g, players := newStartedMastermind(t)
	res, err := g.HandleMove(0, players, "5678")
	if err != nil || !res.Finished || res.WinnerIdx != 0 {
		t.Fatalf("exact guess must win for player 0 (res=%+v err=%v)", res, err)
	}
}

func TestMastermindInvalidGuesses(t *testing.T) {
	g, players := newStartedMastermind(t)
	for _, bad := range []string{"", "123", "12345", "1123", "abcd", "12 4"} {
		if _, err := g.HandleMove(0, players, bad); err == nil {
			t.Fatalf("invalid guess %q must be rejected", bad)
		}
	}
	// Guessing your OWN secret is rejected without consuming the turn.
	if _, err := g.HandleMove(0, players, "1234"); err == nil {
		t.Fatal("guessing own secret must be rejected")
	}
}

func TestMastermindRequiresExactlyTwoPlayers(t *testing.T) {
	mgr := NewManager("!")
	p1 := Player{ID: "a@s.whatsapp.net", Name: "A", ChatID: "a@s.whatsapp.net"}
	if _, err := mgr.CreateRoom("mastermind", p1, false); err != nil {
		t.Fatalf("mastermind must be registered: %v", err)
	}
	if _, err := mgr.StartRoom(p1.ID); err == nil {
		t.Fatal("mastermind must refuse solo start")
	}
}
