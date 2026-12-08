package features

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"strings"

	"github.com/HugoSmits86/nativewebp"
	"golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"
	_ "golang.org/x/image/webp"

	"wa-agy-bot/internal/bot"
)

const stickerSize = 512

// RegisterStickerFeatures adds `!sticker` (`!s`) and `!textsticker` (`!ts`) in pure Go!
func RegisterStickerFeatures(r *bot.Router, prefix string) {
	registerAudioStickerCommand(r, prefix)
	r.RegisterCommand(bot.Command{
		Name:        "sticker",
		Aliases:     []string{"s", "stiker"},
		Category:    "🎨 Creative & Sticker Studio",
		Usage:       fmt.Sprintf("%ssticker [TOP TEXT | BOTTOM TEXT] (attach or reply to an image)", prefix),
		Description: "Convert any photo into a 512x512 WhatsApp Sticker (with optional meme text!)",
		Handler: func(ctx context.Context, ic *bot.IncomingContext) error {
			imgBytes, _, err := ic.Client.DownloadImageBytes(ctx, ic.Event)
			if err != nil {
				return ic.Reply(ctx, fmt.Sprintf(
					"🖼️ Attach a photo with caption `%ssticker` (or swipe-reply `%ss` to any photo)!\n"+
						"💡 Meme mode: `%ssticker WHEN CODE COMPILES | FIRST TRY`",
					prefix, prefix, prefix,
				))
			}

			_ = ic.React(ctx, "✨")
			topText, bottomText := parseMemeCaptions(ic.RawArgs)
			webpData, err := BuildImageStickerWebP(imgBytes, topText, bottomText)
			if err != nil {
				return fmt.Errorf("create sticker: %w", err)
			}
			return ic.Client.ReplySticker(ctx, ic.Event, webpData)
		},
	})

	r.RegisterCommand(bot.Command{
		Name:        "textsticker",
		Aliases:     []string{"ts", "badge"},
		Category:    "🎨 Creative & Sticker Studio",
		Usage:       fmt.Sprintf("%stextsticker <your text>", prefix),
		Description: "Generate a custom neon badge WhatsApp Sticker directly from text",
		Handler: func(ctx context.Context, ic *bot.IncomingContext) error {
			txt := strings.TrimSpace(ic.RawArgs)
			if txt == "" {
				return ic.Reply(ctx, fmt.Sprintf("Usage: `%stextsticker LAGI DEPLOY JANGAN DIGANGGU`", prefix))
			}
			_ = ic.React(ctx, "🎨")
			webpData, err := BuildTextBadgeStickerWebP(txt)
			if err != nil {
				return fmt.Errorf("generate text sticker: %w", err)
			}
			return ic.Client.ReplySticker(ctx, ic.Event, webpData)
		},
	})
}

func parseMemeCaptions(raw string) (top, bottom string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", ""
	}
	if strings.Contains(raw, "|") {
		parts := strings.SplitN(raw, "|", 2)
		return strings.ToUpper(strings.TrimSpace(parts[0])), strings.ToUpper(strings.TrimSpace(parts[1]))
	}
	return "", strings.ToUpper(raw)
}

// BuildImageStickerWebP scales an arbitrary image into a 512x512 transparent WebP canvas
// and optionally overlays outlined meme captions.
func BuildImageStickerWebP(rawImg []byte, topText, bottomText string) ([]byte, error) {
	src, _, err := image.Decode(bytes.NewReader(rawImg))
	if err != nil {
		return nil, fmt.Errorf("decode image: %w", err)
	}

	canvas := image.NewNRGBA(image.Rect(0, 0, stickerSize, stickerSize))
	bounds := src.Bounds()
	sw, sh := bounds.Dx(), bounds.Dy()
	if sw <= 0 || sh <= 0 {
		return nil, fmt.Errorf("invalid image dimensions")
	}

	scale := math.Min(float64(stickerSize)/float64(sw), float64(stickerSize)/float64(sh))
	dw := int(math.Round(float64(sw) * scale))
	dh := int(math.Round(float64(sh) * scale))
	ox := (stickerSize - dw) / 2
	oy := (stickerSize - dh) / 2

	dstRect := image.Rect(ox, oy, ox+dw, oy+dh)
	draw.CatmullRom.Scale(canvas, dstRect, src, bounds, draw.Over, nil)

	if topText != "" {
		lines := wrapStickerLines(topText, 16)
		drawScaledTextLines(canvas, lines, 24, 4)
	}
	if bottomText != "" {
		lines := wrapStickerLines(bottomText, 16)
		lineH := 15 * 4
		startY := stickerSize - 20 - len(lines)*lineH
		if startY < stickerSize/2 {
			startY = stickerSize / 2
		}
		drawScaledTextLines(canvas, lines, startY, 4)
	}

	var out bytes.Buffer
	if err := nativewebp.Encode(&out, canvas, nil); err != nil {
		return nil, fmt.Errorf("encode webp: %w", err)
	}
	return out.Bytes(), nil
}

