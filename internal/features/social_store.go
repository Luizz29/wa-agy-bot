package features

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

// UserProfile tracks XP, arcade coins, daily check-in streaks, and quiz/game wins.
type UserProfile struct {
	JID               string    `json:"jid"`
	Name              string    `json:"name"`
	XP                int       `json:"xp"`
	Coins             int       `json:"coins"`
	Streak            int       `json:"streak"`
	QuizWins          int       `json:"quiz_wins"`
	LastDaily         time.Time `json:"last_daily"`
	WalletTransferred bool      `json:"wallet_transferred,omitempty"`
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

type RedeemRequest struct {
	ID     string `json:"id"`
	JID    string `json:"jid"`
	Name   string `json:"name"`
	Reward string `json:"reward"`
	Status string `json:"status"`
}

const (
	redeemPending  = "pending"
	redeemApproved = "approved"
	RedeemCost     = 50000
)

type SlotWinRate struct {
	JID   string `json:"jid"`
	Name  string `json:"name"`
	Games int    `json:"games"`
	Wins  int    `json:"wins"`
}

type SlotWebMigration struct {
	ID       string `json:"id"`
	JID      string `json:"jid,omitempty"`
	Username string `json:"username"`
	Amount   int    `json:"amount"`
	Status   string `json:"status"`
}

type socialData struct {
	Users             map[string]*UserProfile      `json:"users"`  // canonicalJID -> profile
	AFK               map[string]*AFKState         `json:"afk"`    // canonicalJID -> AFK state
	Groups            map[string]*GroupSettings    `json:"groups"` // groupJID -> settings
	Redeems           map[string]*RedeemRequest    `json:"redeems,omitempty"`
	SlotRequests      map[string]*SlotCoinRequest  `json:"slot_coin_requests,omitempty"`
	SlotWinRates      map[string]*SlotWinRate      `json:"slot_win_rates,omitempty"`
	SlotWebMigrations map[string]*SlotWebMigration `json:"slot_web_migrations,omitempty"`
	NextRedeemID      uint64                       `json:"next_redeem_id,omitempty"`
	NextSlotRequestID uint64                       `json:"next_slot_request_id,omitempty"`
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
			Users:             make(map[string]*UserProfile),
			AFK:               make(map[string]*AFKState),
			Groups:            make(map[string]*GroupSettings),
			Redeems:           make(map[string]*RedeemRequest),
			SlotWinRates:      make(map[string]*SlotWinRate),
			SlotWebMigrations: make(map[string]*SlotWebMigration),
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
			if loaded.Redeems == nil {
				loaded.Redeems = make(map[string]*RedeemRequest)
			}
			if loaded.SlotRequests == nil {
				loaded.SlotRequests = make(map[string]*SlotCoinRequest)
			}
			if loaded.SlotWinRates == nil {
				loaded.SlotWinRates = make(map[string]*SlotWinRate)
			}
			if loaded.SlotWebMigrations == nil {
				loaded.SlotWebMigrations = make(map[string]*SlotWebMigration)
			}
			s.data = loaded
			migratedZeroBalance := false
			for _, user := range s.data.Users {
				if user != nil && user.Coins == 0 && !user.WalletTransferred {
					user.Coins = 200
					migratedZeroBalance = true
				}
			}
			if migratedZeroBalance {
				if err := s.saveLocked(); err != nil {
					return nil, err
				}
			}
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
			Coins: 200, // Starter coins!
		}
		s.data.Users[jid] = u
	}
	if u.Coins == 0 && !u.WalletTransferred {
		u.Coins = 200
		_ = s.saveLocked()
	}
	if strings.TrimSpace(name) != "" {
		u.Name = name
	}
	return u
}

func (s *SocialStore) ApplyRewardIfBalanceAtLeast(jid, name string, minimumCoins, xpDelta, coinsDelta int) (UserProfile, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	u := s.getOrCreateUserLocked(jid, name)
	if minimumCoins < 0 || u.Coins < minimumCoins {
		return *u, false
	}
	u.XP += xpDelta
	u.Coins += coinsDelta
	if u.Coins < 10 {
		u.Coins = 10
	}
	_ = s.saveLocked()
	return *u, true
}

