package games

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

const (
	c4Rows = 6
	c4Cols = 7
)

var c4Discs = [2]string{"🔴", "🟡"}

// ConnectFour implements a 2-player 6x7 Connect Four game.
type ConnectFour struct {
	grid  [c4Rows][c4Cols]int // 0 = empty, 1 = Player 1 (🔴), 2 = Player 2 (🟡)
	moves int
}

func NewConnectFour() Game {
	return &ConnectFour{}
}

func (g *ConnectFour) ID() string          { return "c4" }
func (g *ConnectFour) Name() string        { return "Connect Four" }
func (g *ConnectFour) Description() string { return "Drop discs into a 6x7 grid (🔴 vs 🟡)" }
func (g *ConnectFour) MinPlayers() int     { return 2 }
func (g *ConnectFour) MaxPlayers() int     { return 2 }

func (g *ConnectFour) Rules() string {
	return "Send a column number *1–7* on your turn to drop your disc (Player 1 = 🔴, Player 2 = 🟡). Connect 4 horizontally, vertically, or diagonally to win!"
}

func (g *ConnectFour) Start(players []Player) error {
	if len(players) != 2 {
		return errors.New("Connect Four requires exactly 2 players")
	}
	g.grid = [c4Rows][c4Cols]int{}
	g.moves = 0
	return nil
}

func (g *ConnectFour) HandleMove(playerIdx int, players []Player, input string) (MoveResult, error) {
	col, err := strconv.Atoi(strings.TrimSpace(input))
	if err != nil || col < 1 || col > c4Cols {
		return MoveResult{}, errors.New("enter a valid column number from *1* to *7*")
	}
	c := col - 1

	dropRow := -1
	for r := c4Rows - 1; r >= 0; r-- {
		if g.grid[r][c] == 0 {
			dropRow = r
			break
		}
	}
	if dropRow == -1 {
		return MoveResult{}, fmt.Errorf("column *%d* is full — choose another column", col)
	}

	val := playerIdx + 1
	g.grid[dropRow][c] = val
	g.moves++

	summary := fmt.Sprintf("%s dropped %s in column *%d*.", players[playerIdx].Label(playerIdx), c4Discs[playerIdx], col)

	if g.hasFour(dropRow, c, val) {
		return MoveResult{
			Summary:   summary,
			Finished:  true,
			WinnerIdx: playerIdx,
		}, nil
	}

	if g.moves >= c4Rows*c4Cols {
		return MoveResult{
			Summary:   summary,
			Finished:  true,
			WinnerIdx: -1,
		}, nil
	}

	return MoveResult{
		Summary:   summary,
		Finished:  false,
		WinnerIdx: -1,
	}, nil
}

func (g *ConnectFour) hasFour(r, c, val int) bool {
	dirs := [4][2]int{{0, 1}, {1, 0}, {1, 1}, {1, -1}}
	for _, d := range dirs {
		count := 1
		for step := 1; step < 4; step++ {
			nr, nc := r+d[0]*step, c+d[1]*step
			if nr < 0 || nr >= c4Rows || nc < 0 || nc >= c4Cols || g.grid[nr][nc] != val {
				break
			}
			count++
		}
		for step := 1; step < 4; step++ {
			nr, nc := r-d[0]*step, c-d[1]*step
			if nr < 0 || nr >= c4Rows || nc < 0 || nc >= c4Cols || g.grid[nr][nc] != val {
				break
			}
			count++
		}
		if count >= 4 {
			return true
		}
	}
	return false
}

func (g *ConnectFour) RenderBoard(players []Player, _ int) string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("🔴 %s  vs  🟡 %s\n\n", players[0].Label(0), players[1].Label(1)))
	b.WriteString("1️⃣ 2️⃣ 3️⃣ 4️⃣ 5️⃣ 6️⃣ 7️⃣\n")
	for r := 0; r < c4Rows; r++ {
		for c := 0; c < c4Cols; c++ {
			switch g.grid[r][c] {
			case 1:
				b.WriteString("🔴")
			case 2:
				b.WriteString("🟡")
			default:
				b.WriteString("⚪")
			}
			if c < c4Cols-1 {
				b.WriteString(" ")
			}
		}
		if r < c4Rows-1 {
			b.WriteString("\n")
		}
	}
	return b.String()
}
