package features

import (
	"bytes"
	"context"
	"fmt"
	"image/png"
	"strings"

	"golang.org/x/image/webp"

	"wa-agy-bot/internal/bot"
)

// WebPToPNG converts raw WebP bytes (e.g. a WhatsApp sticker) into PNG bytes,
// preserving transparency.
func WebPToPNG(raw []byte) ([]byte, error) {
	img, err := webp.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("decode webp: %w", err)
	}
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		return nil, fmt.Errorf("encode png: %w", err)
	}
	return out.Bytes(), nil
}

// RegisterImageConvertFeatures adds `!image` (`!toimage`, `!img`): turn any
// sticker (or photo) back into a regular image, attached or swipe-replied.
func RegisterImageConvertFeatures(r *bot.Router, prefix string) {
	r.RegisterCommand(bot.Command{
		Name:        "image",
		Aliases:     []string{"toimage", "img", "unsticker"},
		Category:    "🎨 Creative & Sticker Studio",
		Usage:       fmt.Sprintf("%simage (attach or reply to a sticker/photo)", prefix),
		Description: "Convert a WhatsApp sticker back into a PNG image (photos pass through too)",
		Handler: func(ctx context.Context, ic *bot.IncomingContext) error {
			raw, mime, err := ic.Client.DownloadImageBytes(ctx, ic.Event)
			if err != nil {
				return ic.Reply(ctx, fmt.Sprintf(
					"🖼️ Reply `%simage` ke sebuah *sticker* (atau kirim sticker dengan caption `%simage`)!\n"+
						"💡 Foto juga bisa — akan dikirim ulang sebagai gambar biasa.",
					prefix, prefix,
				))
			}

			_ = ic.React(ctx, "🪄")
			outBytes, outMime := raw, mime
			if strings.Contains(strings.ToLower(mime), "webp") {
				outBytes, err = WebPToPNG(raw)
				if err != nil {
					return ic.Reply(ctx, "⚠️ Sticker ini tidak bisa dibaca (mungkin sticker animasi). Coba sticker diam ya!")
				}
				outMime = "image/png"
			}
			return ic.Client.ReplyImage(ctx, ic.Event, outBytes, outMime, "🪄 Sticker berhasil diubah jadi gambar!")
		},
	})
}
