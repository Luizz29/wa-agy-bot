package games

import (
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"sort"
	"strings"
	"sync"
	"time"
)

// RoomState represents whether a room is waiting for players or actively playing.
type RoomState string

const (
	StateLobby   RoomState = "LOBBY"
	StatePlaying RoomState = "PLAYING"
)

// OutboundMessage represents a message to be sent to a specific WhatsApp chat JID.
type OutboundMessage struct {
	ChatID string
	Text   string
}

// Room holds a single multiplayer lobby / active match.
type Room struct {
	Code      string
	HostID    string
	OriginChat string // Group chat JID if created in a group (allows code-less !game join)
	IsGroup   bool
	State     RoomState
	Game      Game
	Players   []Player
	TurnIdx   int
	CreatedAt time.Time
}

func (r *Room) UniqueChats() []string {
	seen := make(map[string]bool)
	var chats []string
	if r.OriginChat != "" {
		seen[r.OriginChat] = true
		chats = append(chats, r.OriginChat)
	}
	for _, p := range r.Players {
		if p.ChatID != "" && !seen[p.ChatID] {
			seen[p.ChatID] = true
			chats = append(chats, p.ChatID)
		}
	}
	return chats
}

func (r *Room) broadcast(text string) []OutboundMessage {
	chats := r.UniqueChats()
	msgs := make([]OutboundMessage, 0, len(chats))
	for _, cid := range chats {
		msgs = append(msgs, OutboundMessage{ChatID: cid, Text: text})
	}
	return msgs
}

// Manager coordinates all multiplayer lobbies, room codes, and turn order.
type Manager struct {
	mu          sync.Mutex
	factories   map[string]Factory
	roomsByCode map[string]*Room
	groupRoom   map[string]string // groupChatID -> roomCode
	playerRoom  map[string]string // playerID -> roomCode
	prefix      string
}

// NewManager creates a Manager preloaded with the built-in multiplayer games.
func NewManager(commandPrefix string) *Manager {
	if commandPrefix == "" {
		commandPrefix = "!"
	}
	m := &Manager{
		factories:   make(map[string]Factory),
		roomsByCode: make(map[string]*Room),
		groupRoom:   make(map[string]string),
		playerRoom:  make(map[string]string),
		prefix:      commandPrefix,
	}

	m.RegisterDefaultGames()
	return m
}

// RegisterGame adds a custom turn-based game factory to the manager.
func (m *Manager) RegisterGame(fn func() Game) {
	sample := fn()
	id := strings.ToLower(strings.TrimSpace(sample.ID()))
	m.mu.Lock()
	defer m.mu.Unlock()
	m.factories[id] = Factory{
		ID:          id,
		Name:        sample.Name(),
		Description: sample.Description(),
		MinPlayers:  sample.MinPlayers(),
		MaxPlayers:  sample.MaxPlayers(),
		New:         fn,
	}
}

func (m *Manager) RegisterDefaultGames() {
	m.RegisterGame(NewTicTacToe)
	m.RegisterGame(NewConnectFour)
	m.RegisterGame(NewWordChain)
	m.RegisterGame(NewNumberBomb)
	m.RegisterGame(NewUndercover)
	m.RegisterGame(NewHangman)
	m.RegisterGame(NewMastermind)
	m.RegisterGame(NewEmojiQuiz)
}

