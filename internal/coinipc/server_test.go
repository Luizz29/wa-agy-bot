package coinipc

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func socketPath(t *testing.T) string {
	t.Helper()
	path := filepath.Join(os.Getenv("TMPDIR"), fmt.Sprintf("ci-%d", os.Getpid()))
	if err := os.MkdirAll(path, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(path) })
	return filepath.Join(path, "c.sock")
}

func TestServerUsesLiveStoreHandlerAndReturnsBalance(t *testing.T) {
	path := socketPath(t)
	called := false
	server, err := Listen(path, os.Getuid(), func(phone string, amount int) (int, error) {
		called = true
		if phone != "628123456789" || amount != 700 {
			t.Fatalf("got %q, %d", phone, amount)
		}
		return 900, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go server.Serve(ctx)
	waitForSocket(t, path)
	conn, err := net.Dial("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := conn.Write([]byte(`{"phone":"628123456789","amount":700}`)); err != nil {
		t.Fatal(err)
	}
	if err := conn.(*net.UnixConn).CloseWrite(); err != nil {
		t.Fatal(err)
	}
	var got struct {
		Coins int `json:"coins"`
	}
	if err := json.NewDecoder(conn).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if got.Coins != 900 || !called {
		t.Fatalf("response=%+v called=%v", got, called)
	}
}

func TestServerRejectsInvalidRequestsBeforeCallingStore(t *testing.T) {
	path := socketPath(t)
	called := false
	server, err := Listen(path, os.Getuid(), func(string, int) (int, error) { called = true; return 0, nil })
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go server.Serve(ctx)
	waitForSocket(t, path)
	for _, payload := range []string{`{"phone":"628123456789","amount":1000001}`, `{"phone":"628123456789","amount":0}`, `{"phone":"bad","amount":1}`, `{"phone":"628123456789","amount":1,"extra":true}`} {
		conn, err := net.Dial("unix", path)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = conn.Write([]byte(payload))
		_ = conn.(*net.UnixConn).CloseWrite()
		var response map[string]any
		_ = json.NewDecoder(conn).Decode(&response)
		_ = conn.Close()
	}
	if called {
		t.Fatal("invalid payload reached store handler")
	}
}

func waitForSocket(t *testing.T, path string) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(path); err == nil {
			return
		}
		time.Sleep(time.Millisecond * 5)
	}
	t.Fatal("socket did not become ready")
}
