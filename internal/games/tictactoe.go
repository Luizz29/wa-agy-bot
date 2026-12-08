package games

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

var cellEmojis = [9]string{"1️⃣", "2️⃣", "3️⃣", "4️⃣", "5️⃣", "6️⃣", "7️⃣", "8️⃣", "9️⃣"}
var tttMarks = [2]string{"❌", "⭕"}

var winLines = [8][3]int{
	{0, 1, 2}, {3, 4, 5}, {6, 7, 8}, // rows
	{0, 3, 6}, {1, 4, 7}, {2, 5, 8}, // cols
	{0, 4, 8}, {2, 4, 6}, // diagonals
}

// TicTacToe implements a 2-player turn-based 3x3 Tic-Tac-Toe game.
type TicTacToe struct {
	board [9]int // 0 = empty, 1 = Player 1 (❌), 2 = Player 2 (⭕)
	moves int
}

func NewTicTacToe() Game {
	return &TicTacToe{}
}

func (g *TicTacToe) ID() string          { return "ttt" }
func (g *TicTacToe) Name() string        { return "Tic-Tac-Toe" }
func (g *TicTacToe) Description() string { return "Classic 3x3 grid duel (❌ vs ⭕)" }
func (g *TicTacToe) MinPlayers() int     { return 2 }
func (g *TicTacToe) MaxPlayers() int     { return 2 }

func (g *TicTacToe) Rules() string {
	return "Send a cell number *1–9* on your turn to place your mark (Player 1 = ❌, Player 2 = ⭕). First to align 3 in a row wins!"
}

func (g *TicTacToe) Start(players []Player) error {
	if len(players) != 2 {
		return errors.New("Tic-Tac-Toe requires exactly 2 players")
	}
	g.board = [9]int{}
	g.moves = 0
	return nil
}

func (g *TicTacToe) HandleMove(playerIdx int, players []Player, input string) (MoveResult, error) {
	pos, err := strconv.Atoi(strings.TrimSpace(input))
	if err != nil || pos < 1 || pos > 9 {
		return MoveResult{}, errors.New("enter a valid cell number from *1* to *9*")
	}
	idx := pos - 1
	if g.board[idx] != 0 {
		return MoveResult{}, fmt.Errorf("cell *%d* is already taken — pick an open number", pos)
	}

	markVal := playerIdx + 1
	g.board[idx] = markVal
	g.moves++

	summary := fmt.Sprintf("%s placed %s at cell *%d*.", players[playerIdx].Label(playerIdx), tttMarks[playerIdx], pos)

	for _, line := range winLines {
		if g.board[line[0]] == markVal && g.board[line[1]] == markVal && g.board[line[2]] == markVal {
			return MoveResult{
				Summary:   summary,
				Finished:  true,
				WinnerIdx: playerIdx,
			}, nil
		}
	}

	if g.moves >= 9 {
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

func (g *TicTacToe) RenderBoard(players []Player, _ int) string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("❌ %s  vs  ⭕ %s\n\n", players[0].Label(0), players[1].Label(1)))
	for r := 0; r < 3; r++ {
		for c := 0; c < 3; c++ {
			idx := r*3 + c
			switch g.board[idx] {
			case 1:
				b.WriteString("❌")
			case 2:
				b.WriteString("⭕")
			default:
				b.WriteString(cellEmojis[idx])
			}
			if c < 2 {
				b.WriteString(" ")
			}
		}
		if r < 2 {
			b.WriteString("\n")
		}
	}
	return b.String()
}
