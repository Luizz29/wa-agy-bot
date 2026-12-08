package agy

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"wa-agy-bot/internal/config"
)

type mockRunner struct {
	calls []mockCall
	fn    func(callIdx int, args []string) ([]byte, []byte, error)
}

type mockCall struct {
	args    []string
	workDir string
}

func (m *mockRunner) Run(_ context.Context, args []string, workDir string) ([]byte, []byte, error) {
	idx := len(m.calls)
	m.calls = append(m.calls, mockCall{args: append([]string(nil), args...), workDir: workDir})
	return m.fn(idx, args)
}

func TestBridgeMultiTurnAndStaleConversationRecovery(t *testing.T) {
	tmp := t.TempDir()
	cfg := &config.Config{
		DataDir:           tmp,
		AgyEnabled:        true,
		AgyBinary:         "agy",
		AgyWorkspaceDir:   filepath.Join(tmp, "ws"),
		AgySandbox:        true,
		AgyTimeout:        10 * time.Second,
		AgyMaxConcurrent:  2,
		AgySystemPreamble: "Be concise.",
	}

	state, err := NewStateStore(filepath.Join(tmp, "state.json"), false)
	if err != nil {
		t.Fatalf("NewStateStore: %v", err)
	}

	runner := &mockRunner{
		fn: func(callIdx int, args []string) ([]byte, []byte, error) {
			switch callIdx {
			case 0:
				// First message: no --conversation flag yet
				return []byte(`{"conversation_id":"conv-123","status":"SUCCESS","response":"Hello Budi!"}`), nil, nil
			case 1:
				// Second message: verify --conversation conv-123 is passed
				joined := strings.Join(args, " ")
				if !strings.Contains(joined, "--conversation conv-123") {
					t.Fatalf("expected --conversation conv-123 in args, got: %v", args)
				}
				return []byte(`{"conversation_id":"conv-123","status":"SUCCESS","response":"Welcome back Budi!"}`), nil, nil
			case 2:
				// Simulate stale conversation error on call 2 -> should self-heal on call 3
				return nil, []byte("conversation not found"), errors.New("exit status 1")
			case 3:
				return []byte(`{"conversation_id":"conv-456","status":"SUCCESS","response":"Recovered with fresh session!"}`), nil, nil
			default:
				t.Fatalf("unexpected call %d", callIdx)
				return nil, nil, nil
			}
		},
	}

	bridge := NewBridgeWithRunner(cfg, state, runner)

	// Turn 1
	ans1, err := bridge.Ask(context.Background(), "628111@s.whatsapp.net", "Budi", "Hi agy")
	if err != nil {
		t.Fatalf("Ask 1 failed: %v", err)
	}
	if ans1 != "Hello Budi!" {
		t.Fatalf("unexpected answer 1: %q", ans1)
	}
	if got := state.GetConversation("628111@s.whatsapp.net"); got != "conv-123" {
		t.Fatalf("expected stored conversation conv-123, got %q", got)
	}

	// Turn 2 (resumes conv-123)
	ans2, err := bridge.Ask(context.Background(), "628111@s.whatsapp.net", "Budi", "Remember me?")
	if err != nil {
		t.Fatalf("Ask 2 failed: %v", err)
	}
	if ans2 != "Welcome back Budi!" {
		t.Fatalf("unexpected answer 2: %q", ans2)
	}

	// Turn 3 (stale conv-123 fails -> retries automatically -> saves conv-456)
	ans3, err := bridge.Ask(context.Background(), "628111@s.whatsapp.net", "Budi", "Still there?")
	if err != nil {
		t.Fatalf("Ask 3 recovery failed: %v", err)
	}
	if ans3 != "Recovered with fresh session!" {
		t.Fatalf("unexpected answer 3: %q", ans3)
	}
	if got := state.GetConversation("628111@s.whatsapp.net"); got != "conv-456" {
		t.Fatalf("expected updated conversation conv-456, got %q", got)
	}
}

func TestAutoReplyRules(t *testing.T) {
	tmp := t.TempDir()
	state, err := NewStateStore(filepath.Join(tmp, "state.json"), true)
	if err != nil {
		t.Fatalf("NewStateStore: %v", err)
	}

	// Saved contact should auto-reply when AutoReplyContacts=true
	if !state.ShouldAutoReply("contact@s.whatsapp.net", true) {
		t.Fatal("expected saved contact to auto-reply")
	}
	// Unknown number should NOT auto-reply by default
	if state.ShouldAutoReply("stranger@s.whatsapp.net", false) {
		t.Fatal("expected non-contact not to auto-reply")
	}
	// Explicit per-chat mute overrides saved contact
	state.SetChatMode("contact@s.whatsapp.net", ChatModeMuted)
	if state.ShouldAutoReply("contact@s.whatsapp.net", true) {
		t.Fatal("expected muted contact not to auto-reply")
	}
	// Explicit per-chat enable allows non-contact
	state.SetChatMode("stranger@s.whatsapp.net", ChatModeEnabled)
	if !state.ShouldAutoReply("stranger@s.whatsapp.net", false) {
		t.Fatal("expected explicitly enabled chat to auto-reply")
	}
}

func TestAskWithImageAttachmentIncludesPathAndAddDir(t *testing.T) {
	tmp := t.TempDir()
	ws := filepath.Join(tmp, "ws")
	cfg := &config.Config{
		DataDir:          tmp,
		AgyEnabled:       true,
		AgyBinary:        "agy",
		AgyWorkspaceDir:  ws,
		AgySandbox:       true,
		AgyTimeout:       10 * time.Second,
		AgyMaxConcurrent: 1,
	}
	state, err := NewStateStore(filepath.Join(tmp, "state.json"), false)
	if err != nil {
		t.Fatal(err)
	}

	imgPath := filepath.Join(ws, "media", "mandarin.jpg")
	runner := &mockRunner{
		fn: func(_ int, args []string) ([]byte, []byte, error) {
			joined := strings.Join(args, " ")
			if !strings.Contains(joined, "--add-dir") {
				t.Fatalf("expected --add-dir flag in args: %v", args)
			}
			if !strings.Contains(joined, imgPath) {
				t.Fatalf("expected downloaded image path %q in prompt args: %v", imgPath, args)
			}
			return []byte(`{"conversation_id":"conv-img","status":"SUCCESS","response":"Itu gambar buah jeruk mandarin."}`), nil, nil
		},
	}

	bridge := NewBridgeWithRunner(cfg, state, runner)
	ans, err := bridge.AskWithAttachments(
		context.Background(),
		"628518@s.whatsapp.net",
		"Alfa",
		"ini gambar apa",
		[]Attachment{{Kind: "image", MIMEType: "image/jpeg", FilePath: imgPath}},
	)
	if err != nil {
		t.Fatalf("AskWithAttachments failed: %v", err)
	}
	if ans != "Itu gambar buah jeruk mandarin." {
		t.Fatalf("unexpected answer: %q", ans)
	}
}
