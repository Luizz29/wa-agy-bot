package features

import (
	"path/filepath"
	"testing"
)

func TestRedeemAdminMatchesConfiguredWhatsAppNumber(t *testing.T) {
	if !isRedeemAdmin("6285109530999") {
		t.Fatal("configured admin was rejected")
	}
	if isRedeemAdmin("085109530999") || isRedeemAdmin("6285109530998") {
		t.Fatal("non-canonical or different number was accepted")
	}
}

func TestRedeemRequestStaysPendingWithoutDeductingCoinsThenApprovalDeductsOnce(t *testing.T) {
	store, err := NewSocialStore(filepath.Join(t.TempDir(), "social.json"))
	if err != nil {
		t.Fatal(err)
	}
	store.AddReward("u@s.whatsapp.net", "U", 0, 50000, false)

	req, prof, ok := store.CreateRedeemRequest("u@s.whatsapp.net", "U", "AI Gemini Pro")
	if !ok || req.ID == "" || req.Status != redeemPending {
		t.Fatalf("request=%+v ok=%v", req, ok)
	}
	if prof.Coins != 50200 {
		t.Fatalf("pending request deducted coins: %d", prof.Coins)
	}

	approved, updated, ok := store.ApproveRedeemRequest(req.ID)
	if !ok || approved.Status != redeemApproved || updated.Coins != 200 {
		t.Fatalf("approved=%+v profile=%+v ok=%v", approved, updated, ok)
	}
	if _, _, ok := store.ApproveRedeemRequest(req.ID); ok {
		t.Fatal("same request approved twice")
	}
}

func TestRedeemRequestRequiresBalanceAndOnlyOnePendingPerUser(t *testing.T) {
	store, err := NewSocialStore(filepath.Join(t.TempDir(), "social.json"))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, ok := store.CreateRedeemRequest("poor@s.whatsapp.net", "Poor", "AI Gemini Pro"); ok {
		t.Fatal("accepted insufficient balance")
	}
	store.AddReward("u@s.whatsapp.net", "U", 0, 50000, false)
	if _, _, ok := store.CreateRedeemRequest("u@s.whatsapp.net", "U", "AI Gemini Pro"); !ok {
		t.Fatal("request rejected")
	}
	if _, _, ok := store.CreateRedeemRequest("u@s.whatsapp.net", "U", "AI Gemini Plus"); ok {
		t.Fatal("accepted second pending request")
	}
}

func TestRedeemRequestsPersistAcrossStoreReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "social.json")
	store, err := NewSocialStore(path)
	if err != nil {
		t.Fatal(err)
	}
	store.AddReward("u@s.whatsapp.net", "U", 0, 50000, false)
	req, _, ok := store.CreateRedeemRequest("u@s.whatsapp.net", "U", "ChatGPT $50 credit")
	if !ok {
		t.Fatal("request rejected")
	}
	reloaded, err := NewSocialStore(path)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := reloaded.GetRedeemRequest(req.ID)
	if !ok || got.Status != redeemPending {
		t.Fatalf("reloaded request=%+v ok=%v", got, ok)
	}
}
