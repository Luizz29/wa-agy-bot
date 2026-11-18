package moderation

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// BanEntry records a user banned from a specific WhatsApp group.
type BanEntry struct {
	GroupJID   string    `json:"group_jid"`
	PrimaryJID string    `json:"primary_jid"`
	PhoneDigits string   `json:"phone_digits,omitempty"`
	LIDUser    string    `json:"lid_user,omitempty"`
	DisplayTag string    `json:"display_tag"`
	Reason     string    `json:"reason,omitempty"`
	BannedBy   string    `json:"banned_by"`
	BannedAt   time.Time `json:"banned_at"`
}

type persistedBans struct {
	Groups map[string][]BanEntry `json:"groups"` // groupJID -> []BanEntry
}

// Store persists per-group ban lists on disk.
type Store struct {
	mu   sync.RWMutex
	path string
	data persistedBans
}

func NewStore(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	s := &Store{
		path: path,
		data: persistedBans{
			Groups: make(map[string][]BanEntry),
		},
	}
	raw, err := os.ReadFile(path)
	if err == nil && len(raw) > 0 {
		var loaded persistedBans
		if json.Unmarshal(raw, &loaded) == nil && loaded.Groups != nil {
			s.data = loaded
		}
	} else if os.IsNotExist(err) {
		_ = s.saveLocked()
	}
	return s, nil
}

// NormalizePhoneVariants returns normalized digit candidates (including Indonesian 08... -> 628...).
func NormalizePhoneVariants(input string) []string {
	digits := ExtractDigits(input)
	if digits == "" {
		return nil
	}
	seen := map[string]bool{digits: true}
	out := []string{digits}

	if strings.HasPrefix(digits, "0") && len(digits) >= 8 {
		id := "62" + digits[1:]
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	} else if strings.HasPrefix(digits, "62") && len(digits) >= 9 {
		local := "0" + digits[2:]
		if !seen[local] {
			seen[local] = true
			out = append(out, local)
		}
	}
	return out
}

func ExtractDigits(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// Ban adds or updates a ban entry for groupJID.
func (s *Store) Ban(entry BanEntry) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if entry.BannedAt.IsZero() {
		entry.BannedAt = time.Now()
	}
	list := s.data.Groups[entry.GroupJID]
	for i, existing := range list {
		if matchesEntry(existing, entry.PrimaryJID, entry.PhoneDigits, entry.LIDUser) {
			list[i] = entry
			s.data.Groups[entry.GroupJID] = list
			_ = s.saveLocked()
			return
		}
	}
	s.data.Groups[entry.GroupJID] = append(list, entry)
	_ = s.saveLocked()
}

// Unban removes any matching ban entry (by @mention JID, phone number like 0812.../62812..., or LID).
func (s *Store) Unban(groupJID, query string) (BanEntry, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	list := s.data.Groups[groupJID]
	if len(list) == 0 {
		return BanEntry{}, false
	}

	variants := NormalizePhoneVariants(query)
	cleanQuery := strings.TrimPrefix(strings.TrimSpace(query), "@")
	userPart := strings.Split(cleanQuery, "@")[0]

	for i, e := range list {
		matched := matchesEntry(e, cleanQuery, userPart, userPart)
		if !matched {
			for _, v := range variants {
				if matchesEntry(e, v+"@s.whatsapp.net", v, v) {
					matched = true
					break
				}
			}
		}
		if matched {
			removed := e
			s.data.Groups[groupJID] = append(list[:i], list[i+1:]...)
			_ = s.saveLocked()
			return removed, true
		}
	}
	return BanEntry{}, false
}

// IsBanned checks if any of the user's known identifiers match an active ban in groupJID.
func (s *Store) IsBanned(groupJID, primaryJID, phoneDigits, lidUser string) (BanEntry, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	for _, e := range s.data.Groups[groupJID] {
		if matchesEntry(e, primaryJID, phoneDigits, lidUser) {
			return e, true
		}
	}
	return BanEntry{}, false
}

// List returns all active bans for groupJID.
func (s *Store) List(groupJID string) []BanEntry {
	s.mu.RLock()
	defer s.mu.RUnlock()

	src := s.data.Groups[groupJID]
	out := make([]BanEntry, len(src))
	copy(out, src)
	return out
}

func matchesEntry(e BanEntry, primaryJID, phoneDigits, lidUser string) bool {
	if primaryJID != "" && e.PrimaryJID != "" && strings.EqualFold(e.PrimaryJID, primaryJID) {
		return true
	}
	if phoneDigits != "" && e.PhoneDigits != "" {
		for _, v := range NormalizePhoneVariants(phoneDigits) {
			if e.PhoneDigits == v {
				return true
			}
		}
	}
	if lidUser != "" && e.LIDUser != "" && strings.EqualFold(e.LIDUser, lidUser) {
		return true
	}
	pUser := strings.Split(e.PrimaryJID, "@")[0]
	if pUser != "" && (pUser == phoneDigits || pUser == lidUser) {
		return true
	}
	return false
}

func (s *Store) saveLocked() error {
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
