package features

import (
	"bytes"
	"context"
	"path/filepath"
	"testing"

	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"golang.org/x/image/webp"

	"wa-agy-bot/internal/bot"
)

func hamaCtx(senderUser string, isGroup, fromMe bool) *bot.IncomingContext {
	return &bot.IncomingContext{
		SenderJID: types.NewJID(senderUser, types.DefaultUserServer),
		Event: &events.Message{
			Info: types.MessageInfo{
				MessageSource: types.MessageSource{IsGroup: isGroup, IsFromMe: fromMe},
			},
		},
	}
}

func hamaStore(t *testing.T, enabled bool) *SlotConfigStore {
	t.Helper()
	store, err := NewSlotConfigStore(filepath.Join(t.TempDir(), "slots.json"))
	if err != nil {
		t.Fatal(err)
	}
	cfg := store.Current()
	cfg.HamaStickerEnabled = enabled
	if err := writeSlotConfigAtomic(store.path, cfg); err != nil {
		t.Fatal(err)
	}
	return store
}

func TestHamaTriggerRespectsDashboardToggle(t *testing.T) {
	ctx := context.Background()
	target := hamaCtx("6281236406190", true, false)

	if handled, err := HamaTrigger(hamaStore(t, false))(ctx, target); err != nil || handled {
		t.Fatalf("disabled hama sticker must not trigger (handled=%v err=%v)", handled, err)
	}
	if handled, err := HamaTrigger(hamaStore(t, true))(ctx, target); err != nil || !handled {
		t.Fatalf("enabled hama sticker must trigger (handled=%v err=%v)", handled, err)
	}
}

func TestHamaTriggerOnlyTargetsGroupMessages(t *testing.T) {
	trig := HamaTrigger(hamaStore(t, true))
	ctx := context.Background()
	for _, tc := range []struct {
		name            string
		sender          string
		isGroup, fromMe bool
	}{
		{"other number in group", "6281111111111", true, false},
		{"target in private chat", "6281236406190", false, false},
		{"bot's own message", "6281236406190", true, true},
	} {
		handled, err := trig(ctx, hamaCtx(tc.sender, tc.isGroup, tc.fromMe))
		if err != nil || handled {
			t.Fatalf("%s must NOT trigger (handled=%v err=%v)", tc.name, handled, err)
		}
	}
}

func TestHamaTriggerNilSafety(t *testing.T) {
	trig := HamaTrigger(nil)
	if handled, _ := trig(context.Background(), nil); handled {
		t.Fatal("nil context must not trigger")
	}
	if handled, _ := trig(context.Background(), &bot.IncomingContext{}); handled {
		t.Fatal("context without event must not trigger")
	}
}

func TestHamaStickerTextRendersValidWebP(t *testing.T) {
	raw, err := BuildTextBadgeStickerWebP(hamaStickerText)
	if err != nil {
		t.Fatalf("render hama sticker: %v", err)
	}
	img, err := webp.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("sticker must be valid webp: %v", err)
	}
	if img.Bounds().Dx() != 512 || img.Bounds().Dy() != 512 {
		t.Fatalf("sticker must be 512x512, got %v", img.Bounds())
	}
}