// ListGamesText returns a formatted catalog of registered games.
func (m *Manager) ListGamesText() string {
	m.mu.Lock()
	keys := make([]string, 0, len(m.factories))
	for k := range m.factories {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	list := make([]Factory, 0, len(keys))
	for _, k := range keys {
		list = append(list, m.factories[k])
	}
	m.mu.Unlock()

	var b strings.Builder
	b.WriteString("🎮 *Multiplayer Turn-Based Games*\n\n")
	for _, f := range list {
		pRange := fmt.Sprintf("%d players", f.MinPlayers)
		if f.MaxPlayers > f.MinPlayers {
			pRange = fmt.Sprintf("%d–%d players", f.MinPlayers, f.MaxPlayers)
		}
		b.WriteString(fmt.Sprintf("• *%s* (`%s`) — _%s_\n  %s\n", f.Name, f.ID, pRange, f.Description))
	}
	b.WriteString(fmt.Sprintf(
		"\n*How to Play:*\n"+
			"1. `%sgame create <id>` — Create a room (Group or DM)\n"+
			"2. `%sgame join` (in Group) or `%sgame join <CODE>` (from any DM/chat)\n"+
			"3. `%sgame start` — Start when players are ready (2-player games auto-start!)\n"+
			"4. Send your move directly on your turn (or `%smove <value>`)\n"+
			"5. `%sgame board` | `%sgame leave` | `%sgame stop`",
		m.prefix, m.prefix, m.prefix, m.prefix, m.prefix, m.prefix, m.prefix, m.prefix,
	))
	return b.String()
}

// IsPlayerInActiveDMGame returns true if playerID is currently in a room from a DM chat.
func (m *Manager) IsPlayerInActiveRoom(playerID string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.playerRoom[playerID]
	return ok
}

// CreateRoom opens a new game lobby and puts the host in slot Player 1.
func (m *Manager) CreateRoom(gameID string, host Player, isGroup bool) ([]OutboundMessage, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	gameID = strings.ToLower(strings.TrimSpace(gameID))
	factory, ok := m.factories[gameID]
	if !ok {
		return nil, fmt.Errorf("unknown game `%s`. Use `%sgame list` to see available games", gameID, m.prefix)
	}

	if existingCode, busy := m.playerRoom[host.ID]; busy {
		return nil, fmt.Errorf("you are already in room *%s*. Use `%sgame leave` first", existingCode, m.prefix)
	}
	if isGroup {
		if existingCode, hasGroup := m.groupRoom[host.ChatID]; hasGroup {
			return nil, fmt.Errorf("this group already has an active room (*%s*). Join with `%sgame join` or end it with `%sgame stop`", existingCode, m.prefix, m.prefix)
		}
	}

	code := m.generateCodeLocked()
	g := factory.New()
	room := &Room{
		Code:      code,
		HostID:    host.ID,
		IsGroup:   isGroup,
		State:     StateLobby,
		Game:      g,
		Players:   []Player{host},
		TurnIdx:   0,
		CreatedAt: time.Now(),
	}
	if isGroup {
		room.OriginChat = host.ChatID
		m.groupRoom[host.ChatID] = code
	}
	m.roomsByCode[code] = room
	m.playerRoom[host.ID] = code

	joinHint := fmt.Sprintf("• From private chat / another chat: `%sgame join %s`", m.prefix, code)
	if isGroup {
		joinHint = fmt.Sprintf("• In this group: `%sgame join`\n• From private DM: `%sgame join %s`", m.prefix, m.prefix, code)
	}

	msg := fmt.Sprintf(
		"🎲 *%s Lobby Created!* (Room: *%s*)\n\n"+
			"👑 *%s* joined! (1/%d players)\n\n"+
			"📜 *Rules:* %s\n\n"+
			"*How to Join:*\n%s",
		g.Name(),
		code,
		host.Label(0),
		g.MaxPlayers(),
		g.Rules(),
		joinHint,
	)
	return room.broadcast(msg), nil
}

// JoinRoom adds a player to an existing lobby (either via room code or the group's active lobby).
func (m *Manager) JoinRoom(code string, joiner Player, isGroup bool) ([]OutboundMessage, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if existingCode, busy := m.playerRoom[joiner.ID]; busy {
		return nil, fmt.Errorf("you are already in room *%s*. Use `%sgame leave` to leave it first", existingCode, m.prefix)
	}

	code = strings.ToUpper(strings.TrimSpace(code))
	if code == "" {
		if isGroup {
			code = m.groupRoom[joiner.ChatID]
		}
		if code == "" {
			return nil, fmt.Errorf("specify a room code: `%sgame join <CODE>` (or create one with `%sgame create ttt`)", m.prefix, m.prefix)
		}
	}

	room, ok := m.roomsByCode[code]
	if !ok {
		return nil, fmt.Errorf("room *%s* was not found", code)
	}
	if room.State != StateLobby {
		return nil, fmt.Errorf("room *%s* (%s) has already started", code, room.Game.Name())
	}
	if len(room.Players) >= room.Game.MaxPlayers() {
		return nil, fmt.Errorf("room *%s* is already full (%d/%d)", code, len(room.Players), room.Game.MaxPlayers())
	}

	room.Players = append(room.Players, joiner)
	m.playerRoom[joiner.ID] = room.Code
	idx := len(room.Players) - 1

	// Auto-start when room reaches MaxPlayers (e.g., 2-player games start immediately!).
	if len(room.Players) == room.Game.MaxPlayers() {
		return m.startRoomLocked(room, fmt.Sprintf("🙌 *%s* joined Room *%s*!\n\n", joiner.Label(idx), room.Code))
	}

	startHint := ""
	if len(room.Players) >= room.Game.MinPlayers() {
		startHint = fmt.Sprintf("\n\n✅ Minimum players reached! Host can run `%sgame start` now, or wait for more players.", m.prefix)
	}
	msg := fmt.Sprintf(
		"🙌 *%s* joined *%s* (Room *%s*)! (%d/%d players)%s",
		joiner.Label(idx),
		room.Game.Name(),
		room.Code,
		len(room.Players),
		room.Game.MaxPlayers(),
		startHint,
	)
	return room.broadcast(msg), nil
}

// StartRoom begins the match for the caller's room once MinPlayers is satisfied.
func (m *Manager) StartRoom(callerID string) ([]OutboundMessage, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	code, ok := m.playerRoom[callerID]
	if !ok {
		return nil, fmt.Errorf("you are not in any game room. Create one with `%sgame create <id>`", m.prefix)
	}
	room := m.roomsByCode[code]
	if room == nil {
		return nil, errors.New("room not found")
	}
	if room.State != StateLobby {
		return nil, errors.New("the game is already in progress")
	}
	if room.HostID != callerID {
		return nil, errors.New("only *Player 1* (the room host) can start the game early")
	}
	if len(room.Players) < room.Game.MinPlayers() {
		return nil, fmt.Errorf("need at least *%d* players to start %s (currently %d)", room.Game.MinPlayers(), room.Game.Name(), len(room.Players))
	}

	return m.startRoomLocked(room, "")
}

func (m *Manager) startRoomLocked(room *Room, headerPrefix string) ([]OutboundMessage, error) {
	if err := room.Game.Start(room.Players); err != nil {
		return nil, err
	}
	room.State = StatePlaying
	room.TurnIdx = 0

	firstPlayer := room.Players[0].Label(0)
	text := fmt.Sprintf(
		"%s🚀 *%s Started!* (Room *%s*)\n\n%s\n\n👉 *Turn:* %s\n_Send your move directly (or `%smove <input>`)_",
		headerPrefix,
		room.Game.Name(),
		room.Code,
		room.Game.RenderBoard(room.Players, room.TurnIdx),
		firstPlayer,
		m.prefix,
	)
	msgs := room.broadcast(text)
	if secretGame, ok := room.Game.(SecretBriefingGame); ok {
		msgs = append(msgs, secretGame.SecretStartMessages(room.Code, room.Players)...)
	}
	return msgs, nil
}

// PlayMove executes an explicit move (e.g. via `!move <input>`) and enforces turn order.
func (m *Manager) PlayMove(playerID, input string) ([]OutboundMessage, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	code, ok := m.playerRoom[playerID]
	if !ok {
		return nil, fmt.Errorf("you are not in an active game. Join or create one with `%sgame list`", m.prefix)
	}
	room := m.roomsByCode[code]
	if room == nil {
		return nil, errors.New("game room no longer exists")
	}
	if room.State != StateLobby && room.State != StatePlaying {
		return nil, errors.New("invalid room state")
	}
	if room.State == StateLobby {
		return nil, fmt.Errorf("room *%s* hasn't started yet! Waiting for players (`%sgame start`)", room.Code, m.prefix)
	}

	pIdx := -1
	for i, p := range room.Players {
		if p.ID == playerID {
			pIdx = i
			break
		}
	}
	if pIdx == -1 || room.Players[pIdx].Eliminated {
		return nil, errors.New("you have been eliminated from this match")
	}
	if pIdx != room.TurnIdx {
		curr := room.Players[room.TurnIdx]
		return nil, fmt.Errorf("⏳ hold on! It is currently *%s*'s turn", curr.Label(room.TurnIdx))
	}

	return m.applyMoveLocked(room, pIdx, input)
}

// TryDirectInput intercepts unprefixed messages when the sender is in a started game
// and it is currently their turn! Returns handled=false if the message is ordinary chat.
func (m *Manager) TryDirectInput(playerID, chatID, text string, isGroup bool) (msgs []OutboundMessage, replyErr error, handled bool) {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" || strings.ContainsAny(trimmed, " \t\n\r") {
		// Multi-word chat messages (e.g. "good luck bro!") are allowed to pass through as normal chat.
		return nil, nil, false
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	code, ok := m.playerRoom[playerID]
	if !ok {
		return nil, nil, false
	}
	room := m.roomsByCode[code]
	if room == nil || room.State != StatePlaying {
		return nil, nil, false
	}

	// Ensure the player is messaging from the chat they joined with (or room's group chat).
	curr := room.Players[room.TurnIdx]
	if curr.ID != playerID {
		return nil, nil, false
	}
	if isGroup && room.OriginChat != "" && chatID != room.OriginChat {
		return nil, nil, false
	}

	out, err := m.applyMoveLocked(room, room.TurnIdx, trimmed)
	if err != nil {
		// In group chats, don't yell on casual 1-word reactions like "lol" unless it's DM or valid-looking move.
		if isGroup && !looksLikeMoveAttempt(room.Game.ID(), trimmed) {
			return nil, nil, false
		}
		return nil, err, true
	}
	return out, nil, true
}

func looksLikeMoveAttempt(gameID, token string) bool {
	switch gameID {
	case "ttt", "c4", "bomb":
		for _, r := range token {
			if r < '0' || r > '9' {
				return false
			}
		}
		return len(token) > 0
	case "wordchain":
		return true
	default:
		return true
	}
}

func (m *Manager) applyMoveLocked(room *Room, pIdx int, input string) ([]OutboundMessage, error) {
	res, err := room.Game.HandleMove(pIdx, room.Players, input)
	if err != nil {
		return nil, err
	}

	if res.EliminateCurrent {
		room.Players[pIdx].Eliminated = true
		aliveIdx := m.alivePlayersLocked(room)
		if len(aliveIdx) == 1 {
			res.Finished = true
			res.WinnerIdx = aliveIdx[0]
		} else if len(aliveIdx) == 0 {
			res.Finished = true
			res.WinnerIdx = -1
		}
	}

	if res.Finished {
		board := room.Game.RenderBoard(room.Players, room.TurnIdx)
		var outcome string
		if res.CustomOutcome != "" {
			outcome = res.CustomOutcome
		} else if res.WinnerIdx >= 0 && res.WinnerIdx < len(room.Players) {
			outcome = fmt.Sprintf("🏆 *Winner:* %s! 🎉", room.Players[res.WinnerIdx].Label(res.WinnerIdx))
		} else {
			outcome = "🤝 *It's a Draw!* Well played everyone!"
		}
		text := fmt.Sprintf(
			"🎮 *%s — Game Over!* (Room *%s*)\n\n%s\n\n%s\n\n%s",
			room.Game.Name(),
			room.Code,
			res.Summary,
			board,
			outcome,
		)
		msgs := room.broadcast(text)
		m.cleanupRoomLocked(room)
		return msgs, nil
	}

	// Advance turn strictly in player order: Player 1 -> Player 2 -> ... -> Player N -> Player 1
	room.TurnIdx = m.nextAliveTurnLocked(room, pIdx)
	nextPlayer := room.Players[room.TurnIdx]
	board := room.Game.RenderBoard(room.Players, room.TurnIdx)

	text := fmt.Sprintf(
		"🎲 *%s* (Room *%s*)\n%s\n\n%s\n\n👉 *Next Turn:* %s",
		room.Game.Name(),
		room.Code,
		res.Summary,
		board,
		nextPlayer.Label(room.TurnIdx),
	)
	return room.broadcast(text), nil
}

// BoardStatus returns the current board and turn info for a player or group chat.
func (m *Manager) BoardStatus(playerID, chatID string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	code := m.playerRoom[playerID]
	if code == "" {
		code = m.groupRoom[chatID]
	}
	if code == "" {
		return "", fmt.Errorf("no active game found. Run `%sgame list` to start one", m.prefix)
	}
	room := m.roomsByCode[code]
	if room == nil {
		return "", errors.New("room not found")
	}

	if room.State == StateLobby {
		var pList strings.Builder
		for i, p := range room.Players {
			pList.WriteString(fmt.Sprintf("  • %s\n", p.Label(i)))
		}
		return fmt.Sprintf(
			"🕒 *%s Lobby* (Room *%s*)\nPlayers (%d/%d):\n%s\nJoin with `%sgame join %s`",
			room.Game.Name(), room.Code, len(room.Players), room.Game.MaxPlayers(),
			strings.TrimRight(pList.String(), "\n"), m.prefix, room.Code,
		), nil
	}

	curr := room.Players[room.TurnIdx]
	return fmt.Sprintf(
		"🎲 *%s* (Room *%s*)\n\n%s\n\n👉 *Current Turn:* %s",
		room.Game.Name(),
		room.Code,
		room.Game.RenderBoard(room.Players, room.TurnIdx),
		curr.Label(room.TurnIdx),
	), nil
}

// LeaveOrStop removes a player from their room (forfeiting/eliminating them, or closing the room).
func (m *Manager) LeaveOrStop(playerID, chatID string, forceStop bool) ([]OutboundMessage, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	code := m.playerRoom[playerID]
	if code == "" && forceStop {
		code = m.groupRoom[chatID]
	}
	if code == "" {
		return nil, errors.New("no active game room to leave or stop")
	}
	room := m.roomsByCode[code]
	if room == nil {
		return nil, errors.New("room not found")
	}

	if forceStop || room.State == StateLobby || len(room.Players) <= 2 {
		msgs := room.broadcast(fmt.Sprintf("🛑 *%s* (Room *%s*) was ended.", room.Game.Name(), room.Code))
		m.cleanupRoomLocked(room)
		return msgs, nil
	}

	// In 3+ player active games, leaving eliminates the leaver and keeps the game going!
	leaverIdx := -1
	for i, p := range room.Players {
		if p.ID == playerID {
			leaverIdx = i
			break
		}
	}
	if leaverIdx == -1 {
		return nil, errors.New("you are not a participant in this room")
	}

	room.Players[leaverIdx].Eliminated = true
	delete(m.playerRoom, playerID)

	alive := m.alivePlayersLocked(room)
	if len(alive) == 1 {
		winner := room.Players[alive[0]]
		msgs := room.broadcast(fmt.Sprintf(
			"🚪 %s left Room *%s*.\n🏆 *%s* wins by last player standing!",
			room.Players[leaverIdx].Label(leaverIdx),
			room.Code,
			winner.Label(alive[0]),
		))
		m.cleanupRoomLocked(room)
		return msgs, nil
	}

	if room.TurnIdx == leaverIdx {
		room.TurnIdx = m.nextAliveTurnLocked(room, leaverIdx)
	}
	next := room.Players[room.TurnIdx]
	return room.broadcast(fmt.Sprintf(
		"🚪 %s left Room *%s*.\n👉 *Next Turn:* %s",
		room.Players[leaverIdx].Label(leaverIdx),
		room.Code,
		next.Label(room.TurnIdx),
	)), nil
}

func (m *Manager) alivePlayersLocked(room *Room) []int {
	var alive []int
	for i, p := range room.Players {
		if !p.Eliminated {
			alive = append(alive, i)
		}
	}
	return alive
}

func (m *Manager) nextAliveTurnLocked(room *Room, fromIdx int) int {
	n := len(room.Players)
	for step := 1; step <= n; step++ {
		cand := (fromIdx + step) % n
		if !room.Players[cand].Eliminated {
			return cand
		}
	}
	return 0
}

func (m *Manager) cleanupRoomLocked(room *Room) {
	delete(m.roomsByCode, room.Code)
	if room.OriginChat != "" && m.groupRoom[room.OriginChat] == room.Code {
		delete(m.groupRoom, room.OriginChat)
	}
	for _, p := range room.Players {
		if m.playerRoom[p.ID] == room.Code {
			delete(m.playerRoom, p.ID)
		}
	}
}

const roomAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

func (m *Manager) generateCodeLocked() string {
	for {
		var b [4]byte
		for i := range b {
			n, err := rand.Int(rand.Reader, big.NewInt(int64(len(roomAlphabet))))
			if err != nil {
				b[i] = roomAlphabet[i]
			} else {
				b[i] = roomAlphabet[n.Int64()]
			}
		}
		code := string(b[:])
		if _, exists := m.roomsByCode[code]; !exists {
			return code
		}
	}
}
