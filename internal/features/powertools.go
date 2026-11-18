package features

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"rsc.io/qr"

	"wa-agy-bot/internal/agy"
	"wa-agy-bot/internal/bot"
)

var htmlTitleRe = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)

// RegisterPowerTools wires `!poll`, `!aipoll`, `!tldr`, `!qr`, and `!pingurl` into the router.
func RegisterPowerTools(r *bot.Router, bridge *agy.Bridge, prefix string) {
	// 1. Native Interactive WhatsApp Poll (`!poll`)
	r.RegisterCommand(bot.Command{
		Name:        "poll",
		Category:    "🚀 Power Tools & AI Automations",
		Usage:       fmt.Sprintf("%spoll <Question> | <Option 1> | <Option 2> [| Option 3...]", prefix),
		Description: "Create a native clickable WhatsApp Poll in the chat",
		Handler: func(ctx context.Context, ic *bot.IncomingContext) error {
			parts := strings.Split(ic.RawArgs, "|")
			var cleaned []string
			for _, p := range parts {
				if s := strings.TrimSpace(p); s != "" {
					cleaned = append(cleaned, s)
				}
			}
			if len(cleaned) < 3 {
				return ic.Reply(ctx, fmt.Sprintf(
					"Usage: `%spoll Question | Option 1 | Option 2 | Option 3`\n"+
						"Example: `%spoll Makan siang di mana? | Padang | Ramen | Ayam Geprek`",
					prefix, prefix,
				))
			}
			question := cleaned[0]
			options := cleaned[1:]
			if len(options) > 12 {
				options = options[:12]
			}
			return ic.Client.SendPoll(ctx, ic.Event.Info.Chat, question, options, 1)
		},
	})

	// 2. AI-Generated Interactive WhatsApp Poll (`!aipoll <topic>`)
	r.RegisterCommand(bot.Command{
		Name:        "aipoll",
		Category:    "🚀 Power Tools & AI Automations",
		Usage:       fmt.Sprintf("%saipoll <topic>", prefix),
		Description: "Have Antigravity (agy) brainstorm a topic and post a clickable WhatsApp Poll",
		Handler: func(ctx context.Context, ic *bot.IncomingContext) error {
			topic := strings.TrimSpace(ic.RawArgs)
			if topic == "" {
				return ic.Reply(ctx, fmt.Sprintf("Usage: `%saipoll <topic>`\nExample: `%saipoll ide outing kantor akhir pekan`", prefix, prefix))
			}
			_ = ic.React(ctx, "📊")
			return ic.Client.WithTyping(ctx, ic.Event.Info.Chat, func() error {
				prompt := fmt.Sprintf(
					"Create an engaging WhatsApp poll for this topic: %q. "+
						"Respond with ONLY raw JSON (no markdown fences) in this exact format: "+
						`{"question":"...","options":["opt1","opt2","opt3","opt4","opt5"]}`,
					topic,
				)
				raw, err := bridge.Ask(ctx, "aipoll:"+ic.SenderJID.String(), ic.SenderName, prompt)
				if err != nil {
					return err
				}
				question, options, err := parseAIPollJSON(raw)
				if err != nil {
					return fmt.Errorf("parse AI poll options: %w", err)
				}
				return ic.Client.SendPoll(ctx, ic.Event.Info.Chat, question, options, 1)
			})
		},
	})

	// 3. AI Group / Chat Catch-Up Summarizer (`!tldr [count]`)
	r.RegisterCommand(bot.Command{
		Name:        "tldr",
		Aliases:     []string{"summary", "ringkas"},
		Category:    "🚀 Power Tools & AI Automations",
		Usage:       fmt.Sprintf("%stldr [message_count]", prefix),
		Description: "Summarize the last N chat messages using Antigravity (agy)",
		Handler: func(ctx context.Context, ic *bot.IncomingContext) error {
			limit := 30
			if len(ic.Args) >= 1 {
				if n, err := strconv.Atoi(ic.Args[0]); err == nil && n >= 3 && n <= 100 {
					limit = n
				}
			}
			msgs := ic.Client.History.Recent(ic.ChatKey, limit)
			if len(msgs) == 0 {
				return ic.Reply(ctx, "📭 Not enough messages in memory for this chat yet — send a few messages first, then run `"+prefix+"tldr`!")
			}

			_ = ic.React(ctx, "📝")
			var transcript strings.Builder
			for _, m := range msgs {
				transcript.WriteString(fmt.Sprintf("[%s] %s: %s\n", m.Timestamp.Format("15:04"), m.SenderName, m.Text))
			}

			return ic.Client.WithTyping(ctx, ic.Event.Info.Chat, func() error {
				prompt := fmt.Sprintf(
					"Summarize the following WhatsApp conversation (%d messages) in the same language used by the participants. "+
						"Provide:\n1. *Key Highlights*\n2. *Decisions / Conclusions*\n3. *Open Questions / Action Items*\n\nTranscript:\n%s",
					len(msgs),
					transcript.String(),
				)
				summary, err := bridge.Ask(ctx, "tldr:"+ic.ChatKey, ic.SenderName, prompt)
				if err != nil {
					return err
				}
				return ic.Reply(ctx, fmt.Sprintf("📝 *Chat Summary (Last %d Messages)*\n\n%s", len(msgs), summary))
			})
		},
	})

	// 4. Instant High-Res QR Code Image Generator (`!qr <text or URL>`)
	r.RegisterCommand(bot.Command{
		Name:        "qr",
		Aliases:     []string{"qrcode"},
		Category:    "🎨 Creative & Sticker Studio",
		Usage:       fmt.Sprintf("%sqr <url or text>", prefix),
		Description: "Generate a crisp QR Code PNG image and send it straight in chat",
		Handler: func(ctx context.Context, ic *bot.IncomingContext) error {
			content := strings.TrimSpace(ic.RawArgs)
			if content == "" {
				return ic.Reply(ctx, fmt.Sprintf("Usage: `%sqr https://example.com`", prefix))
			}
			pngBytes, err := RenderQRCodePNG(content)
			if err != nil {
				return err
			}
			caption := fmt.Sprintf("📱 *QR Code*\n`%s`", content)
			return ic.Client.SendImage(ctx, ic.Event.Info.Chat, pngBytes, "image/png", caption)
		},
	})

	// 5. DevOps Website / API Latency & SSL Expiry Checker (`!pingurl <url>`)
	r.RegisterCommand(bot.Command{
		Name:        "pingurl",
		Aliases:     []string{"webcheck", "ssl"},
		Category:    "🚀 Power Tools & AI Automations",
		Usage:       fmt.Sprintf("%spingurl <https://domain.com>", prefix),
		Description: "Check HTTP status, response latency, page <title>, and SSL certificate expiry",
		Handler: func(ctx context.Context, ic *bot.IncomingContext) error {
			rawURL := strings.TrimSpace(ic.RawArgs)
			if rawURL == "" {
				return ic.Reply(ctx, fmt.Sprintf("Usage: `%spingurl https://google.com`", prefix))
			}
			if !strings.HasPrefix(strings.ToLower(rawURL), "http://") && !strings.HasPrefix(strings.ToLower(rawURL), "https://") {
				rawURL = "https://" + rawURL
			}
			_ = ic.React(ctx, "🌐")
			report, err := CheckWebsiteHealth(ctx, rawURL)
			if err != nil {
				return ic.Reply(ctx, fmt.Sprintf("🔴 *Unreachable:* `%s`\nError: `%v`", rawURL, err))
			}
			return ic.Reply(ctx, report)
		},
	})
}

