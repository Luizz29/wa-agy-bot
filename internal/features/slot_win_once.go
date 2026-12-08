package features

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

type slotWinOnceState struct {
	Target  string `json:"target"`
	Pending bool   `json:"pending"`
}

// SlotWinOnceStore persists a single targeted all-in win independently of dashboard settings.
type SlotWinOnceStore struct {
	mu   sync.Mutex
	path string
}

func NewSlotWinOnceStore(path string) (*SlotWinOnceStore, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o2770); err != nil {
		return nil, err
	}
	return &SlotWinOnceStore{path: path}, nil
}

// Arm persists a one-use win for a phone number in Indonesian local or international form.
func (s *SlotWinOnceStore) Arm(target string) error {
	target = normalizeSlotPlayerID(target)
	if target == "" {
		return fmt.Errorf("invalid slot-win target")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return writeSlotWinOnceState(s.path, slotWinOnceState{Target: target, Pending: true})
}

// Consume atomically spends the one-use win only for the configured player on an all-in.
func (s *SlotWinOnceStore) Consume(sender string, allIn bool) bool {
	if !allIn {
		return false
	}
	sender = normalizeSlotPlayerID(sender)
	if sender == "" {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	state, err := readSlotWinOnceState(s.path)
	if err != nil || !state.Pending || state.Target != sender {
		return false
	}
	state.Pending = false
	if err := writeSlotWinOnceState(s.path, state); err != nil {
		return false
	}
	return true
}

func readSlotWinOnceState(path string) (slotWinOnceState, error) {
	var state slotWinOnceState
	raw, err := os.ReadFile(path)
	if err != nil {
		return state, err
	}
	if err := json.Unmarshal(raw, &state); err != nil {
		return slotWinOnceState{}, err
	}
	state.Target = normalizeSlotPlayerID(state.Target)
	if state.Target == "" {
		return slotWinOnceState{}, fmt.Errorf("invalid slot-win target")
	}
	return state, nil
}

func writeSlotWinOnceState(path string, state slotWinOnceState) error {
	raw, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".slot-win-once-*")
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
	dirFile, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer dirFile.Close()
	return dirFile.Sync()
}

func normalizeSlotPlayerID(raw string) string {
	raw = strings.TrimSpace(raw)
	if before, _, ok := strings.Cut(raw, "@"); ok {
		raw = before
	}
	var digits strings.Builder
	for _, r := range raw {
		if r >= '0' && r <= '9' {
			digits.WriteRune(r)
		} else if r != '+' && r != '-' && r != '(' && r != ')' && r != ' ' {
			return ""
		}
	}
	value := digits.String()
	switch {
	case strings.HasPrefix(value, "0"):
		value = "62" + value[1:]
	case strings.HasPrefix(value, "62"):
	case strings.HasPrefix(value, "8"):
		value = "62" + value
	default:
		return ""
	}
	if len(value) < 10 || len(value) > 16 {
		return ""
	}
	return value
}

func isExplicitSlotAllIn(raw string) bool {
	return strings.EqualFold(strings.TrimSpace(raw), "all-in")
}

func consumeSlotWinForBet(store *SlotWinOnceStore, sender, raw string, bet SlotBet) bool {
	return store != nil && bet.AllIn && isExplicitSlotAllIn(raw) && store.Consume(sender, true)
}
