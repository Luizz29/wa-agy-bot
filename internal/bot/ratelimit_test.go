package bot

import (
	"context"
	"testing"
	"time"

	"go.mau.fi/whatsmeow/types"
)

func TestRateLimiterSupportsPerCommandCooldown(t *testing.T) {
	rl := NewRateLimiter(10 * time.Second)
	t0 := time.Unix(1700000000, 0)
	if allowed, _ := rl.AllowWithCooldown("userA", t0, 5*time.Second); !allowed {
		t.Fatal("first slots request should pass")
	}
	if allowed, _ := rl.AllowWithCooldown("userA", t0.Add(4*time.Second), 5*time.Second); allowed {
		t.Fatal("slots request before 5 seconds should be blocked")
	}
	if allowed, _ := rl.AllowWithCooldown("userA", t0.Add(10*time.Second), 5*time.Second); !allowed {
		t.Fatal("slots request after 5 seconds of silence should pass")
	}
}

func TestSpamMiddlewareUsesFiveSecondsForSlotsOnly(t *testing.T) {
	rl := NewRateLimiter(10 * time.Second)
	mw := rl.Middleware()
	ctx := context.Background()
	sender := types.NewJID("userA", types.DefaultUserServer)
	slots := &IncomingContext{BotDirected: true, Command: "slots", SenderJID: sender}
	if !mw(ctx, slots) {
		t.Fatal("first slots command should pass")
	}
	if mw(ctx, slots) {
		t.Fatal("second slots command during 5s should be blocked")
	}
	plain := &IncomingContext{BotDirected: true, Command: "ping", SenderJID: sender}
	if mw(ctx, plain) {
		t.Fatal("other command should retain 10s cooldown")
	}
}

func TestRateLimiterBlocksSecondMessageWithinCooldown(t *testing.T) {
	rl := NewRateLimiter(10 * time.Second)
	t0 := time.Unix(1700000000, 0)

	if allowed, _ := rl.Allow("userA", t0); !allowed {
		t.Fatal("first message from a sender should be allowed")
	}
	if allowed, _ := rl.Allow("userA", t0.Add(3*time.Second)); allowed {
		t.Fatal("second message within the 10s cooldown should be blocked")
	}
}

func TestRateLimiterWarnsOncePerSpamBurst(t *testing.T) {
	rl := NewRateLimiter(10 * time.Second)
	t0 := time.Unix(1700000000, 0)
	rl.Allow("userA", t0)

	if _, warn := rl.Allow("userA", t0.Add(2*time.Second)); !warn {
		t.Fatal("first blocked message should carry a warning")
	}
	// Continuous spam keeps sliding the cooldown: after the single notice the
	// bot must stay silent — no periodic re-warnings while still blocked.
	for _, d := range []time.Duration{4, 8, 12, 20, 30} {
		if _, warn := rl.Allow("userA", t0.Add(d*time.Second)); warn {
			t.Fatalf("continuous spam at +%v must not re-warn", d*time.Second)
		}
	}
	// A full silent cooldown lets the sender through and re-arms the warning.
	if allowed, warn := rl.Allow("userA", t0.Add(41*time.Second)); !allowed || warn {
		t.Fatal("message after a full silent cooldown must pass without warning")
	}
	if _, warn := rl.Allow("userA", t0.Add(43*time.Second)); !warn {
		t.Fatal("a new spam burst after recovery should warn again")
	}
}

func TestRateLimiterAllowsAfterFullSilence(t *testing.T) {
	rl := NewRateLimiter(10 * time.Second)
	t0 := time.Unix(1700000000, 0)
	rl.Allow("userA", t0)
	rl.Allow("userA", t0.Add(3*time.Second)) // blocked, slides timer to t0+3
	if allowed, _ := rl.Allow("userA", t0.Add(12*time.Second)); allowed {
		t.Fatal("9s of silence after the last spam is still within cooldown")
	}
	if allowed, _ := rl.Allow("userA", t0.Add(23*time.Second)); !allowed {
		t.Fatal("10s of silence after the last message must be allowed again")
	}
}

func TestRateLimiterIsIndependentPerSender(t *testing.T) {
	rl := NewRateLimiter(10 * time.Second)
	t0 := time.Unix(1700000000, 0)
	rl.Allow("userA", t0)
	if allowed, _ := rl.Allow("userB", t0.Add(time.Second)); !allowed {
		t.Fatal("one sender spamming must not block another sender")
	}
}

func TestRateLimiterDisabledWithZeroCooldown(t *testing.T) {
	rl := NewRateLimiter(0)
	t0 := time.Unix(1700000000, 0)
	for i := 0; i < 5; i++ {
		if allowed, warn := rl.Allow("userA", t0.Add(time.Duration(i)*time.Second)); !allowed || warn {
			t.Fatal("zero cooldown must disable rate limiting entirely")
		}
	}
}

func TestSpamMiddlewareOwnerBypassAndPipelineStop(t *testing.T) {
	rl := NewRateLimiter(10 * time.Second)
	mw := rl.Middleware()
	ctx := context.Background()

	owner := &IncomingContext{IsOwner: true, BotDirected: true, SenderJID: types.NewJID("owner", types.DefaultUserServer)}
	for i := 0; i < 5; i++ {
		if !mw(ctx, owner) {
			t.Fatal("owner must bypass the spam cooldown")
		}
	}

	user := &IncomingContext{BotDirected: true, SenderJID: types.NewJID("userA", types.DefaultUserServer)}
	if !mw(ctx, user) {
		t.Fatal("first message from a regular sender must pass")
	}
	if mw(ctx, user) {
		t.Fatal("a spam message must stop the pipeline")
	}
}

func TestSpamMiddlewareIgnoresNonBotDirectedMessages(t *testing.T) {
	rl := NewRateLimiter(10 * time.Second)
	mw := rl.Middleware()
	ctx := context.Background()

	// Ordinary group chatter (no command, no reply to the bot) must never be
	// rate-limited or warned, no matter how fast it arrives.
	chatter := &IncomingContext{SenderJID: types.NewJID("userA", types.DefaultUserServer)}
	for i := 0; i < 10; i++ {
		if !mw(ctx, chatter) {
			t.Fatalf("non-bot-directed message %d must pass untouched", i)
		}
	}
	// Chatter must not consume cooldown state: the first bot-directed message
	// right afterwards is still allowed.
	directed := &IncomingContext{BotDirected: true, SenderJID: types.NewJID("userA", types.DefaultUserServer)}
	if !mw(ctx, directed) {
		t.Fatal("first bot-directed message after plain chatter must pass")
	}
	if mw(ctx, directed) {
		t.Fatal("a rapid second bot-directed message must still be blocked")
	}
}
