package broker

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/ollytechie/aqilink/internal/proto"
)

type Server struct {
	broker   *Broker
	listener net.Listener
	socket   string
}

func NewServer(b *Broker, socket string) *Server {
	return &Server{broker: b, socket: socket}
}

func (s *Server) Serve(ctx context.Context) error {
	if err := EnsureRuntimeDir(); err != nil {
		return err
	}
	_ = os.Remove(s.socket)
	ln, err := net.Listen("unix", s.socket)
	if err != nil {
		return err
	}
	s.listener = ln
	if err := os.Chmod(s.socket, 0600); err != nil {
		_ = ln.Close()
		return fmt.Errorf("chmod socket: %w", err)
	}
	log.Printf("aqilink daemon listening on %s", s.socket)

	go func() {
		<-ctx.Done()
		_ = ln.Close()
	}()

	var wg sync.WaitGroup
	for {
		conn, err := ln.Accept()
		if err != nil {
			select {
			case <-ctx.Done():
				wg.Wait()
				return nil
			default:
			}
			return err
		}
		wg.Add(1)
		go func(c net.Conn) {
			defer wg.Done()
			s.handleConn(ctx, c)
		}(conn)
	}
}

func (s *Server) Close() error {
	if s.listener != nil {
		return s.listener.Close()
	}
	return nil
}

func (s *Server) handleConn(ctx context.Context, conn net.Conn) {
	defer conn.Close()
	sc := bufio.NewScanner(conn)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	enc := json.NewEncoder(conn)
	for sc.Scan() {
		var req proto.Request
		if err := json.Unmarshal(sc.Bytes(), &req); err != nil {
			_ = enc.Encode(proto.Response{OK: false, Error: "invalid request"})
			continue
		}
		resp, stream := s.handle(ctx, req, conn)
		if err := enc.Encode(resp); err != nil {
			return
		}
		if stream != nil {
			stream(enc)
			return
		}
	}
}

func (s *Server) handle(ctx context.Context, req proto.Request, conn net.Conn) (proto.Response, func(*json.Encoder)) {
	switch req.Op {
	case "ping":
		return proto.Response{OK: true, Payload: map[string]any{"pong": true}}, nil
	case "register":
		var sr SessionRecord
		b, _ := json.Marshal(req.Payload)
		if err := json.Unmarshal(b, &sr); err != nil {
			return proto.Response{OK: false, Error: "invalid register payload"}, nil
		}
		got, err := s.broker.Register(ctx, sr)
		if err != nil {
			return proto.Response{OK: false, Error: err.Error()}, nil
		}
		return proto.Response{OK: true, Payload: toMap(got)}, nil
	case "heartbeat":
		id, _ := req.Payload["id"].(string)
		if err := s.broker.Heartbeat(ctx, id); err != nil {
			return proto.Response{OK: false, Error: err.Error()}, nil
		}
		return proto.Response{OK: true}, nil
	case "deregister":
		id, _ := req.Payload["id"].(string)
		if err := s.broker.Deregister(ctx, id); err != nil {
			return proto.Response{OK: false, Error: err.Error()}, nil
		}
		return proto.Response{OK: true}, nil
	case "list":
		sessions, err := s.broker.List(ctx)
		if err != nil {
			return proto.Response{OK: false, Error: err.Error()}, nil
		}
		items := make([]any, 0, len(sessions))
		for _, sess := range sessions {
			items = append(items, toMap(sess))
		}
		return proto.Response{OK: true, Payload: map[string]any{"sessions": items}}, nil
	case "send":
		var m proto.Message
		b, _ := json.Marshal(req.Payload)
		if err := json.Unmarshal(b, &m); err != nil {
			return proto.Response{OK: false, Error: "invalid send payload"}, nil
		}
		if m.To == "" {
			return proto.Response{OK: false, Error: "send payload requires to"}, nil
		}
		got, err := s.broker.Send(ctx, m)
		if err != nil {
			return proto.Response{OK: false, Error: err.Error()}, nil
		}
		return proto.Response{OK: true, Payload: toMap(got)}, nil
	case "subscribe":
		ch, cancel := s.broker.Subscribe()
		return proto.Response{OK: true, Payload: map[string]any{"type": "subscribed"}}, func(enc *json.Encoder) {
			defer cancel()
			for {
				select {
				case <-ctx.Done():
					return
				case ev, ok := <-ch:
					if !ok {
						return
					}
					resp := proto.Response{OK: true, Payload: toMap(ev)}
					if err := enc.Encode(resp); err != nil {
						return
					}
				}
			}
		}
	default:
		return proto.Response{OK: false, Error: fmt.Sprintf("unknown op: %s", req.Op)}, nil
	}
}

func toMap(v any) map[string]any {
	b, err := json.Marshal(v)
	if err != nil {
		return map[string]any{"_error": err.Error()}
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		return map[string]any{"_error": err.Error()}
	}
	return m
}

func RunDaemon(ctx context.Context) error {
	if err := EnsureStateDir(); err != nil {
		return err
	}
	store, err := OpenStore(DBPath())
	if err != nil {
		return err
	}
	b := New(store, nil, DefaultLimits())
	b.SetDeliverer(NewSocketDeliverer(func(id string) (SessionRecord, bool) {
		return b.GetSession(context.Background(), id)
	}))
	defer b.Close()

	// reap dead sessions periodically
	go func() {
		t := time.NewTicker(5 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				_ = b.ReapDead(ctx)
			}
		}
	}()

	srv := NewServer(b, SocketPath())
	// clean up stale socket on exit
	defer func() {
		_ = srv.Close()
		if filepath.Dir(srv.socket) != "" {
			_ = os.Remove(srv.socket)
		}
	}()
	return srv.Serve(ctx)
}
