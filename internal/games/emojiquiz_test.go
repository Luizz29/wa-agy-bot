package games

import (
	"strings"
	"testing"
)

func TestNormalizeAnswer(t *testing.T) {
	cases := map[string]string{
		"Nasi Goreng!": "nasigoreng",
		"Spider-Man":   "spiderman",
		"  TITANIC  ":  "titanic",
		"Ulang-Tahun":  "ulangtahun",
	}
	for in, want := range cases {
		if got := normalizeAnswer(in); got != want {
			t.Fatalf("normalizeAnswer(%q) = %q, want %q", in, got, want)
		}
	}
}

func newStartedEmojiQuiz(t *testing.T, puzzles []emojiPuzzle) (*EmojiQuiz, []Player) {
	t.Helper()
	players := []Player{
		{ID: "a@s.whatsapp.net", Name: "Alice", ChatID: "g@g.us"},
		{ID: "b@s.whatsapp.net", Name: "Bob", ChatID: "g@g.us"},
	}
	g := &EmojiQuiz{}
	if err := g.Start(players); err != nil {
		t.Fatalf("Start: %v", err)
	}
	g.puzzles = puzzles
	g.totalRounds = len(puzzles)
	g.currentQ = 0
	g.wrongOnCurrent = 0
	g.scores = make([]int, len(players))
	return g, players
}

var titanicPuzzle = emojiPuzzle{emojis: "🚢 🧊 💔", answer: "TITANIC", aliases: []string{"titanic"}, category: "Film", clue: "Kapal besar tenggelam + kisah cinta"}
var nasiPuzzle = emojiPuzzle{emojis: "🍚 🍳 🔥", answer: "NASI GORENG", aliases: []string{"nasigoreng", "nasgor"}, category: "Makanan", clue: "Sarapan sejuta umat"}

func TestEmojiQuizCorrectAnswerScoresAndFinishesRound(t *testing.T) {
	g, players := newStartedEmojiQuiz(t, []emojiPuzzle{titanicPuzzle})
	res, err := g.HandleMove(0, players, "titanic")
	if err != nil {
		t.Fatalf("correct answer rejected: %v", err)
	}
	if !res.Finished || res.WinnerIdx != 0 {
		t.Fatalf("last puzzle solved must finish with winner 0 (res=%+v)", res)
	}
	if g.scores[0] != 10 {
		t.Fatalf("correct answer must score 10, got %d", g.scores[0])
	}
	if !strings.Contains(res.CustomOutcome, "Alice") || !strings.Contains(res.CustomOutcome, "10") {
		t.Fatalf("final scoreboard missing: %s", res.CustomOutcome)
	}
}

func TestEmojiQuizAliasAccepted(t *testing.T) {
	g, players := newStartedEmojiQuiz(t, []emojiPuzzle{nasiPuzzle})
	res, err := g.HandleMove(1, players, "nasgor")
	if err != nil || !res.Finished || res.WinnerIdx != 1 {
		t.Fatalf("alias 'nasgor' must win for Bob (res=%+v err=%v)", res, err)
	}
}

func TestEmojiQuizWrongAnswerKeepsPuzzleAndRevealsClue(t *testing.T) {
	g, players := newStartedEmojiQuiz(t, []emojiPuzzle{titanicPuzzle, nasiPuzzle})
	res, err := g.HandleMove(0, players, "avatar")
	if err != nil {
		t.Fatalf("wrong answer must be accepted as a miss: %v", err)
	}
	if res.Finished || g.currentQ != 0 {
		t.Fatal("wrong answer must keep the same puzzle")
	}
	res, err = g.HandleMove(1, players, "up")
	if err != nil {
		t.Fatalf("second miss: %v", err)
	}
	board := g.RenderBoard(players, 0)
	if !strings.Contains(board, titanicPuzzle.clue) {
		t.Fatalf("clue must be revealed after 2 misses:\n%s", board)
	}
	if !strings.Contains(board, "1/2") {
		t.Fatalf("progress indicator missing:\n%s", board)
	}
}

func TestEmojiQuizPassSkipsWithoutPoints(t *testing.T) {
	g, players := newStartedEmojiQuiz(t, []emojiPuzzle{titanicPuzzle, nasiPuzzle})
	res, err := g.HandleMove(0, players, "pass")
	if err != nil {
		t.Fatalf("pass must be valid: %v", err)
	}
	if g.scores[0] != 0 || g.currentQ != 1 {
		t.Fatalf("pass must skip to next puzzle with no points (q=%d scores=%v)", g.currentQ, g.scores)
	}
	if !strings.Contains(res.Summary, "TITANIC") {
		t.Fatalf("pass must reveal the skipped answer: %s", res.Summary)
	}
}

func TestEmojiQuizTieIsDraw(t *testing.T) {
	g, players := newStartedEmojiQuiz(t, []emojiPuzzle{titanicPuzzle, nasiPuzzle})
	if _, err := g.HandleMove(0, players, "titanic"); err != nil {
		t.Fatal(err)
	}
	res, err := g.HandleMove(1, players, "nasi goreng")
	if err != nil {
		t.Fatal(err)
	}
	if !res.Finished || res.WinnerIdx != -1 {
		t.Fatalf("equal scores must end in a draw (res=%+v)", res)
	}
	if !strings.Contains(strings.ToLower(res.CustomOutcome), "seri") {
		t.Fatalf("draw banner must say seri: %s", res.CustomOutcome)
	}
}

func TestEmojiQuizRegisteredNeedsTwoPlayers(t *testing.T) {
	mgr := NewManager("!")
	p1 := Player{ID: "a@s.whatsapp.net", Name: "A", ChatID: "a@s.whatsapp.net"}
	if _, err := mgr.CreateRoom("emojiquiz", p1, false); err != nil {
		t.Fatalf("emojiquiz must be registered: %v", err)
	}
	if _, err := mgr.StartRoom(p1.ID); err == nil {
		t.Fatal("emojiquiz must refuse solo start")
	}
}
