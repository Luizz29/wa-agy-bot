package bot

import (
	"sync"
	"time"
)

// StoredMessage is an in-memory record of recent chat messages used by `!tldr`.
type StoredMessage struct {
	ID         string
	SenderJID  string
	SenderName string
	Text       string
	Timestamp  time.Time
}

// ChatHistory maintains a bounded per-chat ring buffer of recent messages.
type ChatHistory struct {
	mu      sync.RWMutex
	maxMsgs int
	recent  map[string][]StoredMessage // chatKey -> chronological messages
}

func NewChatHistory(maxPerChat int) *ChatHistory {
	if maxPerChat < 20 {
		maxPerChat = 100
	}
	return &ChatHistory{
		maxMsgs: maxPerChat,
		recent:  make(map[string][]StoredMessage),
	}
}

// Record stores an incoming text/caption message in the ring buffer for chatKey.
func (h *ChatHistory) Record(chatKey string, msg StoredMessage) {
	if chatKey == "" || msg.Text == "" {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()

	list := append(h.recent[chatKey], msg)
	if len(list) > h.maxMsgs {
		list = list[len(list)-h.maxMsgs:]
	}
	h.recent[chatKey] = list
}

// Recent returns up to limit recent messages in chronological order.
func (h *ChatHistory) Recent(chatKey string, limit int) []StoredMessage {
	h.mu.RLock()
	defer h.mu.RUnlock()

	list := h.recent[chatKey]
	if len(list) == 0 {
		return nil
	}
	if limit <= 0 || limit > len(list) {
		limit = len(list)
	}
	start := len(list) - limit
	out := make([]StoredMessage, limit)
	copy(out, list[start:])
	return out
}
