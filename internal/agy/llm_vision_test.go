package agy

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"wa-agy-bot/internal/config"
)

func TestAskLLMIncludesImageAsVisionContent(t *testing.T) {
	tmp := t.TempDir()
	imagePath := filepath.Join(tmp, "media", "photo.png")
	if err := os.MkdirAll(filepath.Dir(imagePath), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(imagePath, []byte("test image bytes"), 0600); err != nil {
		t.Fatal(err)
	}
	var sawImage bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/chat/completions" {
			t.Errorf("path=%s", r.URL.Path)
		}
		var body struct {
			Messages []struct {
				Role    string          `json:"role"`
				Content json.RawMessage `json:"content"`
			} `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		for _, msg := range body.Messages {
			if msg.Role == "user" && strings.Contains(string(msg.Content), "data:image/png;base64,") {
				sawImage = true
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"I see the image."}}]}`))
	}))
	defer server.Close()
	state, err := NewStateStore(filepath.Join(tmp, "state.json"), false)
	if err != nil {
		t.Fatal(err)
	}
	bridge := &Bridge{
		cfg:        &config.Config{AgyEnabled: true, AgyTimeout: time.Second, LLMBaseURL: server.URL, LLMAPIKey: "test-key", LLMModel: "test-model", AgySystemPreamble: "Be concise."},
		absWorkDir: tmp, state: state, history: make(map[string][]chatMsg),
	}
	got, err := bridge.askLLM(context.Background(), "user@s.whatsapp.net", "User", "What is in this photo?", []Attachment{{Kind: "image", MIMEType: "image/png", FilePath: imagePath}})
	if err != nil {
		t.Fatal(err)
	}
	if got != "I see the image." {
		t.Fatalf("reply=%q", got)
	}
	if !sawImage {
		t.Fatal("image data URL was not sent in the user message")
	}
}
