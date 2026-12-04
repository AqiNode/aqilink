package broker

import (
	"bufio"
	"context"
	"encoding/json"
	"net"
	"path/filepath"
	"testing"
	"time"

	"github.com/ollytechie/aqilink/internal/proto"
)

func TestClientDoAndSubscribe(t *testing.T) {
	dir := t.TempDir()
	store, err := OpenStore(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	b := New(store, nil, DefaultLimits())
	defer b.Close()
	sock := filepath.Join(dir, "test.sock")
	srv := NewServer(b, sock)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	errCh := make(chan error, 1)
	go func() { errCh <- srv.Serve(ctx) }()
	for i := 0; i < 50; i++ {
		if c, err := Dial(sock); err == nil {
			_ = c.Close()
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	c, err := Dial(sock)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := c.Do("ping", nil)
	if err != nil {
		_ = c.Close()
		t.Fatal(err)
	}
	if !resp.OK {
		_ = c.Close()
		t.Fatalf("ping not ok: %+v", resp)
	}
	_ = c.Close()

	sub, err := Dial(sock)
	if err != nil {
		t.Fatal(err)
	}
	got := make(chan Event, 1)
	subDone := make(chan struct{})
	go func() {
		defer close(subDone)
		_ = sub.Subscribe(nil, func(ev Event) error {
			if ev.Type == "session.registered" {
				select {
				case got <- ev:
				default:
				}
			}
			return nil
		})
	}()
	time.Sleep(20 * time.Millisecond)
	if _, err := b.Register(ctx, SessionRecord{ID: "s1", Agent: "claude"}); err != nil {
		_ = sub.Close()
		t.Fatal(err)
	}
	select {
	case ev := <-got:
		if ev.Session == nil || ev.Session.ID != "s1" {
			_ = sub.Close()
			t.Fatalf("unexpected event: %+v", ev)
		}
	case <-time.After(1 * time.Second):
		_ = sub.Close()
		t.Fatal("timed out waiting for subscribe event")
	}

	_ = sub.Close()
	<-subDone
	cancel()
	_ = srv.Close()
	<-errCh
}

func TestSocketDeliverer(t *testing.T) {
	dir := t.TempDir()
	sock := filepath.Join(dir, "control.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	received := make(chan proto.Request, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		sc := bufio.NewScanner(conn)
		if !sc.Scan() {
			return
		}
		var req proto.Request
		if err := json.Unmarshal(sc.Bytes(), &req); err != nil {
			return
		}
		received <- req
		_ = json.NewEncoder(conn).Encode(proto.Response{OK: true})
	}()

	d := NewSocketDeliverer(func(id string) (SessionRecord, bool) {
		if id == "s1" {
			return SessionRecord{ID: "s1", ControlSocket: sock}, true
		}
		return SessionRecord{}, false
	})
	if !d.Ready("s1") {
		t.Fatal("expected ready")
	}
	if d.Ready("missing") {
		t.Fatal("expected not ready")
	}
	err = d.Deliver(context.Background(), "s1", proto.Message{ID: "m1", From: "u", To: "s1", Kind: proto.KindTask, Body: "hello"})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case req := <-received:
		if req.Op != "inject" {
			t.Fatalf("op=%q", req.Op)
		}
		if req.Payload["body"] != "hello" {
			t.Fatalf("body=%v", req.Payload["body"])
		}
	case <-time.After(1 * time.Second):
		t.Fatal("timed out")
	}
}
