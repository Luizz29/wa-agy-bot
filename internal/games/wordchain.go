package games

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
)

// WordChain implements a 2–8 player rotating-turn word chain ("Sambung Kata") game.
// Player 1 enters the opening word (or continues), Player 2 must enter a word starting
// with the last letter of the previous word, then Player 3, etc.
type WordChain struct {
	usedWords  map[string]bool
	lastWord   string
	lastLetter rune
	chainCount int
}

func NewWordChain() Game {
	return &WordChain{}
}

func (g *WordChain) ID() string   { return "wordchain" }
func (g *WordChain) Name() string { return "Word Chain (Sambung Kata)" }
func (g *WordChain) Description() string {
	return "2–8 players take turns chaining words by last letter"
}
func (g *WordChain) MinPlayers() int { return 2 }
func (g *WordChain) MaxPlayers() int { return 8 }

func (g *WordChain) Rules() string {
	return "Players take turns in order (*Player 1 → Player 2 → ...*). Enter a single word (at least 3 letters, A–Z only, no repeats) starting with the *last letter* of the previous word. Type *surrender* if you are stuck!"
}

func (g *WordChain) Start(players []Player) error {
	if len(players) < 2 {
		return errors.New("Word Chain requires at least 2 players")
	}
	g.usedWords = make(map[string]bool)
	g.lastWord = ""
	g.lastLetter = 0
	g.chainCount = 0
	return nil
}

func (g *WordChain) HandleMove(playerIdx int, players []Player, input string) (MoveResult, error) {
	word := strings.ToLower(strings.TrimSpace(input))
	if word == "surrender" || word == "giveup" || word == "pass" {
		return MoveResult{
			Summary:          fmt.Sprintf("🏳️ %s surrendered and is eliminated!", players[playerIdx].Label(playerIdx)),
			EliminateCurrent: true,
			WinnerIdx:        -1,
		}, nil
	}

	runes := []rune(word)
	if len(runes) < 3 {
		return MoveResult{}, errors.New("word must be at least *3 letters* long (or type *surrender*)")
	}
	for _, r := range runes {
		if !unicode.IsLetter(r) || r > 'z' {
			return MoveResult{}, errors.New("use single words with letters *A–Z* only (no spaces or numbers)")
		}
	}

	if g.lastLetter != 0 && runes[0] != g.lastLetter {
		return MoveResult{}, fmt.Errorf(
			"your word must start with the letter *%s* (last word was *%s*)",
			strings.ToUpper(string(g.lastLetter)),
			strings.ToUpper(g.lastWord),
		)
	}
	if g.usedWords[word] {
		return MoveResult{}, fmt.Errorf("*%s* has already been used in this match — try another word", strings.ToUpper(word))
	}

	g.usedWords[word] = true
	g.lastWord = word
	g.lastLetter = runes[len(runes)-1]
	g.chainCount++

	return MoveResult{
		Summary: fmt.Sprintf(
			"🔗 %s played *%s*! Next word must start with *%s*.",
			players[playerIdx].Label(playerIdx),
			strings.ToUpper(word),
			strings.ToUpper(string(g.lastLetter)),
		),
		WinnerIdx: -1,
	}, nil
}

func (g *WordChain) RenderBoard(players []Player, _ int) string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("📚 *Chain Length:* %d word(s)\n", g.chainCount))
	if g.lastWord == "" {
		b.WriteString("🎯 *Opening Turn:* Pick *any* valid word (3+ letters) to start the chain!\n")
	} else {
		b.WriteString(fmt.Sprintf(
			"🔤 *Last Word:* %s  →  Next starts with: *%s*\n",
			strings.ToUpper(g.lastWord),
			strings.ToUpper(string(g.lastLetter)),
		))
	}
	b.WriteString("\n👥 *Turn Order:*\n")
	for i, p := range players {
		status := "✅"
		if p.Eliminated {
			status = "💀 (Out)"
		}
		b.WriteString(fmt.Sprintf("  %s %s\n", status, p.Label(i)))
	}
	return strings.TrimRight(b.String(), "\n")
}