type aiPollPayload struct {
	Question string   `json:"question"`
	Options  []string `json:"options"`
}

func parseAIPollJSON(raw string) (string, []string, error) {
	trimmed := strings.TrimSpace(raw)
	start := strings.IndexByte(trimmed, '{')
	end := strings.LastIndexByte(trimmed, '}')
	if start >= 0 && end > start {
		trimmed = trimmed[start : end+1]
	}
	var p aiPollPayload
	if err := json.Unmarshal([]byte(trimmed), &p); err != nil {
		return "", nil, err
	}
	q := strings.TrimSpace(p.Question)
	var opts []string
	seen := make(map[string]bool)
	for _, o := range p.Options {
		s := strings.TrimSpace(o)
		key := strings.ToLower(s)
		if s != "" && !seen[key] {
			seen[key] = true
			opts = append(opts, s)
		}
	}
	if q == "" || len(opts) < 2 {
		return "", nil, fmt.Errorf("AI returned fewer than 2 poll options")
	}
	if len(opts) > 12 {
		opts = opts[:12]
	}
	return q, opts, nil
}

// RenderQRCodePNG generates a clean 512px+ dark-navy on white QR code PNG in pure Go.
func RenderQRCodePNG(text string) ([]byte, error) {
	code, err := qr.Encode(text, qr.M)
	if err != nil {
		return nil, fmt.Errorf("encode QR: %w", err)
	}

	const quietZone = 4
	totalModules := code.Size + 2*quietZone
	scale := 512 / totalModules
	if scale < 6 {
		scale = 6
	}
	imgDim := totalModules * scale

	img := image.NewNRGBA(image.Rect(0, 0, imgDim, imgDim))
	bg := color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	fg := color.NRGBA{R: 18, G: 24, B: 42, A: 255}

	for y := 0; y < imgDim; y++ {
		for x := 0; x < imgDim; x++ {
			img.SetNRGBA(x, y, bg)
		}
	}

	for my := 0; my < code.Size; my++ {
		for mx := 0; mx < code.Size; mx++ {
			if !code.Black(mx, my) {
				continue
			}
			px0 := (mx + quietZone) * scale
			py0 := (my + quietZone) * scale
			for dy := 0; dy < scale; dy++ {
				for dx := 0; dx < scale; dx++ {
					img.SetNRGBA(px0+dx, py0+dy, fg)
				}
			}
		}
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// CheckWebsiteHealth measures latency, HTTP status, HTML <title>, and TLS certificate expiry.
func CheckWebsiteHealth(parentCtx context.Context, targetURL string) (string, error) {
	ctx, cancel := context.WithTimeout(parentCtx, 12*time.Second)
	defer cancel()

	client := &http.Client{
		Timeout: 12 * time.Second,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12},
		},
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "wa-agy-bot-healthcheck/1.0")

	start := time.Now()
	resp, err := client.Do(req)
	elapsed := time.Since(start).Round(time.Millisecond)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	snippet, _ := io.ReadAll(io.LimitReader(resp.Body, 32*1024))
	pageTitle := "-"
	if m := htmlTitleRe.FindSubmatch(snippet); len(m) >= 2 {
		cleaned := strings.Join(strings.Fields(string(m[1])), " ")
		if cleaned != "" {
			pageTitle = cleaned
		}
	}

	statusBadge := "🟢"
	if resp.StatusCode >= 400 {
		statusBadge = "🔴"
	} else if resp.StatusCode >= 300 {
		statusBadge = "🟡"
	}

	sslInfo := "HTTP (No TLS)"
	if resp.TLS != nil && len(resp.TLS.PeerCertificates) > 0 {
		cert := resp.TLS.PeerCertificates[0]
		daysLeft := int(time.Until(cert.NotAfter).Hours() / 24)
		sslInfo = fmt.Sprintf("Valid (%d days left, issuer: %s)", daysLeft, cert.Issuer.CommonName)
	}

	serverHdr := resp.Header.Get("Server")
	if serverHdr == "" {
		serverHdr = "hidden"
	}

	return fmt.Sprintf(
		"%s *Website Health Report*\n\n"+
			"• *URL:* `%s`\n"+
			"• *Status:* `%d %s`\n"+
			"• *Latency:* `%s`\n"+
			"• *Page Title:* %s\n"+
			"• *Server:* `%s`\n"+
			"• *SSL/TLS:* %s",
		statusBadge,
		resp.Request.URL.String(),
		resp.StatusCode,
		http.StatusText(resp.StatusCode),
		elapsed,
		pageTitle,
		serverHdr,
		sslInfo,
	), nil
}
