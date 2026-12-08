package bot

import (
	"crypto/subtle"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"go.mau.fi/whatsmeow/types"
)

type accessResult int

const (
	accessUnavailable accessResult = iota
	accessRejected
	accessAuthorized
)

type accessGate struct {
	groupToken string
	dmToken    string
	path       string
	mu         sync.RWMutex
	authorized map[string]bool
}

func newAccessGate(groupToken, dmToken, path string) *accessGate {
	g := &accessGate{groupToken: strings.TrimSpace(groupToken), dmToken: strings.TrimSpace(dmToken), path: path, authorized: make(map[string]bool)}
	data, err := os.ReadFile(path)
	if err == nil {
		_ = json.Unmarshal(data, &g.authorized)
	}
	return g
}

func accessKey(jid types.JID, isGroup bool) string {
	scope := "dm:"
	if isGroup {
		scope = "group:"
	}
	return scope + jid.ToNonAD().String()
}

func (g *accessGate) Authorized(jid types.JID, isGroup bool) bool {
	g.mu.RLock()
	defer g.mu.RUnlock()
	return g.authorized[accessKey(jid, isGroup)]
}

func (g *accessGate) Authorize(jid types.JID, token string, isGroup bool) accessResult {
	want := g.dmToken
	if isGroup {
		want = g.groupToken
	}
	if want == "" {
		return accessUnavailable
	}
	if subtle.ConstantTimeCompare([]byte(token), []byte(want)) != 1 {
		return accessRejected
	}
	key := accessKey(jid, isGroup)
	g.mu.Lock()
	defer g.mu.Unlock()
	g.authorized[key] = true
	if err := os.MkdirAll(filepath.Dir(g.path), 0o700); err != nil {
		delete(g.authorized, key)
		return accessUnavailable
	}
	data, err := json.Marshal(g.authorized)
	if err != nil {
		delete(g.authorized, key)
		return accessUnavailable
	}
	tmp, err := os.CreateTemp(filepath.Dir(g.path), ".access-*")
	if err != nil {
		delete(g.authorized, key)
		return accessUnavailable
	}
	name := tmp.Name()
	ok := false
	defer func() {
		_ = tmp.Close()
		if !ok {
			_ = os.Remove(name)
		}
	}()
	if err = tmp.Chmod(0o600); err == nil {
		_, err = tmp.Write(data)
	}
	if err == nil {
		err = tmp.Sync()
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(name, g.path)
	}
	if err != nil {
		delete(g.authorized, key)
		return accessUnavailable
	}
	ok = true
	return accessAuthorized
}
