package features

import (
	"context"
	"crypto/rand"
	"fmt"
	"math/big"
	"strings"

	"wa-agy-bot/internal/bot"
)

// RegisterDelightFeatures adds lightweight social commands that work without
// external APIs and use the bot's existing per-chat message history.
func RegisterDelightFeatures(r *bot.Router, prefix string) {
	register := func(name, usage, description string, handler bot.CommandFunc) {
		r.RegisterCommand(bot.Command{Name: name, Category: "✨ Social & Surprise", Usage: prefix + usage, Description: description, Handler: handler})
	}

	register("snipe", "snipe", "Recall the latest text message recorded in this chat", func(ctx context.Context, ic *bot.IncomingContext) error {
		if ic.Client.History == nil {
			return ic.Reply(ctx, "Belum ada riwayat chat yang tersedia.")
		}
		msgs := ic.Client.History.Recent(ic.ChatKey, 2)
		if len(msgs) == 0 {
			return ic.Reply(ctx, "Belum ada pesan teks yang bisa di-snipe.")
		}
		m := msgs[len(msgs)-1]
		if m.ID == string(ic.Event.Info.ID) && len(msgs) > 1 {
			m = msgs[len(msgs)-2]
		}
		return ic.Reply(ctx, fmt.Sprintf("🎯 *Snipe!*\n_%s_\n%s\n%s", m.SenderName, m.Text, m.Timestamp.Local().Format("15:04")))
	})
	register("chatstats", "chatstats", "Show recent chat activity by participant", func(ctx context.Context, ic *bot.IncomingContext) error {
		if ic.Client.History == nil {
			return ic.Reply(ctx, "Riwayat chat belum tersedia.")
		}
		msgs := ic.Client.History.Recent(ic.ChatKey, 100)
		if len(msgs) == 0 {
			return ic.Reply(ctx, "Belum ada pesan teks tercatat.")
		}
		counts := map[string]int{}
		for _, m := range msgs {
			counts[m.SenderName]++
		}
		var b strings.Builder
		fmt.Fprintf(&b, "📊 *Aktivitas %d pesan terakhir*\n", len(msgs))
		for name, n := range counts {
			fmt.Fprintf(&b, "• %s: %d\n", name, n)
		}
		return ic.Reply(ctx, b.String())
	})
	register("coinflip", "coinflip", "Flip a coin", func(ctx context.Context, ic *bot.IncomingContext) error {
		n, err := randomInt(2)
		if err != nil {
			return err
		}
		faces := []string{"🪙 Angka!", "🪙 Gambar!"}
		return ic.Reply(ctx, faces[n])
	})
	register("dice", "dice [jumlah_dadu]", "Roll one to six dice", func(ctx context.Context, ic *bot.IncomingContext) error {
		count := 1
		if len(ic.Args) > 0 {
			if _, err := fmt.Sscan(ic.Args[0], &count); err != nil || count < 1 || count > 6 {
				return ic.Reply(ctx, "Pakai jumlah 1–6, contoh: `"+prefix+"dice 3`.")
			}
		}
		vals := make([]string, count)
		total := 0
		for i := range vals {
			n, err := randomInt(6)
			if err != nil {
				return err
			}
			vals[i] = fmt.Sprint(n + 1)
			total += n + 1
		}
		return ic.Reply(ctx, fmt.Sprintf("🎲 %s = *%d*", strings.Join(vals, " + "), total))
	})
	register("choose", "choose opsi 1 | opsi 2 | ...", "Let the bot pick one option fairly", func(ctx context.Context, ic *bot.IncomingContext) error {
		options := strings.Split(ic.RawArgs, "|")
		clean := options[:0]
		for _, o := range options {
			if s := strings.TrimSpace(o); s != "" {
				clean = append(clean, s)
			}
		}
		if len(clean) < 2 {
			return ic.Reply(ctx, "Pisahkan minimal dua pilihan dengan `|`.")
		}
		n, err := randomInt(len(clean))
		if err != nil {
			return err
		}
		return ic.Reply(ctx, "🎯 Pilihanku: *"+clean[n]+"*")
	})
	register("rate", "rate <sesuatu>", "Give any idea a playful rating out of ten", func(ctx context.Context, ic *bot.IncomingContext) error {
		if ic.RawArgs == "" {
			return ic.Reply(ctx, "Contoh: `"+prefix+"rate kopi susu`.")
		}
		n, err := randomInt(11)
		if err != nil {
			return err
		}
		return ic.Reply(ctx, fmt.Sprintf("📈 *%s*: %d/10 — hasil penilaian ilmiah bot 😄", ic.RawArgs, n))
	})
	register("ship", "ship <nama 1> + <nama 2>", "Calculate a silly compatibility score", func(ctx context.Context, ic *bot.IncomingContext) error {
		parts := strings.Split(ic.RawArgs, "+")
		if len(parts) != 2 || strings.TrimSpace(parts[0]) == "" || strings.TrimSpace(parts[1]) == "" {
			return ic.Reply(ctx, "Contoh: `"+prefix+"ship Rani + Bima`.")
		}
		n, err := randomInt(101)
		if err != nil {
			return err
		}
		return ic.Reply(ctx, fmt.Sprintf("💞 *%s* + *%s* = *%d%%* cocok!", strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1]), n))
	})
	register("compliment", "compliment [nama]", "Send a random wholesome compliment", func(ctx context.Context, ic *bot.IncomingContext) error {
		name := strings.TrimSpace(ic.RawArgs)
		if name == "" {
			name = ic.SenderName
		}
		lines := []string{"Energi positifmu bikin suasana chat lebih hidup.", "Kamu punya cara sendiri yang keren dalam melihat sesuatu.", "Kehadiranmu lebih berarti daripada yang kamu kira.", "Kamu sudah berusaha keras—jangan lupa apresiasi diri sendiri."}
		n, err := randomInt(len(lines))
		if err != nil {
			return err
		}
		return ic.Reply(ctx, "🌟 "+name+", "+lines[n])
	})
	register("fortune", "fortune", "Draw a short random fortune", func(ctx context.Context, ic *bot.IncomingContext) error {
		lines := []string{"Kesempatan baik sering datang setelah kamu mulai.", "Percakapan kecil hari ini bisa membuka jalan baru.", "Istirahat juga bagian dari kemajuan.", "Satu langkah konsisten lebih kuat dari rencana sempurna."}
		n, err := randomInt(len(lines))
		if err != nil {
			return err
		}
		return ic.Reply(ctx, "🔮 "+lines[n])
	})
	register("wordcount", "wordcount [teks]", "Count words, characters, and lines in text or a replied message", func(ctx context.Context, ic *bot.IncomingContext) error {
		s := strings.TrimSpace(ic.RawArgs)
		if s == "" {
			s = bot.ExtractText(ic.Event.Message.GetExtendedTextMessage().GetContextInfo().GetQuotedMessage())
		}
		if s == "" {
			return ic.Reply(ctx, "Kirim teks setelah perintah atau balas pesan dengan `"+prefix+"wordcount`.")
		}
		return ic.Reply(ctx, fmt.Sprintf("🔠 Kata: *%d* | Karakter: *%d* | Baris: *%d*", len(strings.Fields(s)), len([]rune(s)), strings.Count(s, "\n")+1))
	})
}

func randomInt(max int) (int, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(int64(max)))
	if err != nil {
		return 0, fmt.Errorf("random generator: %w", err)
	}
	return int(n.Int64()), nil
}
