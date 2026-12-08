package bot

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// FeatureStore reads command switches from disk on each command dispatch so
// dashboard changes take effect without restarting the WhatsApp bot.
type FeatureStore struct {
	mu           sync.Mutex
	path         string
	loaded       bool
	lastDisabled map[string]struct{}
}

func NewFeatureStore(path string) *FeatureStore {
	return &FeatureStore{path: path}
}

func decodeFeatureFlags(raw []byte) (map[string]struct{}, error) {
	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return nil, err
	}
	if envelope == nil || len(envelope) != 1 {
		return nil, fmt.Errorf("feature flags must contain exactly one disabled field")
	}
	disabledRaw, ok := envelope["disabled"]
	if !ok {
		return nil, fmt.Errorf("feature flags missing disabled field")
	}
	if bytes.Equal(bytes.TrimSpace(disabledRaw), []byte("null")) {
		return nil, fmt.Errorf("disabled list must be an array")
	}
	var names []string
	if err := json.Unmarshal(disabledRaw, &names); err != nil {
		return nil, fmt.Errorf("invalid disabled list: %w", err)
	}
	disabled := make(map[string]struct{}, len(names))
	for _, name := range names {
		name = strings.ToLower(strings.TrimSpace(name))
		if name == "" {
			return nil, fmt.Errorf("disabled command names must not be empty")
		}
		disabled[name] = struct{}{}
	}
	return disabled, nil
}

func (s *FeatureStore) Enabled(command string) bool {
	if s == nil || strings.TrimSpace(s.path) == "" {
		return true
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	command = strings.ToLower(strings.TrimSpace(command))
	raw, err := os.ReadFile(s.path)
	if err == nil {
		if disabled, parseErr := decodeFeatureFlags(raw); parseErr == nil {
			s.lastDisabled = disabled
			s.loaded = true
		}
	}
	if s.loaded {
		_, disabled := s.lastDisabled[command]
		return !disabled
	}
	return os.IsNotExist(err)
}

// FeatureCatalogEntry is the dashboard-safe metadata for one primary command.
type FeatureCatalogEntry struct {
	Name        string   `json:"name"`
	Aliases     []string `json:"aliases,omitempty"`
	Category    string   `json:"category"`
	Usage       string   `json:"usage"`
	Description string   `json:"description"`
	AdminOnly   bool     `json:"admin_only"`
}

func WriteFeatureCatalog(path string, commands []*Command) error {
	entries := make([]FeatureCatalogEntry, 0, len(commands))
	for _, cmd := range commands {
		if cmd == nil || strings.TrimSpace(cmd.Name) == "" {
			continue
		}
		entries = append(entries, FeatureCatalogEntry{
			Name:        cmd.Name,
			Aliases:     append([]string(nil), cmd.Aliases...),
			Category:    cmd.Category,
			Usage:       cmd.Usage,
			Description: cmd.Description,
			AdminOnly:   cmd.AdminOnly,
		})
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].Category != entries[j].Category {
			return entries[i].Category < entries[j].Category
		}
		return entries[i].Name < entries[j].Name
	})
	raw, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o2770); err != nil {
		return err
	}
	dirPath := filepath.Dir(path)
	tmp, err := os.CreateTemp(dirPath, ".feature-catalog-*")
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
