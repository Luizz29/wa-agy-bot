package features

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestSlotConfigStoreCreatesDefaultsAndReloadsValidChanges(t *testing.T) {
	path := filepath.Join(t.TempDir(), "slots_config.json")
	store, err := NewSlotConfigStore(path)
	if err != nil {
		t.Fatal(err)
	}
	got := store.Current()
	if got.CostPerBid != 20 || !got.AllIn || len(got.Multipliers) == 0 || got.Multipliers[0] != 1 {
		t.Fatalf("unexpected default config: %+v", got)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("default config was not persisted: %v", err)
	}

	updated := SlotConfig{CostPerBid: 50, Multipliers: []int{2, 4, 8}, AllIn: false}
	raw, _ := json.Marshal(updated)
	if err := os.WriteFile(path, raw, 0o660); err != nil {
		t.Fatal(err)
	}
	got = store.Current()
	if got.CostPerBid != 50 || got.AllIn || len(got.Multipliers) != 3 || got.Multipliers[2] != 8 {
		t.Fatalf("live config was not reloaded: %+v", got)
	}

	if err := os.WriteFile(path, []byte(`{"cost_per_bid":null,"multipliers":[1],"all_in":true}`), 0o660); err != nil {
		t.Fatal(err)
	}
	if gotAfterInvalid := store.Current(); gotAfterInvalid.CostPerBid != 50 {
		t.Fatalf("invalid update replaced last-good config: %+v", gotAfterInvalid)
	}
}

func TestSlotConfigRejectsInvalidStartupSchema(t *testing.T) {
	for name, raw := range map[string]string{
		"missing field":  `{"cost_per_bid":20,"multipliers":[1]}`,
		"null list":      `{"cost_per_bid":20,"multipliers":null,"all_in":true}`,
		"bad multiplier": `{"cost_per_bid":20,"multipliers":[3],"all_in":true}`,
		"extra field":    `{"cost_per_bid":20,"multipliers":[1],"all_in":true,"x":1}`,
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "slots_config.json")
			if err := os.WriteFile(path, []byte(raw), 0o660); err != nil {
				t.Fatal(err)
			}
			if _, err := NewSlotConfigStore(path); err == nil {
				t.Fatal("expected invalid config to fail startup")
			}
		})
	}
}

func TestParseSlotBetSupportsConfiguredMultipliersAndAllIn(t *testing.T) {
	cfg := SlotConfig{CostPerBid: 20, Multipliers: []int{1, 2, 4, 8}, AllIn: true}
	tests := []struct {
		raw     string
		balance int
		stake   int
		label   string
	}{
		{"", 150, 20, "x1"},
		{"x2", 150, 40, "x2"},
		{"4", 150, 80, "x4"},
		{"all-in", 150, 150, "all-in"},
	}
	for _, tt := range tests {
		bet, err := parseSlotBet(tt.raw, cfg, tt.balance)
		if err != nil {
			t.Fatalf("parseSlotBet(%q): %v", tt.raw, err)
		}
		if bet.Stake != tt.stake || bet.Label != tt.label {
			t.Fatalf("parseSlotBet(%q) = %+v", tt.raw, bet)
		}
	}
	for _, raw := range []string{"x3", "x8", "allin-nope"} {
		balance := 150
		if raw == "x8" {
			balance = 100
		}
		if _, err := parseSlotBet(raw, cfg, balance); err == nil {
			t.Fatalf("parseSlotBet(%q) should fail", raw)
		}
	}
}

func TestParseSlotBetAcceptsPlayerProvidedMultiplier(t *testing.T) {
	cfg := SlotConfig{CostPerBid: 20, Multipliers: []int{1, 2, 4, 8}, AllIn: true}
	bet, err := parseSlotBet("x66", cfg, 2000)
	if err != nil {
		t.Fatalf("parseSlotBet(x66): %v", err)
	}
	if bet.Multiplier != 66 || bet.Stake != 1320 || bet.Label != "x66" {
		t.Fatalf("unexpected bet: %+v", bet)
	}
}

