package agy

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

const llmMaxHistory = 20 // messages kept per sender

type chatMsg struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// askLLM answers via an OpenAI-compatible /chat/completions endpoint.
// History lives in memory; state conversation ID "llm" marks an active session so `!reset` clears it.
func (b *Bridge) askLLM(ctx context.Context, senderKey, senderName, message string, atts []Attachment) (string, error) {
	if b.state.GetConversation(senderKey) == "" {
		b.histMu.Lock()
		delete(b.history, senderKey)
		b.histMu.Unlock()
	}

	if len(atts) > 0 { // shortcut: text only, media not sent to LLM; upgrade by sending images as image_url parts
		message += "\n(Ada lampiran media, tapi ora iso diwoco.)"
	}
	name := strings.TrimSpace(senderName)
	if name == "" {
		name = "Nawak WhatsApp"
	}

	b.histMu.Lock()
	hist := append(b.history[senderKey], chatMsg{"user", fmt.Sprintf("[%s] %s", name, message)})
	b.histMu.Unlock()

	msgs := make([]chatMsg, 0, len(hist)+1)
	if p := strings.TrimSpace(b.cfg.AgySystemPreamble); p != "" {
		msgs = append(msgs, chatMsg{"system", p})
	}
	msgs = append(msgs, hist...)

	timeout := b.cfg.AgyTimeout
	if timeout <= 0 {
		timeout = 120e9
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	body, _ := json.Marshal(map[string]any{"model": b.cfg.LLMModel, "messages": msgs})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		strings.TrimRight(b.cfg.LLMBaseURL, "/")+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+b.cfg.LLMAPIKey)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("llm request failed: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("llm HTTP %d: %s", resp.StatusCode, truncate(strings.TrimSpace(string(raw)), 300))
	}

	var out struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(raw, &out); err != nil || len(out.Choices) == 0 {
		return "", fmt.Errorf("llm bad response: %s", truncate(string(raw), 300))
	}
	reply := strings.TrimSpace(out.Choices[0].Message.Content)
	if reply == "" {
		reply = "(waduh sam, AI kadit ngekeki balesan)"
	}

	hist = append(hist, chatMsg{"assistant", reply})
	if len(hist) > llmMaxHistory {
		hist = hist[len(hist)-llmMaxHistory:]
	}
	b.histMu.Lock()
	b.history[senderKey] = hist
	b.histMu.Unlock()
	b.state.SetConversation(senderKey, "llm")
	return reply, nil
}