// BuildTextBadgeStickerWebP renders a stylized rounded gradient card with bold centered text.
func BuildTextBadgeStickerWebP(text string) ([]byte, error) {
	canvas := image.NewNRGBA(image.Rect(0, 0, stickerSize, stickerSize))

	const pad = 28
	const radius = 56
	for y := pad; y < stickerSize-pad; y++ {
		for x := pad; x < stickerSize-pad; x++ {
			if !insideRoundedRect(x, y, pad, pad, stickerSize-pad, stickerSize-pad, radius) {
				continue
			}
			// Vibrant diagonal gradient (indigo -> magenta -> electric blue border)
			t := float64((x-pad)+(y-pad)) / float64(2*(stickerSize-2*pad))
			isBorder := !insideRoundedRect(x, y, pad+8, pad+8, stickerSize-pad-8, stickerSize-pad-8, radius-6)
			if isBorder {
				canvas.SetNRGBA(x, y, color.NRGBA{R: 0, G: 240, B: 255, A: 255})
			} else {
				r := uint8(35 + 150*t)
				g := uint8(20 + 40*(1-t))
				b := uint8(110 + 130*(1-t))
				canvas.SetNRGBA(x, y, color.NRGBA{R: r, G: g, B: b, A: 245})
			}
		}
	}

	lines := wrapStickerLines(strings.ToUpper(text), 13)
	if len(lines) > 6 {
		lines = lines[:6]
	}
	scale := 4
	if len(lines) >= 5 {
		scale = 3
	}
	lineH := 16 * scale
	totalH := len(lines) * lineH
	startY := (stickerSize - totalH) / 2
	drawScaledTextLines(canvas, lines, startY, scale)

	var out bytes.Buffer
	if err := nativewebp.Encode(&out, canvas, nil); err != nil {
		return nil, fmt.Errorf("encode webp: %w", err)
	}
	return out.Bytes(), nil
}

func insideRoundedRect(x, y, x0, y0, x1, y1, r int) bool {
	cx := clampInt(x, x0+r, x1-r-1)
	cy := clampInt(y, y0+r, y1-r-1)
	dx := x - cx
	dy := y - cy
	return dx*dx+dy*dy <= r*r
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func wrapStickerLines(s string, maxChars int) []string {
	words := strings.Fields(s)
	if len(words) == 0 {
		return nil
	}
	var lines []string
	curr := ""
	for _, w := range words {
		for len(w) > maxChars {
			if curr != "" {
				lines = append(lines, curr)
				curr = ""
			}
			lines = append(lines, w[:maxChars])
			w = w[maxChars:]
		}
		if curr == "" {
			curr = w
		} else if len(curr)+1+len(w) <= maxChars {
			curr += " " + w
		} else {
			lines = append(lines, curr)
			curr = w
		}
	}
	if curr != "" {
		lines = append(lines, curr)
	}
	return lines
}

// drawScaledTextLines renders crisp outlined bitmap text upscaled by `scale` onto dst.
func drawScaledTextLines(dst *image.NRGBA, lines []string, startY, scale int) {
	face := basicfont.Face7x13
	for i, line := range lines {
		// Render 1x mask
		w1 := len(line)*7 + 4
		h1 := 16
		mask := image.NewAlpha(image.Rect(0, 0, w1, h1))
		d := &font.Drawer{
			Dst:  mask,
			Src:  image.White,
			Face: face,
			Dot:  fixed.P(2, 13),
		}
		d.DrawString(line)

		scaledW := w1 * scale
		ox := (stickerSize - scaledW) / 2
		oy := startY + i*(15*scale)

		// First pass: thick black outline around every filled pixel
		outline := scale
		for my := 0; my < h1; my++ {
			for mx := 0; mx < w1; mx++ {
				if mask.AlphaAt(mx, my).A == 0 {
					continue
				}
				bx := ox + mx*scale
				by := oy + my*scale
				fillRect(dst, bx-outline, by-outline, scale+2*outline, scale+2*outline, color.NRGBA{R: 10, G: 10, B: 15, A: 255})
			}
		}
		// Second pass: bright white foreground
		for my := 0; my < h1; my++ {
			for mx := 0; mx < w1; mx++ {
				if mask.AlphaAt(mx, my).A == 0 {
					continue
				}
				bx := ox + mx*scale
				by := oy + my*scale
				fillRect(dst, bx, by, scale, scale, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
			}
		}
	}
}

func fillRect(dst *image.NRGBA, x0, y0, w, h int, c color.NRGBA) {
	b := dst.Bounds()
	for y := y0; y < y0+h; y++ {
		if y < b.Min.Y || y >= b.Max.Y {
			continue
		}
		for x := x0; x < x0+w; x++ {
			if x < b.Min.X || x >= b.Max.X {
				continue
			}
			dst.SetNRGBA(x, y, c)
		}
	}
}
