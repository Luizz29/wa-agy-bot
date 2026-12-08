package features

import (
	"context"

	"wa-agy-bot/internal/bot"
)

const (
	hamaNumber      = "6281236406190"
	hamaStickerText = "si hama datang, lari ada si hama"
)

// HamaTrigger replies with a custom text sticker whenever the target number
// sends any message in a group.
func HamaTrigger(config *SlotConfigStore) bot.TriggerFunc {
	return func(ctx context.Context, ic *bot.IncomingContext) (bool, error) {
		if ic == nil || ic.Event == nil {
			return false, nil
		}
		if ic.Event.Info.IsFromMe || !ic.Event.Info.IsGroup {
			return false, nil
		}
		// SenderJID is canonicalized by the router (LID -> phone JID), so the
		// User part is the plain phone number without device suffix.
		if ic.SenderJID.User != hamaNumber {
			return false, nil
		}
		if config == nil || !config.Current().HamaStickerEnabled {
			return false, nil
		}
		webpBytes, err := BuildTextBadgeStickerWebP(hamaStickerText)
		if err != nil {
			return false, err
		}
		if ic.Client == nil {
			return true, nil
		}
		return true, ic.Client.ReplySticker(ctx, ic.Event, webpBytes)
	}
}

// RegisterHamaFeature wires the hama sticker trigger into the router.
func RegisterHamaFeature(r *bot.Router, config *SlotConfigStore) {
	r.RegisterTrigger(HamaTrigger(config))
}
