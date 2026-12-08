package bot

import (
	"os"
	"path/filepath"
	"testing"

	"go.mau.fi/whatsmeow/types"
)

func TestAccessGateAuthorizesExactTokenAndPersistsCanonicalSender(t *testing.T) {
	path := filepath.Join(t.TempDir(), "authorized.json")
	gate := newAccessGate("secret", "dm-secret", path)
	jid := types.JID{User: "628123", Device: 4, Server: types.DefaultUserServer}
	if got := gate.Authorize(jid, "secret", true); got != accessAuthorized {
		t.Fatalf("Authorize() = %v, want authorized", got)
	}
	if !gate.Authorized(types.NewJID("628123", types.DefaultUserServer), true) {
		t.Fatal("canonical sender not authorized after device suffix normalization")
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != `{"group:628123@s.whatsapp.net":true}` {
		t.Fatalf("persisted state = %q, err=%v", got, err)
	}
}

func TestAccessGateRejectsWrongTokenAndDoesNotPersist(t *testing.T) {
	path := filepath.Join(t.TempDir(), "authorized.json")
	gate := newAccessGate("secret", "dm-secret", path)
	if got := gate.Authorize(types.NewJID("628123", types.DefaultUserServer), "nope", true); got != accessRejected {
		t.Fatalf("Authorize() = %v, want rejected", got)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("unexpected persistence: %v", err)
	}
}

func TestAccessGateMissingTokenFailsClosed(t *testing.T) {
	gate := newAccessGate("", "", filepath.Join(t.TempDir(), "authorized.json"))
	if got := gate.Authorize(types.NewJID("628123", types.DefaultUserServer), "!akses secret", true); got != accessUnavailable {
		t.Fatalf("Authorize() = %v, want unavailable", got)
	}
}

func TestAccessGateSeparatesGroupAndDMScopes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "authorized.json")
	gate := newAccessGate("group-secret", "dm-secret", path)
	jid := types.NewJID("628123", types.DefaultUserServer)
	if gate.Authorize(jid, "group-secret", true) != accessAuthorized {
		t.Fatal("group token rejected")
	}
	if gate.Authorized(jid, false) {
		t.Fatal("group authorization leaked into DM")
	}
	if gate.Authorize(jid, "dm-secret", false) != accessAuthorized {
		t.Fatal("DM token rejected")
	}
	if !gate.Authorized(jid, false) {
		t.Fatal("DM authorization missing")
	}
}
