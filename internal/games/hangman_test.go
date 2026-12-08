package games

import (
	"strings"
	"testing"
)

func newStartedHangman(t *testing.T, word, hint string) *Hangman {
	t.Helper()
	g := &Hangman{}
	if err := g.Start([]Player{{ID: "p1", Name: "Alice"}}); err != nil {
		t.Fatalf("Start: %v", err)
	}
	g.word = word
	g.hint = hint
	g.guessed = make(map[rune]bool)
	g.wrong = 0
	return g
}

func TestHangmanLetterGuessRevealsAndMissCostsLife(t *testing.T) {
	g := newStartedHangman(t, "KUCING", "Hewan")
	players := []Player{{ID: "p1", Name: "Alice"}}

	res, err := g.HandleMove(0, players, "k")
	if err != nil {
		t.Fatalf("correct letter must be accepted: %v", err)
	}
	if res.Finished {
		t.Fatal("one correct letter must not finish the game")
	}
	board := g.RenderBoard(players, 0)
	if !strings.Contains(board, "K") {
		t.Fatalf("revealed letter K must appear on board:\n%s", board)
	}

	res, err = g.HandleMove(0, players, "z")
	if err != nil {
		t.Fatalf("wrong letter must be accepted as a miss: %v", err)
	}
	if g.wrong != 1 {
		t.Fatalf("wrong guess must cost 1 life, got %d", g.wrong)
	}
	if !strings.Contains(g.RenderBoard(players, 0), "🖤") {
		t.Fatal("lost life must show as 🖤 on the board")
	}
}

func TestHangmanDuplicateLetterRejected(t *testing.T) {
	g := newStartedHangman(t, "KUCING", "Hewan")
	players := []Player{{ID: "p1"}}
	if _, err := g.HandleMove(0, players, "k"); err != nil {
		t.Fatalf("first k: %v", err)
	}
	if _, err := g.HandleMove(0, players, "K"); err == nil {
		t.Fatal("duplicate letter must be rejected (player keeps turn)")
	}
}

func TestHangmanWinByCompletingLetters(t *testing.T) {
	g := newStartedHangman(t, "KUCING", "Hewan")
	players := []Player{{ID: "p1", Name: "Alice"}}
	var res MoveResult
	var err error
	for _, l := range "KUCING" {
		res, err = g.HandleMove(0, players, string(l))
		if err != nil {
			t.Fatalf("letter %c: %v", l, err)
		}
	}
	if !res.Finished {
		t.Fatal("completing the word must finish the game")
	}
	if !strings.Contains(res.CustomOutcome, "MENANG") || !strings.Contains(res.CustomOutcome, "KUCING") {
		t.Fatalf("win banner must celebrate and reveal the word, got: %s", res.CustomOutcome)
	}
}

func TestHangmanWholeWordGuess(t *testing.T) {
	g := newStartedHangman(t, "KUCING", "Hewan")
	players := []Player{{ID: "p1"}}
	res, err := g.HandleMove(0, players, "kucing")
	if err != nil || !res.Finished {
		t.Fatalf("correct whole-word guess must win instantly (res=%+v err=%v)", res, err)
	}

	g2 := newStartedHangman(t, "KUCING", "Hewan")
	res2, err := g2.HandleMove(0, players, "ANJING")
	if err != nil {
		t.Fatalf("wrong whole-word guess is a valid miss: %v", err)
	}
	if res2.Finished || g2.wrong != 1 {
		t.Fatalf("wrong word guess must cost exactly 1 life, got wrong=%d finished=%v", g2.wrong, res2.Finished)
	}
}

func TestHangmanLoseAfterSixMisses(t *testing.T) {
	g := newStartedHangman(t, "KUCING", "Hewan")
	players := []Player{{ID: "p1"}}
	var res MoveResult
	for _, l := range "ABDEFH" { // none in KUCING
		var err error
		res, err = g.HandleMove(0, players, string(l))
		if err != nil {
			t.Fatalf("miss %c: %v", l, err)
		}
	}
	if !res.Finished {
		t.Fatal("6 misses must end the game")
	}
	if !strings.Contains(res.CustomOutcome, "KUCING") {
		t.Fatalf("loss banner must reveal the word, got: %s", res.CustomOutcome)
	}
}

func TestHangmanInvalidInputRejected(t *testing.T) {
	g := newStartedHangman(t, "KUCING", "Hewan")
	players := []Player{{ID: "p1"}}
	for _, bad := range []string{"", "1", "!", "kucing banar"} {
		if _, err := g.HandleMove(0, players, bad); err == nil {
			t.Fatalf("invalid input %q must be rejected", bad)
		}
	}
}

func TestHangmanRegisteredAndSoloStart(t *testing.T) {
	mgr := NewManager("!")
	p1 := Player{ID: "solo@s.whatsapp.net", Name: "Solo", ChatID: "solo@s.whatsapp.net"}
	if _, err := mgr.CreateRoom("hangman", p1, false); err != nil {
		t.Fatalf("hangman must be registered: %v", err)
	}
	msgs, err := mgr.StartRoom(p1.ID)
	if err != nil {
		t.Fatalf("hangman must allow solo start: %v", err)
	}
	if len(msgs) == 0 || !strings.Contains(msgs[0].Text, "Petunjuk") {
		t.Fatal("start broadcast must include the hint board")
	}
}
