package agy

import (
	"path/filepath"
	"testing"
)

func TestImageQuotaAllowsThreeAndPersistsCount(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	store, err := NewStateStore(path, false)
	if err != nil {
		t.Fatal(err)
	}
	for want := 1; want <= dailyImageLimit; want++ {
		allowed, used := store.ConsumeImageQuota("628111222333@s.whatsapp.net", "2026-11-24", dailyImageLimit)
		if !allowed || used != want {
			t.Fatalf("attempt %d: allowed=%v used=%d", want, allowed, used)
		}
	}
	allowed, used := store.ConsumeImageQuota("628111222333@s.whatsapp.net", "2026-11-24", dailyImageLimit)
	if allowed || used != dailyImageLimit {
		t.Fatalf("fourth attempt: allowed=%v used=%d", allowed, used)
	}

	reloaded, err := NewStateStore(path, false)
	if err != nil {
		t.Fatal(err)
	}
	allowed, used = reloaded.ConsumeImageQuota("628111222333@s.whatsapp.net", "2026-11-24", dailyImageLimit)
	if allowed || used != dailyImageLimit {
		t.Fatalf("after reload: allowed=%v used=%d", allowed, used)
	}
	allowed, used = reloaded.ConsumeImageQuota("628111222333@s.whatsapp.net", "2026-11-25", dailyImageLimit)
	if !allowed || used != 1 {
		t.Fatalf("new day: allowed=%v used=%d", allowed, used)
	}
}

func TestImageQuotaIsPerSender(t *testing.T) {
	store, err := NewStateStore(filepath.Join(t.TempDir(), "state.json"), false)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < dailyImageLimit; i++ {
		store.ConsumeImageQuota("628111222333@s.whatsapp.net", "2026-11-24", dailyImageLimit)
	}
	allowed, used := store.ConsumeImageQuota("628111222334@s.whatsapp.net", "2026-11-24", dailyImageLimit)
	if !allowed || used != 1 {
		t.Fatalf("other sender: allowed=%v used=%d", allowed, used)
	}
}
