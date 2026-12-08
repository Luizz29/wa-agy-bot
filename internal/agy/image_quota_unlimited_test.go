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

func TestUnlimitedPhoneBypassesBridgeImageQuota(t *testing.T) {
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
	day := imageQuotaDay(time.Now())
	for i := 0; i < dailyImageLimit; i++ {
		if allowed, _ := state.ConsumeImageQuota("6285109530999@s.whatsapp.net", day, dailyImageLimit); !allowed {
			t.Fatal("failed to seed exhausted quota")
		}
	}
	cfg := &config.Config{
		AgyEnabled: true, AgyTimeout: 2 * time.Second, AgyMaxConcurrent: 1,
		AgyWorkspaceDir: workspace, LLMBaseURL: server.URL, LLMAPIKey: "test-key",
		LLMModel: "test-model", LLMProvider: "hermes-api",
	}
	bridge := NewBridgeWithRunner(cfg, state, nil)
	attachment := []Attachment{{Kind: "image", MIMEType: "image/png", FilePath: imagePath}}
	for i := 0; i < dailyImageLimit+1; i++ {
		reply, err := bridge.AskWithAttachments(context.Background(), "085109530999@s.whatsapp.net", "Owner", "Describe this", attachment)
		if err != nil || reply != "Analyzed." {
			t.Fatalf("image %d: reply=%q err=%v", i+1, reply, err)
		}
	}
	if got := requests.Load(); got != dailyImageLimit+1 {
		t.Fatalf("provider requests=%d, want %d", got, dailyImageLimit+1)
	}
}
