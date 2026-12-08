package features

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.mau.fi/whatsmeow/types"

	"wa-agy-bot/internal/bot"
)

type ReminderItem struct {
	ID         string    `json:"id"`
	ChatJID    string    `json:"chat_jid"`
	SenderJID  string    `json:"sender_jid"`
	SenderName string    `json:"sender_name"`
	Message    string    `json:"message"`
	FireAt     time.Time `json:"fire_at"`
}

type TodoItem struct {
	Text string `json:"text"`
	Done bool   `json:"done"`
	By   string `json:"by"`
}

type ExpenseEntry struct {
	Amount    float64   `json:"amount"`
	Note      string    `json:"note"`
	By        string    `json:"by"`
	CreatedAt time.Time `json:"created_at"`
}

type productivityData struct {
	Reminders []ReminderItem               `json:"reminders"`
	Todos     map[string][]TodoItem        `json:"todos"`    // chatKey -> items
	Notes     map[string]map[string]string `json:"notes"`    // chatKey -> key -> content
	Expenses  map[string][]ExpenseEntry    `json:"expenses"` // chatKey -> entries
}

type ProductivityStore struct {
	mu   sync.Mutex
	path string
	data productivityData
}

func NewProductivityStore(path string) (*ProductivityStore, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	ps := &ProductivityStore{
		path: path,
		data: productivityData{
			Todos:    make(map[string][]TodoItem),
			Notes:    make(map[string]map[string]string),
			Expenses: make(map[string][]ExpenseEntry),
		},
	}
	if raw, err := os.ReadFile(path); err == nil && len(raw) > 0 {
		var loaded productivityData
		if json.Unmarshal(raw, &loaded) == nil {
			if loaded.Todos == nil {
				loaded.Todos = make(map[string][]TodoItem)
			}
			if loaded.Notes == nil {
				loaded.Notes = make(map[string]map[string]string)
			}
			if loaded.Expenses == nil {
				loaded.Expenses = make(map[string][]ExpenseEntry)
			}
			ps.data = loaded
		}
	}
	return ps, nil
}

func (ps *ProductivityStore) saveLocked() {
	raw, err := json.MarshalIndent(ps.data, "", "  ")
	if err != nil {
		return
	}
	tmp := ps.path + ".tmp"
	if os.WriteFile(tmp, raw, 0o644) == nil {
		_ = os.Rename(tmp, ps.path)
	}
}

func (ps *ProductivityStore) AddReminder(item ReminderItem) {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	ps.data.Reminders = append(ps.data.Reminders, item)
	ps.saveLocked()
}

func (ps *ProductivityStore) PopDueReminders(now time.Time) []ReminderItem {
	ps.mu.Lock()
	defer ps.mu.Unlock()

	var due, keep []ReminderItem
	for _, r := range ps.data.Reminders {
		if !r.FireAt.After(now) {
			due = append(due, r)
		} else {
			keep = append(keep, r)
		}
	}
	if len(due) > 0 {
		ps.data.Reminders = keep
		ps.saveLocked()
	}
	return due
}

// StartReminderScheduler runs a background ticker firing due WhatsApp reminders.
func StartReminderScheduler(ctx context.Context, client *bot.Client, store *ProductivityStore) {
	go func() {
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-ticker.C:
				due := store.PopDueReminders(now)
				for _, item := range due {
					chatJID, err := types.ParseJID(item.ChatJID)
					if err != nil {
						continue
					}
					userPart := strings.Split(item.SenderJID, "@")[0]
					text := fmt.Sprintf("⏰ *Reminder for @%s!*\n\n📌 %s", userPart, item.Message)
					_ = client.SendTextWithMentions(ctx, chatJID, text, []string{item.SenderJID})
				}
			}
		}
	}()
}

