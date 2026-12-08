package features

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
)

var allowedSlotMultipliers = map[int]bool{1: true, 2: true, 4: true, 8: true, 16: true, 32: true, 64: true}

type SlotConfig struct {
	CostPerBid         int   `json:"cost_per_bid"`
	Multipliers        []int `json:"multipliers"`
	AllIn              bool  `json:"all_in"`
	PrankEnabled       bool  `json:"prank_enabled"`
	HamaStickerEnabled bool  `json:"hama_sticker_enabled"`
}

type SlotConfigStore struct {
	mu   sync.Mutex
	path string
	last SlotConfig
}

type SlotBet struct {
	Stake      int
	Label      string
	Multiplier int
	AllIn      bool
}

type slotOutcome int

const (
	slotLoss slotOutcome = iota
	slotPair
	slotJackpot
)

func DefaultSlotConfig() SlotConfig {
	return SlotConfig{CostPerBid: 20, Multipliers: []int{1, 2, 4, 8, 16, 32, 64}, AllIn: true}
}

func decodeSlotConfig(raw []byte) (SlotConfig, error) {
	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return SlotConfig{}, err
	}
	if envelope == nil || len(envelope) < 3 || len(envelope) > 5 {
		return SlotConfig{}, fmt.Errorf("slot config must contain cost_per_bid, multipliers, all_in, and optional prank_enabled")
	}
	for key := range envelope {
		if key != "cost_per_bid" && key != "multipliers" && key != "all_in" && key != "prank_enabled" && key != "hama_sticker_enabled" {
			return SlotConfig{}, fmt.Errorf("unknown slot config field %s", key)
		}
	}
	for _, key := range []string{"cost_per_bid", "multipliers", "all_in"} {
		value, ok := envelope[key]
		if !ok || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return SlotConfig{}, fmt.Errorf("slot config field %s is missing or null", key)
		}
	}
	var cfg SlotConfig
	if err := json.Unmarshal(envelope["cost_per_bid"], &cfg.CostPerBid); err != nil {
		return SlotConfig{}, fmt.Errorf("invalid cost_per_bid: %w", err)
	}
	if err := json.Unmarshal(envelope["multipliers"], &cfg.Multipliers); err != nil {
		return SlotConfig{}, fmt.Errorf("invalid multipliers: %w", err)
	}
	if err := json.Unmarshal(envelope["all_in"], &cfg.AllIn); err != nil {
		return SlotConfig{}, fmt.Errorf("invalid all_in: %w", err)
	}
	for key, target := range map[string]*bool{
		"prank_enabled":        &cfg.PrankEnabled,
		"hama_sticker_enabled": &cfg.HamaStickerEnabled,
	} {
		if value, ok := envelope[key]; ok {
			if bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
				return SlotConfig{}, fmt.Errorf("slot config field %s cannot be null", key)
			}
			if err := json.Unmarshal(value, target); err != nil {
				return SlotConfig{}, fmt.Errorf("invalid %s: %w", key, err)
			}
		}
	}
	return normalizeSlotConfig(cfg)
}

func normalizeSlotConfig(cfg SlotConfig) (SlotConfig, error) {
	if cfg.CostPerBid < 1 || cfg.CostPerBid > 1_000_000 {
		return SlotConfig{}, fmt.Errorf("cost_per_bid must be between 1 and 1000000")
	}
	seen := make(map[int]bool, len(cfg.Multipliers))
	multipliers := make([]int, 0, len(cfg.Multipliers))
	for _, multiplier := range cfg.Multipliers {
		if !allowedSlotMultipliers[multiplier] {
			return SlotConfig{}, fmt.Errorf("unsupported slot multiplier x%d", multiplier)
		}
		if seen[multiplier] {
			return SlotConfig{}, fmt.Errorf("duplicate slot multiplier x%d", multiplier)
		}
		seen[multiplier] = true
		multipliers = append(multipliers, multiplier)
	}
	if len(multipliers) == 0 && !cfg.AllIn {
		return SlotConfig{}, fmt.Errorf("at least one multiplier or all-in must be enabled")
	}
	sort.Ints(multipliers)
	cfg.Multipliers = multipliers
	return cfg, nil
}

func NewSlotConfigStore(path string) (*SlotConfigStore, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o2770); err != nil {
		return nil, err
	}
	store := &SlotConfigStore{path: path, last: DefaultSlotConfig()}
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		if err := writeSlotConfigAtomic(path, store.last); err != nil {
			return nil, err
		}
		return store, nil
	}
	if err != nil {
		return nil, err
	}
	cfg, err := decodeSlotConfig(raw)
	if err != nil {
		return nil, err
	}
	store.last = cfg
	return store, nil
}

