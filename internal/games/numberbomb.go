package games

import (
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"strconv"
	"strings"
)

// NumberBomb implements a 2–8 player turn-based survival game.
// A secret bomb is hidden in (low..high). Each player narrows the range on their turn;
// picking the exact bomb eliminates that player!
type NumberBomb struct {
	low     int
	high    int
	bomb    int
	randFn  func(min, max int) int // injectable for deterministic tests
	roundNo int
}

func NewNumberBomb() Game {
	return &NumberBomb{
		randFn: cryptoRandRange,
	}
}

func (g *NumberBomb) ID() string   { return "bomb" }
func (g *NumberBomb) Name() string { return "Number Bomb (Tebak Bom)" }
func (g *NumberBomb) Description() string {
	return "2–8 players take turns picking numbers without hitting the secret bomb"
}
func (g *NumberBomb) MinPlayers() int { return 2 }
func (g *NumberBomb) MaxPlayers() int { return 8 }

func (g *NumberBomb) Rules() string {
	return "A secret 💣 bomb is hidden between *1* and *100*. Players take turns (*Player 1 → Player 2 → ...*) choosing a number inside the open range to narrow it down. Hit the bomb and you're eliminated — last survivor wins!"
}

func (g *NumberBomb) Start(players []Player) error {
	if len(players) < 2 {
		return errors.New("Number Bomb requires at least 2 players")
	}
	if g.randFn == nil {
		g.randFn = cryptoRandRange
	}
	g.roundNo = 1
	g.resetRound()
	return nil
}

func (g *NumberBomb) resetRound() {
	g.low = 0
	g.high = 101
	g.bomb = g.randFn(1, 100)
}

func (g *NumberBomb) HandleMove(playerIdx int, players []Player, input string) (MoveResult, error) {
	guess, err := strconv.Atoi(strings.TrimSpace(input))
	minAllowed := g.low + 1
	maxAllowed := g.high - 1
	if err != nil || guess < minAllowed || guess > maxAllowed {
		return MoveResult{}, fmt.Errorf("pick a number strictly between *%d* and *%d*", minAllowed, maxAllowed)
	}

	if guess == g.bomb {
		explodedBomb := g.bomb
		// Reset range in case 3+ players remain and match continues to next round.
		g.roundNo++
		g.resetRound()
		return MoveResult{
			Summary: fmt.Sprintf(
				"💥 *BOOM!* %s picked *%d* and hit the secret bomb!",
				players[playerIdx].Label(playerIdx),
				explodedBomb,
			),
			EliminateCurrent: true,
			WinnerIdx:        -1,
		}, nil
	}

	if guess < g.bomb {
		g.low = guess
	} else {
		g.high = guess
	}

	// If only the bomb remains (e.g. low=41, high=43 -> only 42 left), next player is trapped, which makes it exciting!
	return MoveResult{
		Summary: fmt.Sprintf(
			"😮‍💨 Safe! %s picked *%d*. Open range is now *%d – %d*.",
			players[playerIdx].Label(playerIdx),
			guess,
			g.low+1,
			g.high-1,
		),
		WinnerIdx: -1,
	}, nil
}

func (g *NumberBomb) RenderBoard(players []Player, _ int) string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("💣 *Round %d* — Safe Pick Range: *%d – %d*\n\n", g.roundNo, g.low+1, g.high-1))
	b.WriteString("👥 *Players:*\n")
	for i, p := range players {
		status := "🟢"
		if p.Eliminated {
			status = "💥 (Eliminated)"
		}
		b.WriteString(fmt.Sprintf("  %s %s\n", status, p.Label(i)))
	}
	return strings.TrimRight(b.String(), "\n")
}

func cryptoRandRange(min, max int) int {
	if max <= min {
		return min
	}
	span := big.NewInt(int64(max - min + 1))
	n, err := rand.Int(rand.Reader, span)
	if err != nil {
		return (min + max) / 2
	}
	return min + int(n.Int64())
}