// RegisterProductivityFeatures wires 8 daily-life & finance commands:
// `!remind`, `!todo`, `!note`, `!split`, `!expense`, `!fx` (`!kurs`), `!crypto`, `!weather` (`!cuaca`).
func RegisterProductivityFeatures(r *bot.Router, store *ProductivityStore, prefix string) {
	// 1. !remind <duration> <message>
	r.RegisterCommand(bot.Command{
		Name:        "remind",
		Aliases:     []string{"reminder", "ingatkan"},
		Category:    "📅 Productivity & Finance",
		Usage:       fmt.Sprintf("%sremind <10m|2h|30s> <message>", prefix),
		Description: "Set a persistent timer reminder that @mentions you when time's up",
		Handler: func(ctx context.Context, ic *bot.IncomingContext) error {
			if len(ic.Args) < 2 {
				return ic.Reply(ctx, fmt.Sprintf(
					"Usage: `%sremind <duration> <message>`\nExamples:\n• `%sremind 15m angkat jemuran`\n• `%sremind 2h daily standup meeting`",
					prefix, prefix, prefix,
				))
			}
			dur, err := parseFlexibleDuration(ic.Args[0])
			if err != nil || dur < 5*time.Second || dur > 30*24*time.Hour {
				return ic.Reply(ctx, "⚠️ Provide a valid duration between `5s` and `720h` (e.g. `30s`, `15m`, `2h`, `1d`).")
			}
			msg := strings.TrimSpace(strings.TrimPrefix(ic.RawArgs, ic.Args[0]))
			fireAt := time.Now().Add(dur)
			store.AddReminder(ReminderItem{
				ID:         fmt.Sprintf("%d", time.Now().UnixNano()),
				ChatJID:    ic.Event.Info.Chat.ToNonAD().String(),
				SenderJID:  ic.SenderJID.String(),
				SenderName: ic.SenderName,
				Message:    msg,
				FireAt:     fireAt,
			})
			return ic.Reply(ctx, fmt.Sprintf("⏰ *Reminder Set!* I'll ping you in *%s* (`%s`):\n📌 _%s_", dur.Round(time.Second), fireAt.Format("15:04:05"), msg))
		},
	})

	// 2. !todo <add|done|list|clear>
	r.RegisterCommand(bot.Command{
		Name:        "todo",
		Aliases:     []string{"tasks"},
		Category:    "📅 Productivity & Finance",
		Usage:       fmt.Sprintf("%stodo <list | add <task> | done <#> | clear>", prefix),
		Description: "Manage a shared checklist for this chat",
		Handler: func(ctx context.Context, ic *bot.IncomingContext) error {
			store.mu.Lock()
			defer store.mu.Unlock()

			sub := "list"
			if len(ic.Args) > 0 {
				sub = strings.ToLower(ic.Args[0])
			}
			items := store.data.Todos[ic.ChatKey]

			switch sub {
			case "list", "ls":
				if len(items) == 0 {
					return ic.Reply(ctx, fmt.Sprintf("📋 Checklist is empty! Add one with `%stodo add <task>`.", prefix))
				}
				return ic.Reply(ctx, renderTodoList(items, prefix))

			case "add", "+":
				text := strings.TrimSpace(strings.TrimPrefix(ic.RawArgs, ic.Args[0]))
				if text == "" {
					return ic.Reply(ctx, fmt.Sprintf("Usage: `%stodo add Deploy new release`", prefix))
				}
				items = append(items, TodoItem{Text: text, By: ic.SenderName})
				store.data.Todos[ic.ChatKey] = items
				store.saveLocked()
				return ic.Reply(ctx, renderTodoList(items, prefix))

			case "done", "check", "x":
				if len(ic.Args) < 2 {
					return ic.Reply(ctx, fmt.Sprintf("Usage: `%stodo done <item_number>`", prefix))
				}
				idx, err := strconv.Atoi(ic.Args[1])
				if err != nil || idx < 1 || idx > len(items) {
					return ic.Reply(ctx, fmt.Sprintf("⚠️ Pick a valid item number between 1 and %d.", len(items)))
				}
				items[idx-1].Done = !items[idx-1].Done
				store.data.Todos[ic.ChatKey] = items
				store.saveLocked()
				return ic.Reply(ctx, renderTodoList(items, prefix))

			case "clear", "reset":
				delete(store.data.Todos, ic.ChatKey)
				store.saveLocked()
				return ic.Reply(ctx, "🧹 Cleared all checklist items for this chat.")

			default:
				// Treat `!todo buy milk` as shorthand for `!todo add buy milk`
				items = append(items, TodoItem{Text: ic.RawArgs, By: ic.SenderName})
				store.data.Todos[ic.ChatKey] = items
				store.saveLocked()
				return ic.Reply(ctx, renderTodoList(items, prefix))
			}
		},
	})

	// 3. !note <save|get|list|del>
	r.RegisterCommand(bot.Command{
		Name:        "note",
		Aliases:     []string{"notes", "catatan"},
		Category:    "📅 Productivity & Finance",
		Usage:       fmt.Sprintf("%snote <save <key> <text> | get <key> | list | del <key>>", prefix),
		Description: "Save and retrieve reusable quick notes/snippets in this chat",
		Handler: func(ctx context.Context, ic *bot.IncomingContext) error {
			store.mu.Lock()
			defer store.mu.Unlock()

			if store.data.Notes[ic.ChatKey] == nil {
				store.data.Notes[ic.ChatKey] = make(map[string]string)
			}
			notes := store.data.Notes[ic.ChatKey]

			if len(ic.Args) == 0 || strings.EqualFold(ic.Args[0], "list") {
				if len(notes) == 0 {
					return ic.Reply(ctx, fmt.Sprintf("🗂️ No saved notes yet. Save one with `%snote save wifi KopiSusu123`!", prefix))
				}
				keys := make([]string, 0, len(notes))
				for k := range notes {
					keys = append(keys, k)
				}
				sort.Strings(keys)
				var b strings.Builder
				b.WriteString("🗂️ *Saved Chat Notes:*\n")
				for _, k := range keys {
					b.WriteString(fmt.Sprintf("• `%s` (fetch: `%snote get %s`)\n", k, prefix, k))
				}
				return ic.Reply(ctx, strings.TrimSpace(b.String()))
			}

			sub := strings.ToLower(ic.Args[0])
			switch sub {
			case "save", "set", "add":
				if len(ic.Args) < 3 {
					return ic.Reply(ctx, fmt.Sprintf("Usage: `%snote save <key> <content>`", prefix))
				}
				key := strings.ToLower(ic.Args[1])
				rest := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(strings.TrimPrefix(ic.RawArgs, ic.Args[0])), ic.Args[1]))
				notes[key] = rest
				store.saveLocked()
				return ic.Reply(ctx, fmt.Sprintf("💾 Saved note `%s`!", key))

			case "get", "show":
				if len(ic.Args) < 2 {
					return ic.Reply(ctx, fmt.Sprintf("Usage: `%snote get <key>`", prefix))
				}
				key := strings.ToLower(ic.Args[1])
				val, ok := notes[key]
				if !ok {
					return ic.Reply(ctx, fmt.Sprintf("❓ Note `%s` not found.", key))
				}
				return ic.Reply(ctx, fmt.Sprintf("📌 *Note [%s]:*\n%s", key, val))

			case "del", "delete", "rm":
				if len(ic.Args) < 2 {
					return ic.Reply(ctx, fmt.Sprintf("Usage: `%snote del <key>`", prefix))
				}
				key := strings.ToLower(ic.Args[1])
				delete(notes, key)
				store.saveLocked()
				return ic.Reply(ctx, fmt.Sprintf("🗑️ Deleted note `%s`.", key))

			default:
				// Shorthand: `!note wifi` fetches `wifi`!
				if val, ok := notes[sub]; ok {
					return ic.Reply(ctx, fmt.Sprintf("📌 *Note [%s]:*\n%s", sub, val))
				}
				return ic.Reply(ctx, fmt.Sprintf("Unknown note `%s`. Use `%snote list` or `%snote save <key> <text>`.", sub, prefix, prefix))
			}
		},
	})

	// 4. !split <amount> <people_count> [tax%]
	r.RegisterCommand(bot.Command{
		Name:        "split",
		Aliases:     []string{"patungan", "bill"},
		Category:    "📅 Productivity & Finance",
		Usage:       fmt.Sprintf("%ssplit <amount (e.g. 350k)> <people> [tax%% (e.g. 11%%)]", prefix),
		Description: "Split restaurant/hangout bills with optional PB1/service tax",
		Handler: func(ctx context.Context, ic *bot.IncomingContext) error {
			if len(ic.Args) < 2 {
				return ic.Reply(ctx, fmt.Sprintf(
					"Usage: `%ssplit <total> <people> [tax%%]`\nExample: `%ssplit 450k 5 11%%`",
					prefix, prefix,
				))
			}
			amount, err := ParseFlexibleAmount(ic.Args[0])
			if err != nil || amount <= 0 {
				return ic.Reply(ctx, "⚠️ Enter a valid bill amount (e.g. `250000`, `250k`, `1.2jt`).")
			}
			people, err := strconv.Atoi(ic.Args[1])
			if err != nil || people < 2 || people > 500 {
				return ic.Reply(ctx, "⚠️ Enter the number of people (e.g. `4`).")
			}
			taxPct := 0.0
			if len(ic.Args) >= 3 {
				cleaned := strings.TrimSuffix(ic.Args[2], "%")
				if v, err := strconv.ParseFloat(cleaned, 64); err == nil && v >= 0 && v <= 100 {
					taxPct = v
				}
			}

			grandTotal := amount * (1 + taxPct/100.0)
			perPerson := math.Ceil(grandTotal / float64(people))

			return ic.Reply(ctx, fmt.Sprintf(
				"🧾 *Smart Bill Splitter*\n\n"+
					"• *Subtotal:* %s\n"+
					"• *Tax / Service:* %.1f%%\n"+
					"• *Grand Total:* *%s*\n"+
					"• *Split (%d people):* 👉 *%s / person*",
				formatMoney(amount),
				taxPct,
				formatMoney(grandTotal),
				people,
				formatMoney(perPerson),
			))
		},
	})

	// 5. !expense <add <amount> <note> | summary | clear>
	r.RegisterCommand(bot.Command{
		Name:        "expense",
		Aliases:     []string{"catat", "pengeluaran"},
		Category:    "📅 Productivity & Finance",
		Usage:       fmt.Sprintf("%sexpense <add <amount> <note> | summary | clear>", prefix),
		Description: "Track daily/group expenses and get instant spending totals",
		Handler: func(ctx context.Context, ic *bot.IncomingContext) error {
			store.mu.Lock()
			defer store.mu.Unlock()

			sub := "summary"
			if len(ic.Args) > 0 {
				sub = strings.ToLower(ic.Args[0])
			}
			entries := store.data.Expenses[ic.ChatKey]

			switch sub {
			case "summary", "list":
				if len(entries) == 0 {
					return ic.Reply(ctx, fmt.Sprintf("💸 No expenses logged yet. Log one with `%sexpense add 35k Kopi`!", prefix))
				}
				var total float64
				byPerson := make(map[string]float64)
				var b strings.Builder
				b.WriteString("💸 *Expense Tracker Summary*\n\n*Recent Entries:*\n")
				start := 0
				if len(entries) > 10 {
					start = len(entries) - 10
				}
				for _, e := range entries {
					total += e.Amount
					byPerson[e.By] += e.Amount
				}
				for _, e := range entries[start:] {
					b.WriteString(fmt.Sprintf("• `%s` — *%s* (%s, _%s_)\n", e.CreatedAt.Format("02 Jan 15:04"), formatMoney(e.Amount), e.Note, e.By))
				}
				b.WriteString(fmt.Sprintf("\n💰 *Total (%d items):* *%s*", len(entries), formatMoney(total)))
				return ic.Reply(ctx, b.String())

			case "add", "+":
				if len(ic.Args) < 2 {
					return ic.Reply(ctx, fmt.Sprintf("Usage: `%sexpense add 45k Makan siang`", prefix))
				}
				amt, err := ParseFlexibleAmount(ic.Args[1])
				if err != nil || amt <= 0 {
					return ic.Reply(ctx, "⚠️ Invalid amount. Examples: `45k`, `150000`, `1.5jt`.")
				}
				note := "General"
				if len(ic.Args) >= 3 {
					note = strings.Join(ic.Args[2:], " ")
				}
				entries = append(entries, ExpenseEntry{
					Amount:    amt,
					Note:      note,
					By:        ic.SenderName,
					CreatedAt: time.Now(),
				})
				store.data.Expenses[ic.ChatKey] = entries
				store.saveLocked()

				var total float64
				for _, e := range entries {
					total += e.Amount
				}
				return ic.Reply(ctx, fmt.Sprintf("✅ Logged *%s* (_%s_).\n📊 Running Total: *%s*", formatMoney(amt), note, formatMoney(total)))

			case "clear", "reset":
				delete(store.data.Expenses, ic.ChatKey)
				store.saveLocked()
				return ic.Reply(ctx, "🧹 Expense log cleared for this chat.")

			default:
				return ic.Reply(ctx, fmt.Sprintf("Usage: `%sexpense add <amount> <note>` | `%sexpense summary` | `%sexpense clear`", prefix, prefix, prefix))
			}
		},
	})

	// 6. !fx <amount> <FROM> <TO> (Live Currency Converter)
	r.RegisterCommand(bot.Command{
		Name:        "fx",
		Aliases:     []string{"kurs", "convert"},
		Category:    "📅 Productivity & Finance",
		Usage:       fmt.Sprintf("%sfx <amount> <FROM> <TO>", prefix),
		Description: "Live global currency converter (e.g. USD to IDR, JPY to IDR)",
		Handler: func(ctx context.Context, ic *bot.IncomingContext) error {
			if len(ic.Args) < 3 {
				return ic.Reply(ctx, fmt.Sprintf("Usage: `%sfx 100 USD IDR` or `%skurs 5000 JPY IDR`", prefix, prefix))
			}
			amt, err := ParseFlexibleAmount(ic.Args[0])
			if err != nil || amt <= 0 {
				return ic.Reply(ctx, "⚠️ Invalid amount.")
			}
			from := strings.ToUpper(ic.Args[1])
			to := strings.ToUpper(ic.Args[2])
			converted, rate, err := fetchFXConversion(ctx, amt, from, to)
			if err != nil {
				return fmt.Errorf("currency lookup failed: %w", err)
			}
			return ic.Reply(ctx, fmt.Sprintf(
				"💱 *Live Currency Exchange*\n\n"+
					"• *%s %s*  =  *%s %s*\n"+
					"• _1 %s = %s %s_",
				formatMoney(amt), from,
				formatMoney(converted), to,
				from, formatMoney(rate), to,
			))
		},
	})

	// 7. !crypto <symbol> (Live Crypto Price Ticker)
	r.RegisterCommand(bot.Command{
		Name:        "crypto",
		Aliases:     []string{"coin", "btc"},
		Category:    "📅 Productivity & Finance",
		Usage:       fmt.Sprintf("%scrypto <btc|eth|sol|bnb|doge|...>", prefix),
		Description: "Live cryptocurrency prices in USD & IDR with 24h change",
		Handler: func(ctx context.Context, ic *bot.IncomingContext) error {
			sym := "btc"
			if len(ic.Args) >= 1 {
				sym = strings.ToLower(ic.Args[0])
			} else if ic.Command == "btc" {
				sym = "btc"
			}
			report, err := fetchCryptoTicker(ctx, sym)
			if err != nil {
				return err
			}
			return ic.Reply(ctx, report)
		},
	})

	// 8. !weather <city> (Keyless Live Weather & Forecast)
	r.RegisterCommand(bot.Command{
		Name:        "weather",
		Aliases:     []string{"cuaca"},
		Category:    "📅 Productivity & Finance",
		Usage:       fmt.Sprintf("%sweather <city>", prefix),
		Description: "Live temperature, humidity, wind, and condition for any city",
		Handler: func(ctx context.Context, ic *bot.IncomingContext) error {
			city := strings.TrimSpace(ic.RawArgs)
			if city == "" {
				city = "Jakarta"
			}
			report, err := fetchCityWeather(ctx, city)
			if err != nil {
				return err
			}
			return ic.Reply(ctx, report)
		},
	})
}

