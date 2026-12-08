package agy

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

const llmMaxHistory = 20 // messages kept per sender

// parseLLMReply extracts the first choice's content from a /chat/completions
// body. It decodes only the first JSON value because some proxies append an
// SSE trailer ("data: [DONE]") after an otherwise valid non-streamed body.
func parseLLMReply(raw []byte) (string, error) {
	var out struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.NewDecoder(bytes.NewReader(raw)).Decode(&out); err != nil || len(out.Choices) == 0 {
		return "", fmt.Errorf("llm bad response: %s", truncate(string(raw), 300))
	}
	return strings.TrimSpace(out.Choices[0].Message.Content), nil
}

type chatMsg struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

func hermesImageDataURL(atts []Attachment, imagePath string) (string, error) {
	if imagePath == "" {
		return "", nil
	}
	data, err := os.ReadFile(imagePath)
	if err != nil {
		return "", fmt.Errorf("read attached image: %w", err)
	}
	if len(data) > 4<<20 {
		return "", fmt.Errorf("attached image exceeds the 4 MiB analysis limit")
	}
	contentType := ""
	for _, attachment := range atts {
		abs, absErr := filepath.Abs(attachment.FilePath)
		if absErr == nil && abs == imagePath {
			contentType = strings.TrimSpace(strings.Split(attachment.MIMEType, ";")[0])
			break
		}
	}
	if !strings.HasPrefix(strings.ToLower(contentType), "image/") {
		contentType = mime.TypeByExtension(filepath.Ext(imagePath))
	}
	if !strings.HasPrefix(strings.ToLower(contentType), "image/") {
		return "", fmt.Errorf("unsupported image content type")
	}
	return "data:" + contentType + ";base64," + base64.StdEncoding.EncodeToString(data), nil
}

// askLLM answers via an OpenAI-compatible /chat/completions endpoint.
// History lives in memory; state conversation ID "llm" marks an active session so `!reset` clears it.
func (b *Bridge) askLLM(ctx context.Context, senderKey, senderName, message string, atts []Attachment) (string, error) {
	if b.state.GetConversation(senderKey) == "" {
		b.histMu.Lock()
		delete(b.history, senderKey)
		b.histMu.Unlock()
	}

	imagePath := hermesImagePath(atts, b.absWorkDir)
	imageURL, err := hermesImageDataURL(atts, imagePath)
	if err != nil {
		return "", err
	}
	if len(atts) > 0 && imagePath == "" {
		message += "\n(Lampiran ini belum didukung untuk dianalisis.)"
	} else if imagePath != "" {
		message += "\n[Gambar dilampirkan untuk dianalisis.]"
	}
	name := strings.TrimSpace(senderName)
	if name == "" {
		name = "Pengguna WhatsApp"
	}

	b.histMu.Lock()
	hist := append(b.history[senderKey], chatMsg{"user", fmt.Sprintf("[%s] %s", name, message)})
	b.histMu.Unlock()

	msgs := make([]map[string]any, 0, len(hist)+1)
	if p := strings.TrimSpace(b.cfg.AgySystemPreamble); p != "" {
		msgs = append(msgs, map[string]any{"role": "system", "content": p})
	}
	for i, item := range hist {
		var content any = item.Content
		if i == len(hist)-1 && item.Role == "user" && imageURL != "" {
			content = []any{
				map[string]any{"type": "text", "text": item.Content},
				map[string]any{"type": "image_url", "image_url": map[string]string{"url": imageURL}},
			}
		}
		msgs = append(msgs, map[string]any{"role": item.Role, "content": content})
	}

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

	reply, err := parseLLMReply(raw)
	if err != nil {
		return "", err
	}
	if reply == "" {
		reply = "(Waduh, AI belum ngasih balasan.)"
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
