package coinipc

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"syscall"
)

const maxRequestBytes = 1024

var phonePattern = regexp.MustCompile(`^[1-9][0-9]{7,14}$`)

type Handler func(phone string, amount int) (int, error)
type Server struct {
	path      string
	uid       uint32
	handler   Handler
	listener  *net.UnixListener
	closeOnce sync.Once
}

func Listen(path string, allowedUID int, handler Handler) (*Server, error) {
	if !filepath.IsAbs(path) || allowedUID < 0 || handler == nil {
		return nil, errors.New("invalid IPC server configuration")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o770); err != nil {
		return nil, err
	}
	_ = os.Remove(path)
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return nil, err
	}
	if err := os.Chmod(path, 0o660); err != nil {
		listener.Close()
		os.Remove(path)
		return nil, err
	}
	return &Server{path: path, uid: uint32(allowedUID), handler: handler, listener: listener}, nil
}
func (s *Server) Serve(ctx context.Context) error {
	go func() { <-ctx.Done(); _ = s.Close() }()
	for {
		conn, err := s.listener.AcceptUnix()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		go s.handle(conn)
	}
}
func (s *Server) Close() error {
	var err error
	s.closeOnce.Do(func() { err = s.listener.Close(); _ = os.Remove(s.path) })
	return err
}

type request struct {
	Phone  string `json:"phone"`
	Amount int    `json:"amount"`
}

func (s *Server) handle(conn *net.UnixConn) {
	defer conn.Close()
	if !authorized(conn, s.uid) {
		writeError(conn)
		return
	}
	data, err := io.ReadAll(io.LimitReader(conn, maxRequestBytes+1))
	if err != nil || len(data) > maxRequestBytes {
		writeError(conn)
		return
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var req request
	if dec.Decode(&req) != nil || !phonePattern.MatchString(req.Phone) || req.Amount < 1 || req.Amount > 1_000_000 {
		writeError(conn)
		return
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		writeError(conn)
		return
	}
	coins, err := s.handler(req.Phone, req.Amount)
	if err != nil || coins < 0 {
		writeError(conn)
		return
	}
	_ = json.NewEncoder(conn).Encode(map[string]int{"coins": coins})
}
func authorized(conn *net.UnixConn, uid uint32) bool {
	raw, err := conn.SyscallConn()
	if err != nil {
		return false
	}
	ok := false
	_ = raw.Control(func(fd uintptr) {
		cred, e := syscall.GetsockoptUcred(int(fd), syscall.SOL_SOCKET, syscall.SO_PEERCRED)
		ok = e == nil && cred.Uid == uid
	})
	return ok
}
func writeError(w io.Writer) {
	_ = json.NewEncoder(w).Encode(map[string]string{"error": "request rejected"})
}