func renderTodoList(items []TodoItem, prefix string) string {
	var b strings.Builder
	b.WriteString("📋 *Chat Checklist*\n\n")
	for i, it := range items {
		box := "⬜"
		txt := it.Text
		if it.Done {
			box = "✅"
			txt = "~" + txt + "~"
		}
		b.WriteString(fmt.Sprintf("%d. %s %s _(%s)_\n", i+1, box, txt, it.By))
	}
	b.WriteString(fmt.Sprintf("\n_Toggle item: `%stodo done <#>`_", prefix))
	return b.String()
}

// ParseFlexibleAmount parses shorthand numbers like "250k", "1.5jt", "2m", "150,000".
func ParseFlexibleAmount(raw string) (float64, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	s = strings.ReplaceAll(s, ",", "")
	mult := 1.0
	switch {
	case strings.HasSuffix(s, "jt") || strings.HasSuffix(s, "juta"):
		mult = 1_000_000
		s = strings.TrimSuffix(strings.TrimSuffix(s, "juta"), "jt")
	case strings.HasSuffix(s, "rb") || strings.HasSuffix(s, "ribu") || strings.HasSuffix(s, "k"):
		mult = 1_000
		s = strings.TrimSuffix(strings.TrimSuffix(strings.TrimSuffix(s, "ribu"), "rb"), "k")
	case strings.HasSuffix(s, "m"):
		mult = 1_000_000
		s = strings.TrimSuffix(s, "m")
	}
	val, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		return 0, err
	}
	return val * mult, nil
}

