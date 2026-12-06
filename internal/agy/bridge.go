package agy

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"wa-agy-bot/internal/config"
)

// Attachment describes a downloaded WhatsApp media file stored inside AgyWorkspaceDir.
type Attachment struct {
	Kind     string // e.g. "image", "sticker", "document", "audio", "video"
	MIMEType string
	FilePath string // Absolute path on disk inside AgyWorkspaceDir
}

// Envelope mirrors `agy -p ... --output-format json`.
type Envelope struct {
	ConversationID  string  `json:"conversation_id"`
	Status          string  `json:"status"`
	Response        string  `json:"response"`
	Error           string  `json:"error"`
	DurationSeconds float64 `json:"duration_seconds"`
	NumTurns        int     `json:"num_turns"`
}

// Runner executes prompts against the local Antigravity CLI (`agy`) and tracks
// per-sender multi-turn conversations.
type Runner interface {
	Run(ctx context.Context, args []string, workDir string) ([]byte, []byte, error)
}

type execRunner struct {
	binary string
}

func (r execRunner) Run(ctx context.Context, args []string, workDir string) ([]byte, []byte, error) {
	cmd := exec.CommandContext(ctx, r.binary, args...)
	cmd.Dir = workDir
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	return stdout.Bytes(), stderr.Bytes(), err
}

// ErrBusy means the sender already has too many requests waiting.
var ErrBusy = errors.New("too many pending requests")

// Bridge manages communication between WhatsApp users and `agy`.
type Bridge struct {
	cfg        *config.Config
	absWorkDir string
	state      *StateStore
	runner     Runner
	sem        chan struct{}
	locksMu    sync.Mutex
	senderLock map[string]*sync.Mutex
	pending    map[string]int // in-flight + queued requests per sender
	histMu     sync.Mutex
	history    map[string][]chatMsg
}

// NewBridge creates an Antigravity CLI bridge and prepares its workspace & state store.
func NewBridge(cfg *config.Config) (*Bridge, error) {
	absWS, err := filepath.Abs(cfg.AgyWorkspaceDir)
	if err != nil {
		return nil, fmt.Errorf("resolve agy workspace path: %w", err)
	}
	if err := os.MkdirAll(filepath.Join(absWS, "media"), 0o755); err != nil {
		return nil, fmt.Errorf("create agy workspace: %w", err)
	}
	statePath := filepath.Join(cfg.DataDir, "agy_state.json")
	state, err := NewStateStore(statePath, cfg.AgyAutoReplyContacts)
	if err != nil {
		return nil, fmt.Errorf("init agy state store: %w", err)
	}

	return &Bridge{
		cfg:        cfg,
		absWorkDir: absWS,
		state:      state,
		runner:     execRunner{binary: cfg.AgyBinary},
		sem:        make(chan struct{}, cfg.AgyMaxConcurrent),
		senderLock: make(map[string]*sync.Mutex),
		history:    make(map[string][]chatMsg),
		pending:    make(map[string]int),
	}, nil
}

// NewBridgeWithRunner is used in tests to inject a mock CLI runner.
func NewBridgeWithRunner(cfg *config.Config, state *StateStore, runner Runner) *Bridge {
	maxConc := cfg.AgyMaxConcurrent
	if maxConc < 1 {
		maxConc = 1
	}
	absWS, err := filepath.Abs(cfg.AgyWorkspaceDir)
	if err != nil {
		absWS = cfg.AgyWorkspaceDir
	}
	return &Bridge{
		cfg:        cfg,
		absWorkDir: absWS,
		state:      state,
		runner:     runner,
		sem:        make(chan struct{}, maxConc),
		senderLock: make(map[string]*sync.Mutex),
		history:    make(map[string][]chatMsg),
		pending:    make(map[string]int),
	}
}

func (b *Bridge) State() *StateStore {
	return b.state
}

func (b *Bridge) WorkspaceDir() string {
	return b.absWorkDir
}

// Ask sends a text-only WhatsApp message to `agy` and returns the reply.
func (b *Bridge) Ask(ctx context.Context, senderKey, senderName, message string) (string, error) {
	return b.AskWithAttachments(ctx, senderKey, senderName, message, nil)
}

// AskWithAttachments sends a WhatsApp message (and optional downloaded media files such as
// images, PDFs, audio, or video) to `agy`, preserving per-sender conversation memory.
func (b *Bridge) AskWithAttachments(
	ctx context.Context,
	senderKey, senderName, message string,
	attachments []Attachment,
) (string, error) {
	if !b.cfg.AgyEnabled {
		return "", errors.New("agy integration is disabled in configuration")
	}
	message = strings.TrimSpace(message)
	if message == "" && len(attachments) == 0 {
		return "", errors.New("empty prompt")
	}
	if message == "" && len(attachments) > 0 {
		message = "Deloken lampiran iki terus jelasno isine sing ringkes nganggo Basa Jawa khas Malangan (Arekan Malang + Boso Walikan sing natural)."
	}

	// Spam guard: allow at most AgyMaxPending requests (running + queued) per sender; extras are dropped.
	maxPending := b.cfg.AgyMaxPending
	if maxPending < 1 {
		maxPending = 2
	}
	b.locksMu.Lock()
	if b.pending[senderKey] >= maxPending {
		b.locksMu.Unlock()
		return "", ErrBusy
	}
	b.pending[senderKey]++
	b.locksMu.Unlock()
	defer func() {
		b.locksMu.Lock()
		if b.pending[senderKey]--; b.pending[senderKey] <= 0 {
			delete(b.pending, senderKey)
		}
		b.locksMu.Unlock()
	}()

	// Serialize turns per sender so rapid messages share conversation history cleanly.
	uLock := b.lockForSender(senderKey)
	uLock.Lock()
	defer uLock.Unlock()

	// Bound total concurrent `agy` processes on the host.
	select {
	case b.sem <- struct{}{}:
		defer func() { <-b.sem }()
	case <-ctx.Done():
		return "", ctx.Err()
	}

	if b.cfg.LLMBaseURL != "" {
		return b.askLLM(ctx, senderKey, senderName, message, attachments)
	}

	convID := b.state.GetConversation(senderKey)
	reply, newConvID, err := b.invokeOnce(ctx, convID, senderName, message, attachments)
	if err != nil && convID != "" {
		// Self-heal if a stored conversation ID became stale or invalid.
		b.state.SetConversation(senderKey, "")
		reply, newConvID, err = b.invokeOnce(ctx, "", senderName, message, attachments)
	}
	if err != nil {
		return "", err
	}

	if newConvID != "" {
		b.state.SetConversation(senderKey, newConvID)
	}
	return reply, nil
}