func TestSlotCoinRequestPersistsAndApprovalTransfersOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "social.json")
	store, err := NewSocialStore(path)
	if err != nil {
		t.Fatal(err)
	}
	requester, approver := "6281111111111@s.whatsapp.net", "6282222222222@s.whatsapp.net"
	store.AddReward(approver, "Approver", 0, 1000, false)
	req, ok := store.CreateSlotCoinRequest(requester, "Requester", approver, "Approver", "120363000000000000-0@g.us", 500)
	if !ok || req.Status != slotRequestPending {
		t.Fatalf("request=%+v ok=%v", req, ok)
	}
	if got := store.GetProfile(approver, "Approver").Coins; got != 1200 {
		t.Fatalf("pending altered balance: %d", got)
	}
	reloaded, err := NewSocialStore(path)
	if err != nil {
		t.Fatal(err)
	}
	gotReq, ok := reloaded.ApproveSlotCoinRequest(approver, "120363000000000000-0@g.us", 500)
	if !ok || gotReq.Status != slotRequestApproved {
		t.Fatalf("approval=%+v ok=%v request0=%+v", gotReq, ok, *reloaded.data.SlotRequests["1"])
	}
	if got := reloaded.GetProfile(approver, "Approver").Coins; got != 700 {
		t.Fatalf("approver balance=%d", got)
	}
	if got := reloaded.GetProfile(requester, "Requester").Coins; got != 700 {
		t.Fatalf("requester balance=%d", got)
	}
	if _, ok := reloaded.ApproveSlotCoinRequest(approver, "120363000000000000-0@g.us", 500); ok {
		t.Fatal("double approval succeeded")
	}
}

func TestSlotCoinApprovalRejectsUnauthorizedWrongGroupAndAmbiguousMatches(t *testing.T) {
	store, err := NewSocialStore(filepath.Join(t.TempDir(), "social.json"))
	if err != nil {
		t.Fatal(err)
	}
	approver := "6282222222222@s.whatsapp.net"
	store.AddReward(approver, "Approver", 0, 2000, false)
	store.CreateSlotCoinRequest("6281111111111@s.whatsapp.net", "R1", approver, "Approver", "g1@g.us", 500)
	store.CreateSlotCoinRequest("6284444444444@s.whatsapp.net", "R2", approver, "Approver", "g1@g.us", 500)
	if _, ok := store.ApproveSlotCoinRequest("6283333333333@s.whatsapp.net", "g1", 500); ok {
		t.Fatal("wrong approver accepted")
	}
	if _, ok := store.ApproveSlotCoinRequest(approver, "g2", 500); ok {
		t.Fatal("wrong group accepted")
	}
	if _, ok := store.ApproveSlotCoinRequest(approver, "g1", 500); ok {
		t.Fatal("ambiguous amount approved")
	}
}

func TestParseSlotCoinRequestRequiresSingleMentionAndPositiveAmount(t *testing.T) {
	for _, tt := range []struct {
		raw      string
		mentions int
		wantErr  bool
	}{
		{"request 500 @6281111111111", 1, false},
		{"request 0 @6281111111111", 1, true},
		{"request 500 @6281111111111", 2, true},
		{"request 500 6281111111111", 0, true},
	} {
		_, err := parseSlotCoinRequest(tt.raw, tt.mentions)
		if (err != nil) != tt.wantErr {
			t.Errorf("parseSlotCoinRequest err=%v", err)
		}
	}
}

func TestDecodeSlotConfigSupportsOptionalDashboardPrankToggle(t *testing.T) {
	legacy, err := decodeSlotConfig([]byte(`{"cost_per_bid":20,"multipliers":[1,2],"all_in":true}`))
	if err != nil || legacy.PrankEnabled {
		t.Fatalf("legacy config should default prank off: %+v, err=%v", legacy, err)
	}
	enabled, err := decodeSlotConfig([]byte(`{"cost_per_bid":20,"multipliers":[1,2],"all_in":true,"prank_enabled":true,"hama_sticker_enabled":true}`))
	if err != nil || !enabled.PrankEnabled || !enabled.HamaStickerEnabled {
		t.Fatalf("enabled config not loaded: %+v, err=%v", enabled, err)
	}
	for _, raw := range []string{
		`{"cost_per_bid":20,"multipliers":[1,2],"all_in":true,"prank_enabled":null}`,
		`{"cost_per_bid":20,"multipliers":[1,2],"all_in":true,"prank_enabled":"yes"}`,
		`{"cost_per_bid":20,"multipliers":[1,2],"all_in":true,"unexpected":false}`,
		`{"cost_per_bid":20,"multipliers":[1,2],"all_in":true,"hama_sticker_enabled":"yes"}`,
	} {
		if _, err := decodeSlotConfig([]byte(raw)); err == nil {
			t.Errorf("invalid config accepted: %s", raw)
		}
	}
}

