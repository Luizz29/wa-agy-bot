package games

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

type wordPair struct {
	Category   string
	Civilian   string
	Undercover string
}

var undercoverPairs = []wordPair{
	{Category: "Food", Civilian: "Nasi Goreng", Undercover: "Mie Goreng"},
	{Category: "Drinks", Civilian: "Kopi Susu", Undercover: "Matcha Latte"},
	{Category: "Destination", Civilian: "Bali", Undercover: "Lombok"},
	{Category: "Tech", Civilian: "GitHub", Undercover: "GitLab"},
	{Category: "Apps", Civilian: "Netflix", Undercover: "YouTube"},
	{Category: "Transport", Civilian: "Gojek", Undercover: "Grab"},
	{Category: "Noodles", Civilian: "Indomie", Undercover: "Mie Sedaap"},
	{Category: "Pets", Civilian: "Kucing", Undercover: "Anjing"},
	{Category: "Dessert", Civilian: "Es Krim", Undercover: "Gelato"},
	{Category: "Sports", Civilian: "Badminton", Undercover: "Tenis"},
}

type undercoverPhase int

const (
	phaseClues undercoverPhase = iota
	phaseVoting
)

// Undercover implements a 3–8 player social deduction party game!
// Each player privately receives a secret word via WhatsApp DM:
// - Civilians receive the same word (e.g., "Nasi Goreng")
// - 1 Undercover player receives a closely related word (e.g., "Mie Goreng")
// Players take turns giving 1 clue, then take turns voting who the Undercover is!
type Undercover struct {
	pair          wordPair
	undercoverIdx int
	phase         undercoverPhase
	clues         []string
	votes         []int // votes[voterIdx] = targetPlayerIdx
	cluesGiven    int
	votesCast     int
	randFn        func(min, max int) int
}

func NewUndercover() Game {
	return &Undercover{
		randFn: cryptoRandRange,
	}
}

func (g *Undercover) ID() string   { return "undercover" }
func (g *Undercover) Name() string { return "Undercover (Secret Word Party)" }
func (g *Undercover) Description() string {
	return "3–8 players get secret words via private DM, give clues in turn, and vote out the Undercover!"
}
func (g *Undercover) MinPlayers() int { return 3 }
func (g *Undercover) MaxPlayers() int { return 8 }

func (g *Undercover) Rules() string {
	return "Check your *private DM* when the game starts for your secret word! One player has a slightly different word (*Undercover*). Round 1: each player gives a short clue (`!move <clue>`). Round 2: each player votes (`1`–`N`) who the Undercover is!"
}

func (g *Undercover) Start(players []Player) error {
	if len(players) < 3 {
		return errors.New("Undercover requires at least 3 players")
	}
	if g.randFn == nil {
		g.randFn = cryptoRandRange
	}
	pairIdx := g.randFn(0, len(undercoverPairs)-1)
	g.pair = undercoverPairs[pairIdx]
	g.undercoverIdx = g.randFn(0, len(players)-1)
	g.phase = phaseClues
	g.clues = make([]string, len(players))
	g.votes = make([]int, len(players))
	for i := range g.votes {
		g.votes[i] = -1
	}
	g.cluesGiven = 0
	g.votesCast = 0
	return nil
}

// SecretStartMessages privately DMs every participant their secret word at the start of the game!
func (g *Undercover) SecretStartMessages(roomCode string, players []Player) []OutboundMessage {
	msgs := make([]OutboundMessage, 0, len(players))
	for i, p := range players {
		word := g.pair.Civilian
		if i == g.undercoverIdx {
			word = g.pair.Undercover
		}
		dmText := fmt.Sprintf(
			"🕵️ *Undercover Secret Briefing* (Room *%s*)\n\n"+
				"📂 *Category:* %s\n"+
				"🔑 *Your Secret Word:* *%s*\n\n"+
				"_Shh! Nobody knows if they are Civilian or Undercover. Describe your word subtly on your turn without saying it directly!_",
			roomCode,
			g.pair.Category,
			word,
		)
		msgs = append(msgs, OutboundMessage{
			ChatID: p.ID,
			Text:   dmText,
		})
	}
	return msgs
}

