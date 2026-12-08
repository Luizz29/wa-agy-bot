package features

import (
	"path/filepath"
	"testing"
)

func TestCreateSlotCoinRequestsFansOutAndRetryDoesNotDuplicate(t *testing.T) {
	store, err := NewSocialStore(filepath.Join(t.TempDir(), "social.json"))
	if err != nil {
		t.Fatal(err)
	}
	approvers := []SlotApprover{{JID: "628222@s.whatsapp.net", Name: "222"}, {JID: "628333@s.whatsapp.net", Name: "333"}}
	created, total, ok := store.CreateSlotCoinRequests("628111@s.whatsapp.net", "Requester", "group@g.us", 700, approvers)
	if !ok || total != 2 || len(created) != 2 {
		t.Fatalf("first fanout = %+v total=%d ok=%v", created, total, ok)
	}
	retry, retryTotal, ok := store.CreateSlotCoinRequests("628111@s.whatsapp.net", "Requester", "group@g.us", 700, approvers)
	if !ok || retryTotal != 2 || len(retry) != 2 {
		t.Fatalf("retry = %+v total=%d ok=%v", retry, retryTotal, ok)
	}
	for _, request := range retry {
		if request.Status != slotRequestPending || request.Amount != 700 || request.GroupJID != "group@g.us" {
			t.Fatalf("invalid pending request: %+v", request)
		}
	}
}

func TestBulkSlotRequestsCanBeListedAndApprovedByID(t *testing.T) {
	store, err := NewSocialStore(filepath.Join(t.TempDir(), "social.json"))
	if err != nil {
		t.Fatal(err)
	}
	approvers := []SlotApprover{{JID: "628222@s.whatsapp.net", Name: "Approver 1"}, {JID: "628333@s.whatsapp.net", Name: "Approver 2"}}
	created, _, ok := store.CreateSlotCoinRequests("628111@s.whatsapp.net", "Requester", "group@g.us", 100, approvers)
	if !ok || len(created) != 2 {
		t.Fatalf("created=%+v ok=%v", created, ok)
	}
	pending := store.PendingSlotCoinRequestsForApprover("628222@s.whatsapp.net", "group@g.us")
	if len(pending) != 1 {
		t.Fatalf("pending=%+v", pending)
	}
	approved, ok := store.ApproveSlotCoinRequestByID("628222@s.whatsapp.net", "group@g.us", pending[0].ID)
	if !ok || approved.Status != slotRequestApproved {
		t.Fatalf("approved=%+v ok=%v", approved, ok)
	}
	retry, _, ok := store.CreateSlotCoinRequests("628111@s.whatsapp.net", "Requester", "group@g.us", 100, approvers)
	if !ok || len(retry) != 1 || retry[0].ApproverJID != "628333@s.whatsapp.net" {
		t.Fatalf("retry after partial approval = %+v", retry)
	}
	if got := store.GetProfile("628111@s.whatsapp.net", "Requester").Coins; got != 300 {
		t.Fatalf("requester balance=%d, want 300", got)
	}
}

func TestCreateSlotCoinRequestsRejectsConflictingPendingAmount(t *testing.T) {
	store, err := NewSocialStore(filepath.Join(t.TempDir(), "social.json"))
	if err != nil {
		t.Fatal(err)
	}
	approver := []SlotApprover{{JID: "628222@s.whatsapp.net", Name: "222"}}
	if _, _, ok := store.CreateSlotCoinRequests("628111@s.whatsapp.net", "Requester", "group@g.us", 700, approver); !ok {
		t.Fatal("initial request failed")
	}
	if _, _, ok := store.CreateSlotCoinRequests("628111@s.whatsapp.net", "Requester", "group@g.us", 800, approver); ok {
		t.Fatal("conflicting pending amount should be rejected")
	}
}