func TestSlotConfigStoreReloadsDashboardPrankToggleWithoutRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "slots_config.json")
	store, err := NewSlotConfigStore(path)
	if err != nil {
		t.Fatal(err)
	}
	cfg := store.Current()
	if cfg.PrankEnabled {
		t.Fatal("prank toggle should default off")
	}
	cfg.PrankEnabled = true
	cfg.HamaStickerEnabled = true
	if err := writeSlotConfigAtomic(path, cfg); err != nil {
		t.Fatal(err)
	}
	current := store.Current()
	if !current.PrankEnabled || !current.HamaStickerEnabled {
		t.Fatalf("store did not pick up dashboard toggles without restart: %+v", current)
	}
}

func TestSlotForcedLossOnlyForConfiguredPlayerAboveSingleMultiplier(t *testing.T) {
	for _, multiplier := range []int{2, 4, 6, 8} {
		if !slotForcedLoss("6289601619016", multiplier, true) {
			t.Errorf("configured player multiplier x%d should force a loss", multiplier)
		}
	}
	if slotForcedLoss("6289601619016", 4, false) {
		t.Fatal("disabled toggle must leave outcomes random")
	}
	if slotForcedLoss("6289601619016", 1, true) {
		t.Fatal("single multiplier must remain random")
	}
	if slotForcedLoss("6289601619017", 4, true) {
		t.Fatal("other players must remain unaffected")
	}
}

func TestSlotBalanceTauntOnlyAtTenCoins(t *testing.T) {
	if got := slotBalanceTaunt(10); got != "\n*GOBLOK RUNGKAT*" {
		t.Fatalf("taunt at 10 coins = %q", got)
	}
	for _, balance := range []int{9, 11, 0, 100} {
		if got := slotBalanceTaunt(balance); got != "" {
			t.Fatalf("taunt at %d coins = %q, want empty", balance, got)
		}
	}
}

func TestSlotCoinDeltaScalesWithStake(t *testing.T) {
	if got := slotCoinDelta(40, slotLoss); got != -40 {
		t.Fatalf("loss delta = %d, want -40", got)
	}
	if got := slotCoinDelta(40, slotPair); got != 70 {
		t.Fatalf("pair delta = %d, want 70", got)
	}
	if got := slotCoinDelta(40, slotJackpot); got != 500 {
		t.Fatalf("jackpot delta = %d, want 500", got)
	}
}

func TestSocialStoreAppliesSlotRewardOnlyWhenBalanceIsSufficient(t *testing.T) {
	store, err := NewSocialStore(filepath.Join(t.TempDir(), "social.json"))
	if err != nil {
		t.Fatal(err)
	}
	profile, ok := store.ApplyRewardIfBalanceAtLeast("u@s.whatsapp.net", "U", 40, 5, -40)
	if !ok || profile.Coins != 160 || profile.XP != 5 {
		t.Fatalf("first bet = %+v, %v", profile, ok)
	}
	profile, ok = store.ApplyRewardIfBalanceAtLeast("u@s.whatsapp.net", "U", 180, 100, 500)
	if ok || profile.Coins != 160 || profile.XP != 5 {
		t.Fatalf("insufficient bet changed profile: %+v, %v", profile, ok)
	}
}

func TestSlotBetRequiresAtLeastTenCoins(t *testing.T) {
	cfg := SlotConfig{CostPerBid: 20, Multipliers: []int{1}, AllIn: true}
	if _, err := parseSlotBet("all-in", cfg, 9); err == nil {
		t.Fatal("balance 9 should not be eligible")
	}
	bet, err := parseSlotBet("all-in", cfg, 10)
	if err != nil || bet.Stake != 10 {
		t.Fatalf("bet=%+v err=%v", bet, err)
	}
}

func TestGetOrCreateRepairsZeroCoinProfile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "social.json")
	raw := []byte(`{"users":{"u@s.whatsapp.net":{"jid":"u@s.whatsapp.net","coins":0}},"afk":{},"groups":{}}`)
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	store, err := NewSocialStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := store.GetProfile("u@s.whatsapp.net", "U").Coins; got != 200 {
		t.Fatalf("coins=%d, want 200", got)
	}
}