func (b *Bridge) invokeOnce(
	parentCtx context.Context,
	convID, senderName, message string,
	attachments []Attachment,
) (string, string, error) {
	timeout := b.cfg.AgyTimeout
	if timeout <= 0 {
		timeout = 120 * time.Second
	}
	ctx, cancel := context.WithTimeout(parentCtx, timeout)
	defer cancel()

	prompt := b.buildPrompt(convID == "", senderName, message, attachments)
	args := b.buildArgs(convID, prompt)

	stdout, stderr, err := b.runner.Run(ctx, args, b.absWorkDir)
	env, parseErr := ParseOutput(stdout)
	if err != nil {
		if parseErr == nil && strings.TrimSpace(env.Error) != "" {
			return "", "", fmt.Errorf("agy error: %s", strings.TrimSpace(env.Error))
		}
		errDetail := strings.TrimSpace(string(stderr))
		if errDetail == "" {
			errDetail = strings.TrimSpace(string(stdout))
		}
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return "", "", fmt.Errorf("agy timed out after %s", timeout)
		}
		if errDetail != "" {
			return "", "", fmt.Errorf("agy exited with error: %w (%s)", err, truncate(errDetail, 300))
		}
		return "", "", fmt.Errorf("agy execution failed: %w", err)
	}

	if parseErr != nil {
		return "", "", parseErr
	}
	reply := strings.TrimSpace(env.Response)
	if reply == "" {
		reply = "(waduh sam, agy kadit ngekeki balesan)"
	}
	return reply, strings.TrimSpace(env.ConversationID), nil
}

func (b *Bridge) buildPrompt(_ bool, senderName, message string, attachments []Attachment) string {
	name := strings.TrimSpace(senderName)
	if name == "" {
		name = "Nawak WhatsApp"
	}

	var sb strings.Builder
	if strings.TrimSpace(b.cfg.AgySystemPreamble) != "" {
		sb.WriteString("[System Instructions]\n")
		sb.WriteString(strings.TrimSpace(b.cfg.AgySystemPreamble))
		sb.WriteString("\n\n")
	}

	if len(attachments) > 0 {
		sb.WriteString("[Attached WhatsApp Media — MUST call `read_file` on the exact file path(s) below to view/inspect before answering, then reply in Basa Jawa Malangan]\n")
		for _, att := range attachments {
			sb.WriteString(fmt.Sprintf("- %s (%s): %s\n", att.Kind, att.MIMEType, att.FilePath))
		}
		sb.WriteString("\n")
	}

	sb.WriteString(fmt.Sprintf("[WhatsApp Message from %s]\n%s", name, message))
	return sb.String()
}

func (b *Bridge) buildArgs(convID, prompt string) []string {
	args := []string{
		"--output-format", "json",
		"--disable-slash-commands",
	}
	if b.absWorkDir != "" {
		args = append(args, "--add-dir", b.absWorkDir)
	}
	if b.cfg.AgySandbox {
		args = append(args, "--sandbox")
	}
	if b.cfg.AgyModel != "" {
		args = append(args, "--model", b.cfg.AgyModel)
	}
	if b.cfg.AgyEffort != "" {
		args = append(args, "--effort", b.cfg.AgyEffort)
	}
	if convID != "" {
		args = append(args, "--conversation", convID)
	}
	args = append(args, "-p", prompt)
	return args
}

// ParseOutput extracts the structured JSON envelope (or falls back to plain text)
// from `agy --output-format json` stdout.
func ParseOutput(raw []byte) (Envelope, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return Envelope{}, errors.New("agy returned empty stdout")
	}

	var env Envelope
	if err := json.Unmarshal(trimmed, &env); err == nil && (env.Response != "" || env.ConversationID != "" || env.Status != "") {
		return env, nil
	}

	// If stdout contains informational lines before the JSON envelope, locate the JSON object.
	for i := bytes.IndexByte(trimmed, '{'); i >= 0; {
		candidate := trimmed[i:]
		if err := json.Unmarshal(candidate, &env); err == nil && (env.Response != "" || env.ConversationID != "" || env.Status != "") {
			return env, nil
		}
		next := bytes.IndexByte(candidate[1:], '{')
		if next < 0 {
			break
		}
		i += 1 + next
	}

	// Graceful fallback if CLI emitted plain text.
	return Envelope{
		Status:   "TEXT_FALLBACK",
		Response: string(trimmed),
	}, nil
}

func (b *Bridge) lockForSender(senderKey string) *sync.Mutex {
	b.locksMu.Lock()
	defer b.locksMu.Unlock()
	m, ok := b.senderLock[senderKey]
	if !ok {
		m = &sync.Mutex{}
		b.senderLock[senderKey] = m
	}
	return m
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max] + "..."
}
