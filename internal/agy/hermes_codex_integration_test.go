package agy

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"wa-agy-bot/internal/config"
)

func newHermesCodexTestBridge(t *testing.T, tmp, preamble string) (*Bridge, *StateStore) {
	t.Helper()
	state, err := NewStateStore(filepath.Join(tmp, "state.json"), false)
	if err != nil {
		t.Fatal(err)
	}
	return &Bridge{
		cfg: &config.Config{
			AgyEnabled: true, AgyTimeout: 90 * time.Second, HermesBinary: "hermes",
			LLMModel: "gpt-6-luna", AgySystemPreamble: preamble,
		},
		absWorkDir: tmp, state: state, history: make(map[string][]chatMsg),
	}, state
}

func TestHermesCodexEndToEnd(t *testing.T) {
	if os.Getenv("HERMES_CODEX_INTEGRATION") != "1" {
		t.Skip("set HERMES_CODEX_INTEGRATION=1 to call the configured Codex provider")
	}
	tmp := t.TempDir()
	bridge, state := newHermesCodexTestBridge(t, tmp, "Answer concisely.")
	got, err := bridge.askHermesCodex(context.Background(), "integration@s.whatsapp.net", "Test", "Reply with exactly CODEX_OK", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "CODEX_OK") {
		t.Fatalf("unexpected Codex response: %q", got)
	}
	if state.GetConversation("integration@s.whatsapp.net") != "llm" {
		t.Fatal("expected successful turn to persist active conversation state")
	}
}
