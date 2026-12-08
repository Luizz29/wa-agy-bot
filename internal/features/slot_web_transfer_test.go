package features

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"testing"
)

func TestWalletMigrationPostsStableIdempotentRequest(t *testing.T) {
	var mu sync.Mutex
	var requests []slotTransferPayload
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Slots-Internal-Token") != "test-internal-token-0123456789abcdef" {
			http.Error(w, "unauthorized", http.StatusForbidden)
			return
		}
		var payload slotTransferPayload
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		mu.Lock()
		requests = append(requests, payload)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer server.Close()
	oldEndpoint := slotWebTransferEndpoint
	slotWebTransferEndpoint = server.URL
	defer func() { slotWebTransferEndpoint = oldEndpoint }()
	t.Setenv("SLOTS_INTERNAL_TOKEN", "test-internal-token-0123456789abcdef")

	store, err := NewSocialStore(filepath.Join(t.TempDir(), "social.json"))
	if err != nil {
		t.Fatal(err)
	}
	account, ok := slotWebAccountForPhone("6281236406190")
	if !ok {
		t.Fatal("expected mapped account")
	}
	jid := "6281236406190@s.whatsapp.net"
	if err := migrateSlotWalletToWeb(context.Background(), store, jid, account.Phone, "Bendo", account, 50); err != nil {
		t.Fatalf("migration attempt: %v", err)
	}
	if got := store.GetProfile(jid, "Bendo").Coins; got != 150 {
		t.Fatalf("source wallet after partial transfer = %d, want 150", got)
	}
	if store.WebWalletMigrated(jid) {
		t.Fatal("partial transfer must not lock the remaining bot wallet")
	}
	mu.Lock()
	defer mu.Unlock()
	if len(requests) != 1 || requests[0].Amount != 50 || requests[0].Username != "bendo" || requests[0].Phone != account.Phone {
		t.Fatalf("unexpected transfer requests: %+v", requests)
	}
}
