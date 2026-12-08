package agy

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"wa-agy-bot/internal/config"
)

func TestFourthImageIsNotSentForProcessing(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"Analyzed."}}]}`))
	}))
	defer server.Close()

	workspace := t.TempDir()
	imagePath := filepath.Join(workspace, "media", "photo.png")
	if err := os.MkdirAll(filepath.Dir(imagePath), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(imagePath, []byte("image"), 0600); err != nil {
		t.Fatal(err)
	}
	state, err := NewStateStore(filepath.Join(workspace, "state.json"), false)
	if err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{
		AgyEnabled: true, AgyTimeout: 2 * time.Second, AgyMaxConcurrent: 1,
		AgyWorkspaceDir: workspace, AgySystemPreamble: "Be concise.",
		LLMBaseURL: server.URL, LLMAPIKey: "test-key", LLMModel: "test-model", LLMProvider: "hermes-api",
	}
	bridge := NewBridgeWithRunner(cfg, state, nil)
	attachment := []Attachment{{Kind: "image", MIMEType: "image/png", FilePath: imagePath}}

	for i := 1; i <= dailyImageLimit; i++ {
		reply, err := bridge.AskWithAttachments(context.Background(), "628111222333@s.whatsapp.net", "Tester", "Describe this", attachment)
		if err != nil || reply != "Analyzed." {
			t.Fatalf("image %d: reply=%q err=%v", i, reply, err)
		}
	}
	reply, err := bridge.AskWithAttachments(context.Background(), "628111222333@s.whatsapp.net", "Tester", "Describe this", attachment)
	if err != nil {
		t.Fatal(err)
	}
	if reply != imageQuotaBlockedText {
		t.Fatalf("fourth image reply=%q", reply)
	}
	if got := requests.Load(); got != dailyImageLimit {
		t.Fatalf("provider requests=%d, want %d", got, dailyImageLimit)
	}
}
