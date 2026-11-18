package features

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// UserProfile tracks XP, arcade coins, daily check-in streaks, and quiz/game wins.
type UserProfile struct {
	JID        string    `json:"jid"`
	Name       string    `json:"name"`
	XP         int       `json:"xp"`
	Coins      int       `json:"coins"`
	Streak     int       `json:"streak"`
	QuizWins   int       `json:"quiz_wins"`
	LastDaily  time.Time `json:"last_daily"`
}

// AFKState stores a user's away status.
type AFKState struct {
	JID    string    `json:"jid"`
	Name   string    `json:"name"`
	Reason string    `json:"reason"`
	Since  time.Time `json:"since"`
}

// GroupSettings stores per-group automation toggles (`!welcome`, `!antilink`).
type GroupSettings struct {
	WelcomeEnabled bool   `json:"welcome_enabled"`
	WelcomeText    string `json:"welcome_text,omitempty"`
	AntiLink       bool   `json:"anti_link"`
}

type socialData struct {
	Users  map[string]*UserProfile   `json:"users"`  // canonicalJID -> profile
	AFK    map[string]*AFKState      `json:"afk"`    // canonicalJID -> AFK state
	Groups map[string]*GroupSettings `json:"groups"` // groupJID -> settings
}

// SocialStore persists XP/leaderboard profiles, AFK statuses, and group automations.
type SocialStore struct {
	mu   sync.RWMutex
	path string
	data socialData
}

func NewSocialStore(path string) (*SocialStore, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	s := &SocialStore{
		path: path,
		data: socialData{
			Users:  make(map[string]*UserProfile),
			AFK:    make(map[string]*AFKState),
			Groups: make(map[string]*GroupSettings),
		},
	}
	if raw, err := os.ReadFile(path); err == nil && len(raw) > 0 {
		var loaded socialData
		if json.Unmarshal(raw, &loaded) == nil {
			if loaded.Users == nil {
				loaded.Users = make(map[string]*UserProfile)
			}
			if loaded.AFK == nil {
				loaded.AFK = make(map[string]*AFKState)
			}
			if loaded.Groups == nil {
				loaded.Groups = make(map[string]*GroupSettings)
			}
			s.data = loaded
		}
	}
	return s, nil
}

func (s *SocialStore) getOrCreateUserLocked(jid, name string) *UserProfile {
	u, ok := s.data.Users[jid]
	if !ok {
		u = &UserProfile{
			JID:   jid,
			Name:  name,
			Coins: 100, // Starter coins!
		}
		s.data.Users[jid] = u
	}
	if strings.TrimSpace(name) != "" {
		u.Name = name
	}
	return u
}

func (s *SocialStore) AddReward(jid, name string, xpDelta, coinsDelta int, quizWin bool) UserProfile {
	s.mu.Lock()
	defer s.mu.Unlock()

	u := s.getOrCreateUserLocked(jid, name)
	u.XP += xpDelta
	u.Coins += coinsDelta
	if u.Coins < 0 {
		u.Coins = 0
	}
	if quizWin {
		u.QuizWins++
	}
	_ = s.saveLocked()
	return *u
}

func (s *SocialStore) ClaimDaily(jid, name string, now time.Time) (prof UserProfile, claimed bool, wait time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()

	u := s.getOrCreateUserLocked(jid, name)
	if !u.LastDaily.IsZero() {
		elapsed := now.Sub(u.LastDaily)
		if elapsed < 20*time.Hour {
			return *u, false, 20*time.Hour - elapsed
		}
		if elapsed <= 48*time.Hour {
			u.Streak++
		} else {
			u.Streak = 1
		}
	} else {
		u.Streak = 1
	}

	u.LastDaily = now
	bonusCoins := 100 + (u.Streak-1)*25
	if bonusCoins > 500 {
		bonusCoins = 500
	}
	u.Coins += bonusCoins
	u.XP += 50
	_ = s.saveLocked()
	return *u, true, 0
}

func (s *SocialStore) GetProfile(jid, name string) UserProfile {
	s.mu.Lock()
	defer s.mu.Unlock()
	return *s.getOrCreateUserLocked(jid, name)
}

func (s *SocialStore) TopUsers(limit int) []UserProfile {
	s.mu.RLock()
	defer s.mu.RUnlock()

	list := make([]UserProfile, 0, len(s.data.Users))
	for _, u := range s.data.Users {
		list = append(list, *u)
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].XP != list[j].XP {
			return list[i].XP > list[j].XP
		}
		return list[i].Coins > list[j].Coins
	})
	if limit > 0 && len(list) > limit {
		list = list[:limit]
	}
	return list
}

func (s *SocialStore) SetAFK(jid, name, reason string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if strings.TrimSpace(reason) == "" {
		reason = "Away from keyboard"
	}
	s.data.AFK[jid] = &AFKState{
		JID:    jid,
		Name:   name,
		Reason: reason,
		Since:  time.Now(),
	}
	_ = s.saveLocked()
}

func (s *SocialStore) ClearAFK(jid string) (*AFKState, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, ok := s.data.AFK[jid]
	if !ok {
		return nil, false
	}
	delete(s.data.AFK, jid)
	_ = s.saveLocked()
	return st, true
}

func (s *SocialStore) GetAFK(jidOrUser string) (*AFKState, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if st, ok := s.data.AFK[jidOrUser]; ok {
		cp := *st
		return &cp, true
	}
	userPart := strings.Split(strings.TrimPrefix(jidOrUser, "@"), "@")[0]
	for k, st := range s.data.AFK {
		if strings.Split(k, "@")[0] == userPart {
			cp := *st
			return &cp, true
		}
	}
	return nil, false
}

func (s *SocialStore) GetGroupSettings(groupJID string) GroupSettings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if g, ok := s.data.Groups[groupJID]; ok && g != nil {
		return *g
	}
	return GroupSettings{}
}

func (s *SocialStore) UpdateGroupSettings(groupJID string, fn func(gs *GroupSettings)) GroupSettings {
	s.mu.Lock()
	defer s.mu.Unlock()
	g, ok := s.data.Groups[groupJID]
	if !ok || g == nil {
		g = &GroupSettings{}
		s.data.Groups[groupJID] = g
	}
	fn(g)
	_ = s.saveLocked()
	return *g
}

func (s *SocialStore) saveLocked() error {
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
