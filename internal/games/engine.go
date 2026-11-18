package games

import "fmt"

// Player represents a participant in a multiplayer WhatsApp game room.
type Player struct {
	ID         string // Canonical user identifier (e.g., normalized JID user@s.whatsapp.net)
	Name       string // Display / push name
	ChatID     string // Chat JID from which this player joined (group JID or private DM JID)
	Eliminated bool   // True if knocked out in an elimination game (3+ players)
}

// Label returns a human-readable "Player N (Name)" tag.
func (p Player) Label(idx int) string {
	if p.Name != "" {
		return fmt.Sprintf("Player %d (%s)", idx+1, p.Name)
	}
	return fmt.Sprintf("Player %d", idx+1)
}

// MoveResult describes the outcome of a valid move by the current player.
type MoveResult struct {
	Summary          string // Action text shown above the board (e.g., "Player 1 placed ❌ at 5")
	EliminateCurrent bool   // Mark the current player as eliminated before advancing turns
	Finished         bool   // True when the match has ended (win or draw)
	WinnerIdx        int    // >= 0 when a specific player won; -1 for a draw / custom team summary
	CustomOutcome    string // Optional custom winner banner (e.g. team win in Undercover!)
}

// SecretBriefingGame is an optional interface for hidden-role games (like Undercover)
// that send private DM briefings to each player when the match starts!
type SecretBriefingGame interface {
	SecretStartMessages(roomCode string, players []Player) []OutboundMessage
}

// Game is the pluggable interface for turn-based multiplayer WhatsApp games.
// Add new custom games by implementing this interface and registering a Factory.
type Game interface {
	ID() string
	Name() string
	Description() string
	Rules() string
	MinPlayers() int
	MaxPlayers() int

	// Start initializes game state for the ordered player list (index 0 = Player 1).
	Start(players []Player) error

	// HandleMove validates and applies a move from playerIdx.
	// Return a non-nil error if the input is invalid (the player keeps their turn!).
	HandleMove(playerIdx int, players []Player, input string) (MoveResult, error)

	// RenderBoard returns the WhatsApp-formatted board/state string.
	RenderBoard(players []Player, currentTurnIdx int) string
}

// Factory constructs a fresh instance of a Game.
type Factory struct {
	ID          string
	Name        string
	Description string
	MinPlayers  int
	MaxPlayers  int
	New         func() Game
}