func parseFlexibleDuration(raw string) (time.Duration, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if strings.HasSuffix(s, "d") {
		days, err := strconv.ParseFloat(strings.TrimSuffix(s, "d"), 64)
		if err != nil {
			return 0, err
		}
		return time.Duration(days * float64(24*time.Hour)), nil
	}
	return time.ParseDuration(s)
}

func formatMoney(v float64) string {
	if math.Abs(v-math.Round(v)) < 0.005 {
		n := int64(math.Round(v))
		return formatIntCommas(n)
	}
	return fmt.Sprintf("%.2f", v)
}

func formatIntCommas(n int64) string {
	sign := ""
	if n < 0 {
		sign = "-"
		n = -n
	}
	s := strconv.FormatInt(n, 10)
	if len(s) <= 3 {
		return sign + s
	}
	var out []byte
	rem := len(s) % 3
	if rem > 0 {
		out = append(out, s[:rem]...)
		if len(s) > rem {
			out = append(out, ',')
		}
	}
	for i := rem; i < len(s); i += 3 {
		out = append(out, s[i:i+3]...)
		if i+3 < len(s) {
			out = append(out, ',')
		}
	}
	return sign + string(out)
}

func fetchFXConversion(parentCtx context.Context, amount float64, from, to string) (float64, float64, error) {
	ctx, cancel := context.WithTimeout(parentCtx, 8*time.Second)
	defer cancel()

	endpoint := fmt.Sprintf("https://open.er-api.com/v6/latest/%s", url.PathEscape(from))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return 0, 0, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, 0, err
	}
	defer resp.Body.Close()

	var payload struct {
		Result string             `json:"result"`
		Rates  map[string]float64 `json:"rates"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return 0, 0, err
	}
	rate, ok := payload.Rates[to]
	if !ok || rate <= 0 {
		return 0, 0, fmt.Errorf("unknown currency code %q", to)
	}
	return amount * rate, rate, nil
}

var coinAliases = map[string]string{
	"btc":  "bitcoin",
	"eth":  "ethereum",
	"sol":  "solana",
	"bnb":  "binancecoin",
	"doge": "dogecoin",
	"xrp":  "ripple",
	"ada":  "cardano",
	"ton":  "the-open-network",
	"sui":  "sui",
	"pepe": "pepe",
	"usdt": "tether",
}

func fetchCryptoTicker(parentCtx context.Context, query string) (string, error) {
	ctx, cancel := context.WithTimeout(parentCtx, 8*time.Second)
	defer cancel()

	coinID := coinAliases[query]
	if coinID == "" {
		coinID = query
	}
	endpoint := fmt.Sprintf(
		"https://api.coingecko.com/api/v3/simple/price?ids=%s&vs_currencies=usd,idr&include_24hr_change=true",
		url.QueryEscape(coinID),
	)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	var data map[string]struct {
		USD       float64 `json:"usd"`
		IDR       float64 `json:"idr"`
		Change24h float64 `json:"usd_24h_change"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		return "", err
	}
	entry, ok := data[coinID]
	if !ok || (entry.USD == 0 && entry.IDR == 0) {
		return "", fmt.Errorf("coin %q not found (try `btc`, `eth`, `sol`, `bnb`, `doge`)", query)
	}

	trend := "📈"
	if entry.Change24h < 0 {
		trend = "📉"
	}
	return fmt.Sprintf(
		"🪙 *Crypto Ticker — %s*\n\n"+
			"• *USD:* `$%s`\n"+
			"• *IDR:* `Rp %s`\n"+
			"• *24h Change:* %s `%.2f%%`",
		strings.ToUpper(coinID),
		formatMoney(entry.USD),
		formatMoney(entry.IDR),
		trend,
		entry.Change24h,
	), nil
}