func (s *SlotConfigStore) Current() SlotConfig {
	s.mu.Lock()
	defer s.mu.Unlock()
	if raw, err := os.ReadFile(s.path); err == nil {
		if cfg, decodeErr := decodeSlotConfig(raw); decodeErr == nil {
			s.last = cfg
		}
	}
	out := s.last
	out.Multipliers = append([]int(nil), s.last.Multipliers...)
	return out
}

func writeSlotConfigAtomic(path string, cfg SlotConfig) error {
	normalized, err := normalizeSlotConfig(cfg)
	if err != nil {
		return err
	}
	raw, err := json.MarshalIndent(normalized, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	dirPath := filepath.Dir(path)
	if err := os.MkdirAll(dirPath, 0o2770); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dirPath, ".slots-config-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if err := tmp.Chmod(0o660); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	dir, err := os.Open(dirPath)
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}

func parseSlotBet(raw string, cfg SlotConfig, balance int) (SlotBet, error) {
	normalized, err := normalizeSlotConfig(cfg)
	if err != nil {
		return SlotBet{}, err
	}
	choice := strings.ToLower(strings.TrimSpace(raw))
	if balance < 10 {
		return SlotBet{}, fmt.Errorf("saldo minimal untuk bermain adalah 10 coin")
	}
	if choice == "all" || choice == "allin" || choice == "all-in" {
		if !normalized.AllIn {
			return SlotBet{}, fmt.Errorf("pilihan all-in sedang dinonaktifkan")
		}
		return SlotBet{Stake: balance, Label: "all-in", AllIn: true}, nil
	}
	configured := map[int]bool{}
	for _, multiplier := range normalized.Multipliers {
		configured[multiplier] = true
	}
	multiplier := 0
	if choice == "" {
		if len(normalized.Multipliers) == 0 {
			return SlotBet{}, fmt.Errorf("gunakan pilihan all-in")
		}
		multiplier = normalized.Multipliers[0]
	} else {
		choice = strings.TrimPrefix(choice, "x")
		multiplier, err = strconv.Atoi(choice)
		if err != nil || multiplier < 1 || multiplier > 1_000_000 {
			return SlotBet{}, fmt.Errorf("pilihan bid tidak valid")
		}
		if balance/multiplier < normalized.CostPerBid || balance-multiplier*normalized.CostPerBid < 10 {
			return SlotBet{}, fmt.Errorf("saldo harus menyisakan minimal 10 coin untuk bid ini")
		}
	}
	if choice != "" && !configured[multiplier] && len(normalized.Multipliers) > 0 && multiplier <= 64 && !containsCustomMultiplier(normalized.Multipliers, multiplier) {
		return SlotBet{}, fmt.Errorf("kelipatan x%d sedang tidak tersedia", multiplier)
	}
	if choice != "" && (balance/multiplier < normalized.CostPerBid || balance-multiplier*normalized.CostPerBid < 10) {
		return SlotBet{}, fmt.Errorf("saldo harus menyisakan minimal 10 coin untuk bid ini")
	}
	maxInt := int(^uint(0) >> 1)
	if multiplier > maxInt/normalized.CostPerBid {
		return SlotBet{}, fmt.Errorf("nilai bid terlalu besar")
	}
	stake := normalized.CostPerBid * multiplier
	if balance-stake < 10 {
		return SlotBet{}, fmt.Errorf("saldo harus menyisakan minimal 10 coin: butuh %d coin, saldo %d", stake, balance)
	}
	return SlotBet{Stake: stake, Label: fmt.Sprintf("x%d", multiplier), Multiplier: multiplier}, nil
}

func slotOptionText(cfg SlotConfig) string {
	parts := make([]string, 0, len(cfg.Multipliers)+1)
	for _, multiplier := range cfg.Multipliers {
		parts = append(parts, fmt.Sprintf("x%d", multiplier))
	}
	if cfg.AllIn {
		parts = append(parts, "all-in")
	}
	return strings.Join(parts, " | ")
}

func slotCoinDelta(stake int, outcome slotOutcome) int {
	switch outcome {
	case slotJackpot:
		return stake * 250 / 20
	case slotPair:
		return stake * 35 / 20
	default:
		return -stake
	}
}

func containsCustomMultiplier(configured []int, multiplier int) bool {
	for _, allowed := range configured {
		if allowed == multiplier { return true }
	}
	return false
}
