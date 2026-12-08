package bot

import (
	"context"
	"path/filepath"
	"testing"

	waLog "go.mau.fi/whatsmeow/util/log"
)

func TestOpenSQLStorePureGoSQLite(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "test_session.db")

	container, err := OpenSQLStore(ctx, dbPath, waLog.Noop)
	if err != nil {
		t.Fatalf("OpenSQLStore failed: %v", err)
	}
	defer container.Close()

	device, err := container.GetFirstDevice(ctx)
	if err != nil {
		t.Fatalf("GetFirstDevice failed: %v", err)
	}
	if device == nil {
		t.Fatal("expected non-nil device store")
	}
}