func fetchCityWeather(parentCtx context.Context, city string) (string, error) {
	ctx, cancel := context.WithTimeout(parentCtx, 8*time.Second)
	defer cancel()

	geoURL := fmt.Sprintf("https://geocoding-api.open-meteo.com/v1/search?name=%s&count=1&language=en&format=json", url.QueryEscape(city))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, geoURL, nil)
	if err != nil {
		return "", err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	var geo struct {
		Results []struct {
			Name    string  `json:"name"`
			Country string  `json:"country"`
			Lat     float64 `json:"latitude"`
			Lon     float64 `json:"longitude"`
		} `json:"results"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&geo); err != nil || len(geo.Results) == 0 {
		return "", fmt.Errorf("city %q not found", city)
	}
	loc := geo.Results[0]

	wxURL := fmt.Sprintf(
		"https://api.open-meteo.com/v1/forecast?latitude=%.4f&longitude=%.4f&current=temperature_2m,relative_humidity_2m,apparent_temperature,wind_speed_10m,weather_code",
		loc.Lat, loc.Lon,
	)
	wxReq, _ := http.NewRequestWithContext(ctx, http.MethodGet, wxURL, nil)
	wxResp, err := http.DefaultClient.Do(wxReq)
	if err != nil {
		return "", err
	}
	defer wxResp.Body.Close()

	var wx struct {
		Current struct {
			Temp      float64 `json:"temperature_2m"`
			FeelsLike float64 `json:"apparent_temperature"`
			Humidity  int     `json:"relative_humidity_2m"`
			WindKmh   float64 `json:"wind_speed_10m"`
			Code      int     `json:"weather_code"`
		} `json:"current"`
	}
	if err := json.NewDecoder(wxResp.Body).Decode(&wx); err != nil {
		return "", err
	}

	return fmt.Sprintf(
		"🌤️ *Weather — %s, %s*\n\n"+
			"• *Condition:* %s\n"+
			"• *Temperature:* `%.1f°C` (feels like `%.1f°C`)\n"+
			"• *Humidity:* `%d%%`\n"+
			"• *Wind:* `%.1f km/h`",
		loc.Name, loc.Country,
		weatherCodeLabel(wx.Current.Code),
		wx.Current.Temp, wx.Current.FeelsLike,
		wx.Current.Humidity,
		wx.Current.WindKmh,
	), nil
}

func weatherCodeLabel(code int) string {
	switch {
	case code == 0:
		return "☀️ Clear Sky"
	case code <= 3:
		return "⛅ Partly Cloudy"
	case code <= 48:
		return "🌫️ Foggy"
	case code <= 67:
		return "🌧️ Rain"
	case code <= 77:
		return "❄️ Snow"
	case code <= 82:
		return "🌦️ Rain Showers"
	default:
		return "⛈️ Thunderstorm"
	}
}
