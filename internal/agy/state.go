package agy

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
)

// ChatMode overrides global auto-reply behavior for a specific JID/user.
type ChatMode string

const (
	ChatModeDefault ChatMode = ""
	ChatModeEnabled ChatMode = "on"
	ChatModeMuted   ChatMode = "off"
)

type persistedData struct {
	AutoReplyContacts bool                        `json:"auto_reply_contacts"`
	Conversations     map[string]string           `json:"conversations"` // senderKey -> agy conversation_id
	ChatModes         map[string]ChatMode         `json:"chat_modes"`    // chatKey -> "on" | "off"
	ImageUsage        map[string]imageUsageRecord `json:"image_usage,omitempty"`
}

type imageUsageRecord struct {
	Day   string `json:"day"`
	Count int    `json:"count"`
}

// StateStore persists per-sender agy conversation IDs and auto-reply rules.
type StateStore struct {
	mu   sync.RWMutex
	path string
	data persistedData
}

// NewStateStore loads or initializes the state file at path.
func NewStateStore(path string, defaultAutoReplyContacts bool) (*StateStore, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}

	s := &StateStore{
		path: path,
		data: persistedData{
			AutoReplyContacts: defaultAutoReplyContacts,
			Conversations:     make(map[string]string),
			ChatModes:         make(map[string]ChatMode),
			ImageUsage:        make(map[string]imageUsageRecord),
		},
	}

	raw, err := os.ReadFile(path)
	if err == nil && len(raw) > 0 {
		var loaded persistedData
		if jsonErr := json.Unmarshal(raw, &loaded); jsonErr == nil {
			if loaded.Conversations == nil {
				loaded.Conversations = make(map[string]string)
			}
			if loaded.ChatModes == nil {
				loaded.ChatModes = make(map[string]ChatMode)
			}
			if loaded.ImageUsage == nil {
				loaded.ImageUsage = make(map[string]imageUsageRecord)
			}
			s.data = loaded
		}
	} else if os.IsNotExist(err) {
		_ = s.saveLocked()
	}

	return s, nil
}

// ConsumeImageQuota reserves one image analysis for this sender and calendar day.
// The per-sender bridge lock plus this state lock make quota enforcement atomic.
func (s *StateStore) ConsumeImageQuota(sender, day string, limit int) (bool, int) {
	if limit <= 0 {
		return false, 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	key := imageQuotaUserKey(sender)
	record := s.data.ImageUsage[key]
	if record.Day != day {
		record = imageUsageRecord{Day: day}
	}
	if record.Count >= limit {
		s.data.ImageUsage[key] = record
		return false, record.Count
	}
	record.Count++
	s.data.ImageUsage[key] = record
	_ = s.saveLocked()
	return true, record.Count
}

func (s *StateStore) GetConversation(senderKey string) string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.data.Conversations[senderKey]
}

func (s *StateStore) SetConversation(senderKey, convID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if convID == "" {
		delete(s.data.Conversations, senderKey)
	} else {
		s.data.Conversations[senderKey] = convID
	}
	_ = s.saveLocked()
}

func (s *StateStore) ResetConversation(senderKey string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, existed := s.data.Conversations[senderKey]
	delete(s.data.Conversations, senderKey)
	_ = s.saveLocked()
	return existed
}

func (s *StateStore) AutoReplyContacts() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.data.AutoReplyContacts
}

func (s *StateStore) SetAutoReplyContacts(enabled bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data.AutoReplyContacts = enabled
	_ = s.saveLocked()
}

func (s *StateStore) SetChatMode(chatKey string, mode ChatMode) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if mode == ChatModeDefault {
		delete(s.data.ChatModes, chatKey)
	} else {
		s.data.ChatModes[chatKey] = mode
	}
	_ = s.saveLocked()
}

func (s *StateStore) GetChatMode(chatKey string) ChatMode {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.data.ChatModes[chatKey]
}

// ShouldAutoReply determines if an incoming direct message should automatically
// be answered by agy based on per-chat overrides and saved-contact settings.
func (s *StateStore) ShouldAutoReply(chatKey string, isSavedContact bool) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()

	switch s.data.ChatModes[chatKey] {
	case ChatModeEnabled:
		return true
	case ChatModeMuted:
		return false
	}
	return s.data.AutoReplyContacts && isSavedContact
}

// StatusSummary returns a snapshot of auto-reply settings for !autoreply status.
func (s *StateStore) StatusSummary() (autoContacts bool, enabledChats []string, mutedChats []string) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	autoContacts = s.data.AutoReplyContacts
	for k, v := range s.data.ChatModes {
		switch v {
		case ChatModeEnabled:
			enabledChats = append(enabledChats, k)
		case ChatModeMuted:
			mutedChats = append(mutedChats, k)
		}
	}
	return
}

func (s *StateStore) saveLocked() error {
	raw, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}