func (g *Undercover) HandleMove(playerIdx int, players []Player, input string) (MoveResult, error) {
	trimmed := strings.TrimSpace(input)
	if g.phase == phaseClues {
		if len(trimmed) < 2 || len(trimmed) > 60 {
			return MoveResult{}, errors.New("enter a short clue (2–60 characters) using `!move <your clue>`")
		}
		myWord := g.pair.Civilian
		if playerIdx == g.undercoverIdx {
			myWord = g.pair.Undercover
		}
		if strings.Contains(strings.ToLower(trimmed), strings.ToLower(myWord)) {
			return MoveResult{}, errors.New("🚫 don't say your exact secret word in your clue! Describe it indirectly")
		}

		g.clues[playerIdx] = trimmed
		g.cluesGiven++

		summary := fmt.Sprintf("💬 %s gave clue: _\"%s\"_", players[playerIdx].Label(playerIdx), trimmed)
		if g.cluesGiven >= len(players) {
			g.phase = phaseVoting
			summary += "\n\n🗳️ *All clues are in! Voting Round begins!* Send the player number (`1`–`" + strconv.Itoa(len(players)) + "`) you suspect is the Undercover!"
		}
		return MoveResult{
			Summary:   summary,
			WinnerIdx: -1,
		}, nil
	}

	// Phase 2: Voting
	choice, err := strconv.Atoi(trimmed)
	if err != nil || choice < 1 || choice > len(players) {
		return MoveResult{}, fmt.Errorf("vote by entering a player number between *1* and *%d*", len(players))
	}
	targetIdx := choice - 1
	if targetIdx == playerIdx {
		return MoveResult{}, errors.New("you cannot vote for yourself — pick another player number")
	}

	g.votes[playerIdx] = targetIdx
	g.votesCast++

	summary := fmt.Sprintf("🗳️ %s cast their vote!", players[playerIdx].Label(playerIdx))
	if g.votesCast < len(players) {
		return MoveResult{
			Summary:   summary,
			WinnerIdx: -1,
		}, nil
	}

	// Tally votes!
	tally := make([]int, len(players))
	for _, target := range g.votes {
		if target >= 0 && target < len(players) {
			tally[target]++
		}
	}

	maxVotes := 0
	topTargets := []int{}
	for idx, c := range tally {
		if c > maxVotes {
			maxVotes = c
			topTargets = []int{idx}
		} else if c == maxVotes && c > 0 {
			topTargets = append(topTargets, idx)
		}
	}

	caught := len(topTargets) == 1 && topTargets[0] == g.undercoverIdx
	undercoverPlayer := players[g.undercoverIdx].Label(g.undercoverIdx)

	var reveal strings.Builder
	reveal.WriteString(fmt.Sprintf(
		"🎭 *Grand Reveal!*\n"+
			"• *Civilian Word:* %s\n"+
			"• *Undercover Word:* %s\n"+
			"• *The Undercover Was:* 🕵️ *%s*\n\n"+
			"📊 *Vote Tally:*\n",
		g.pair.Civilian,
		g.pair.Undercover,
		undercoverPlayer,
	))
	for i, p := range players {
		reveal.WriteString(fmt.Sprintf("  • %s — *%d* vote(s)\n", p.Label(i), tally[i]))
	}
	reveal.WriteString("\n")
	if caught {
		reveal.WriteString("🏆 *CIVILIANS WIN!* You successfully unmasked the Undercover! 🎉")
	} else {
		reveal.WriteString(fmt.Sprintf("🏆 *UNDERCOVER WINS!* 🕵️ *%s* fooled the group and escaped! 🎉", undercoverPlayer))
	}

	return MoveResult{
		Summary:       summary,
		Finished:      true,
		WinnerIdx:     -1,
		CustomOutcome: reveal.String(),
	}, nil
}

func (g *Undercover) RenderBoard(players []Player, _ int) string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("📂 *Category:* %s  |  📩 _Check your private DM for your secret word!_\n\n", g.pair.Category))
	if g.phase == phaseClues {
		b.WriteString("🗣️ *Phase 1: Clue Round* (use `!move <short clue>`)\n")
	} else {
		b.WriteString(fmt.Sprintf("🗳️ *Phase 2: Voting Round* (send `1`–`%d` to vote out the Undercover!)\n", len(players)))
	}

	for i, p := range players {
		clueText := "_(waiting...)_"
		if g.clues[i] != "" {
			clueText = fmt.Sprintf("\"%s\"", g.clues[i])
		}
		votedMark := ""
		if g.phase == phaseVoting && g.votes[i] >= 0 {
			votedMark = " ✅ (voted)"
		}
		b.WriteString(fmt.Sprintf("  *%d.* %s: %s%s\n", i+1, p.Label(i), clueText, votedMark))
	}
	return strings.TrimRight(b.String(), "\n")
}
