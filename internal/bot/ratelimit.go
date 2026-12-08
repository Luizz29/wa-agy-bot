package bot

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// RateLimiter enforces a per-sender cooldown to prevent spam.
// The cooldown slides: every received message (allowed or blocked) resets the
// timer, so a sender must stay silent for the full cooldown before being
// processed again.
type RateLimiter struct {
	mu       sync.Mutex
	cooldown time.Duration
	last     map[string]time.Time
	warned   map[string]time.Time
}

func NewRateLimiter(cooldown time.Duration) *RateLimiter {
	return &RateLimiter{
		cooldown: cooldown,
		last:     make(map[string]time.Time),
		warned:   make(map[string]time.Time),
	}
}

// Allow reports whether a message from key may be processed at now.
// warn is true only on the first blocked message of a spam burst; it re-arms
// only after a message passes again (a full silent cooldown), so the bot
// notifies once per burst instead of repeating itself while spam continues.
func (rl *RateLimiter) Allow(key string, now time.Time) (allowed bool, warn bool) {
	return rl.AllowWithCooldown(key, now, rl.cooldown)
}

func (rl *RateLimiter) AllowWithCooldown(key string, now time.Time, cooldown time.Duration) (allowed bool, warn bool) {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	rl.sweep(now)
	if prev, ok := rl.last[key]; ok && now.Sub(prev) < cooldown {
		rl.last[key] = now
		if _, ok := rl.warned[key]; !ok {
			rl.warned[key] = now
			return false, true
		}
		return false, false
	}
	rl.last[key] = now
	delete(rl.warned, key)
	return true, false
}

// sweep bounds memory: once the table grows large, drop senders that have
// been idle far beyond the cooldown. Called with rl.mu held.
func (rl *RateLimiter) sweep(now time.Time) {
	if len(rl.last) < 4096 {
		return
	}
	ttl := 2 * rl.cooldown
	if ttl < 10*time.Minute {
		ttl = 10 * time.Minute
	}
	for k, t := range rl.last {
		if now.Sub(t) > ttl {
			delete(rl.last, k)
			delete(rl.warned, k)
		}
	}
}

// Middleware adapts the limiter into the router pipeline. Owners bypass the
// cooldown, and messages not addressed to the bot (plain group chatter) pass
// through untouched. Bot-directed spam gets exactly one short warning per
// burst; further spam is dropped silently until a full silent cooldown passes.
func (rl *RateLimiter) Middleware() Middleware {
	return func(ctx context.Context, ic *IncomingContext) bool {
		if rl.cooldown <= 0 || ic.IsOwner || !ic.BotDirected {
			return true
		}
		cooldown := rl.cooldown
		if ic.Command == "slots" || ic.Command == "spin" {
			cooldown = 5 * time.Second
		}
		allowed, warn := rl.AllowWithCooldown(ic.SenderJID.String(), time.Now(), cooldown)
		if allowed {
			return true
		}
		if warn && ic.Client != nil {
			_ = ic.Reply(ctx, fmt.Sprintf("⏳ Santai, jangan spam 😄 Tunggu %d detik sebelum kirim pesan lagi ya.", int(cooldown.Seconds())))
		}
		return false
	}
}