func (s *SocialStore) AddReward(jid, name string, xpDelta, coinsDelta int, quizWin bool) UserProfile {
	s.mu.Lock()
	defer s.mu.Unlock()

	u := s.getOrCreateUserLocked(jid, name)
	u.XP += xpDelta
	u.Coins += coinsDelta
	if u.Coins < 10 {
		u.Coins = 10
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

func (s *SocialStore) SetMinimumBalance(jid string, minimum int) UserProfile {
	s.mu.Lock()
	defer s.mu.Unlock()
	if u := s.data.Users[jid]; u != nil && u.Coins < minimum {
		u.Coins = minimum
		_ = s.saveLocked()
		return *u
	} else if u != nil {
		return *u
	}
	return UserProfile{}
}

// TransferCoins transfers coins between profiles, preserving each account's 10-coin floor.
func (s *SocialStore) TransferCoins(fromJID, fromName, toJID, toName string, amount int) (UserProfile, UserProfile, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if amount <= 0 || fromJID == toJID {
		return UserProfile{}, UserProfile{}, false
	}
	from := s.getOrCreateUserLocked(fromJID, fromName)
	to := s.getOrCreateUserLocked(toJID, toName)
	if from.Coins-amount < 10 {
		return *from, *to, false
	}
	from.Coins -= amount
	to.Coins += amount
	_ = s.saveLocked()
	return *from, *to, true
}

func (s *SocialStore) CreateRedeemRequest(jid, name, reward string) (RedeemRequest, UserProfile, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	u := s.getOrCreateUserLocked(jid, name)
	if u.Coins < RedeemCost {
		return RedeemRequest{}, *u, false
	}
	for _, req := range s.data.Redeems {
		if req.JID == jid && req.Status == redeemPending {
			return RedeemRequest{}, *u, false
		}
	}
	s.data.NextRedeemID++
	req := &RedeemRequest{ID: fmt.Sprintf("%d", s.data.NextRedeemID), JID: jid, Name: name, Reward: reward, Status: redeemPending}
	s.data.Redeems[req.ID] = req
	if err := s.saveLocked(); err != nil {
		delete(s.data.Redeems, req.ID)
		return RedeemRequest{}, *u, false
	}
	return *req, *u, true
}

func (s *SocialStore) GetRedeemRequest(id string) (RedeemRequest, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	req, ok := s.data.Redeems[id]
	if !ok || req == nil {
		return RedeemRequest{}, false
	}
	return *req, true
}

func (s *SocialStore) ApproveRedeemRequest(id string) (RedeemRequest, UserProfile, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	req, ok := s.data.Redeems[id]
	if !ok || req == nil || req.Status != redeemPending {
		return RedeemRequest{}, UserProfile{}, false
	}
	u := s.getOrCreateUserLocked(req.JID, req.Name)
	if u.Coins < RedeemCost {
		return *req, *u, false
	}
	u.Coins -= RedeemCost
	req.Status = redeemApproved
	if err := s.saveLocked(); err != nil {
		u.Coins += RedeemCost
		req.Status = redeemPending
		return *req, *u, false
	}
	return *req, *u, true
}

// InjectCoins adds a bounded positive amount to an existing canonical phone profile.
func (s *SocialStore) InjectCoins(jid string, amount int) (UserProfile, bool) {
	if amount <= 0 || amount > 1_000_000 || !isCanonicalPhoneJID(jid) {
		return UserProfile{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	u, exists := s.data.Users[jid]
	if !exists || u == nil || u.Coins > int(^uint(0)>>1)-amount {
		return UserProfile{}, false
	}
	old := u.Coins
	u.Coins += amount
	if err := s.saveLocked(); err != nil {
		u.Coins = old
		return *u, false
	}
	return *u, true
}

func isCanonicalPhoneJID(jid string) bool {
	const suffix = "@s.whatsapp.net"
	if !strings.HasSuffix(jid, suffix) {
		return false
	}
	phone := strings.TrimSuffix(jid, suffix)
	if len(phone) < 8 || len(phone) > 15 || phone[0] == '0' {
		return false
	}
	for _, r := range phone {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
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

func formatSlotWinRates(stats []SlotWinRate) string {
	if len(stats) == 0 {
		return "Belum ada data spin slots di grup ini. Winrate mulai dicatat dari sekarang."
	}
	var b strings.Builder
	b.WriteString("🎰 *Winrate Slots Grup*\n\n")
	for i, stat := range stats {
		rate := float64(0)
		if stat.Games > 0 {
			rate = float64(stat.Wins) * 100 / float64(stat.Games)
		}
		b.WriteString(fmt.Sprintf("%d. %s — *%.1f%%* (%d/%d menang)", i+1, stat.Name, rate, stat.Wins, stat.Games))
		if i < len(stats)-1 {
			b.WriteByte('\n')
		}
	}
	return b.String()
}

func slotWinRateKey(groupJID, userJID string) string {
	return groupJID + "\x00" + userJID
}

// RecordSlotResult records one completed group slots spin. Wins include pair and jackpot outcomes.
func (s *SocialStore) RecordSlotResult(groupJID, userJID, name string, won bool) bool {
	if strings.TrimSpace(groupJID) == "" || strings.TrimSpace(userJID) == "" {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.data.SlotWinRates == nil {
		s.data.SlotWinRates = make(map[string]*SlotWinRate)
	}
	key := slotWinRateKey(groupJID, userJID)
	previous, existed := s.data.SlotWinRates[key]
	var old SlotWinRate
	if existed && previous != nil {
		old = *previous
	}
	stats := previous
	if stats == nil {
		stats = &SlotWinRate{JID: userJID, Name: name}
		s.data.SlotWinRates[key] = stats
	}
	if strings.TrimSpace(name) != "" {
		stats.Name = name
	}
	stats.Games++
	if won {
		stats.Wins++
	}
	if err := s.saveLocked(); err != nil {
		if existed {
			s.data.SlotWinRates[key] = &old
		} else {
			delete(s.data.SlotWinRates, key)
		}
		return false
	}
	return true
}

func (s *SocialStore) SlotWinRates(groupJID string) []SlotWinRate {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var result []SlotWinRate
	prefix := groupJID + "\x00"
	for key, stats := range s.data.SlotWinRates {
		if stats != nil && strings.HasPrefix(key, prefix) {
			result = append(result, *stats)
		}
	}
	sort.Slice(result, func(i, j int) bool {
		left := result[i].Wins * result[j].Games
		right := result[j].Wins * result[i].Games
		if left != right {
			return left > right
		}
		if result[i].Games != result[j].Games {
			return result[i].Games > result[j].Games
		}
		return strings.ToLower(result[i].Name) < strings.ToLower(result[j].Name)
	})
	return result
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
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func (s *SocialStore) PrepareSlotWebTransfer(jid, name, username string) (SlotWebMigration, bool) {
	if strings.TrimSpace(jid) == "" || strings.TrimSpace(username) == "" {
		return SlotWebMigration{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.data.SlotWebMigrations == nil {
		s.data.SlotWebMigrations = make(map[string]*SlotWebMigration)
	}
	if existing := s.data.SlotWebMigrations[jid]; existing != nil {
		if existing.Username != username {
			return SlotWebMigration{}, false
		}
		return *existing, true
	}
	profile, existed := s.data.Users[jid]
	var old UserProfile
	if existed && profile != nil {
		old = *profile
	} else {
		profile = s.getOrCreateUserLocked(jid, name)
		old = *profile
	}
	if profile.Coins < 0 {
		return SlotWebMigration{}, false
	}
	migration := &SlotWebMigration{ID: uuid.NewString(), Username: username, Amount: profile.Coins, Status: "pending"}
	profile.Coins = 0
	profile.WalletTransferred = true
	s.data.SlotWebMigrations[jid] = migration
	if err := s.saveLocked(); err != nil {
		if existed {
			*profile = old
		} else {
			delete(s.data.Users, jid)
		}
		delete(s.data.SlotWebMigrations, jid)
		return SlotWebMigration{}, false
	}
	return *migration, true
}

func (s *SocialStore) PrepareSlotWebTransferAmount(jid, name, username string, amount int) (SlotWebMigration, bool) {
	if strings.TrimSpace(jid) == "" || strings.TrimSpace(username) == "" || amount < 1 {
		return SlotWebMigration{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.data.SlotWebMigrations == nil {
		s.data.SlotWebMigrations = make(map[string]*SlotWebMigration)
	}
	for _, existing := range s.data.SlotWebMigrations {
		if existing != nil && existing.JID == jid && existing.Status == "pending" {
			if existing.Username != username || existing.Amount != amount {
				return SlotWebMigration{}, false
			}
			return *existing, true
		}
	}
	profile, existed := s.data.Users[jid]
	var old UserProfile
	if existed && profile != nil {
		old = *profile
	} else {
		profile = s.getOrCreateUserLocked(jid, name)
		old = *profile
	}
	if profile.WalletTransferred || profile.Coins < amount || profile.Coins-amount < 10 {
		if !existed {
			delete(s.data.Users, jid)
		}
		return SlotWebMigration{}, false
	}
	migration := &SlotWebMigration{ID: uuid.NewString(), JID: jid, Username: username, Amount: amount, Status: "pending"}
	profile.Coins -= amount
	s.data.SlotWebMigrations[migration.ID] = migration
	if err := s.saveLocked(); err != nil {
		*profile = old
		delete(s.data.SlotWebMigrations, migration.ID)
		if !existed {
			delete(s.data.Users, jid)
		}
		return SlotWebMigration{}, false
	}
	return *migration, true
}

func (s *SocialStore) CompleteSlotWebTransfer(jid, transferID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := jid
	migration := s.data.SlotWebMigrations[key]
	if migration == nil || migration.ID != transferID {
		key = transferID
		migration = s.data.SlotWebMigrations[key]
	}
	if migration == nil || (migration.JID != "" && migration.JID != jid) || migration.ID != transferID {
		return false
	}
	if migration.Status == "complete" {
		return true
	}
	previous := migration.Status
	migration.Status = "complete"
	if err := s.saveLocked(); err != nil {
		migration.Status = previous
		return false
	}
	return true
}

func (s *SocialStore) WebWalletMigrated(jid string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if migration := s.data.SlotWebMigrations[jid]; migration != nil {
		return true
	}
	profile := s.data.Users[jid]
	return profile != nil && profile.WalletTransferred
}
