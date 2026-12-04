package broker

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/ollytechie/aqilink/internal/proto"
)

type fakeDeliverer struct {
	mu      sync.Mutex
	ready   map[string]bool
	delivered []proto.Message
}

func (f *fakeDeliverer) Ready(id string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.ready[id]
}
func (f *fakeDeliverer) Deliver(_ context.Context, _ string, m proto.Message) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.delivered = append(f.delivered, m)
	return nil
}
func (f *fakeDeliverer) setReady(id string, v bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.ready[id] = v
}
func (f *fakeDeliverer) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.delivered)
}

func newTestBroker(t *testing.T, d Deliverer) *Broker {
	t.Helper()
	store, err := OpenStore(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return New(store, d, DefaultLimits())
}

func TestRegisterListDeregister(t *testing.T) {
	b := newTestBroker(t, nil)
	ctx := context.Background()
	_, err := b.Register(ctx, SessionRecord{ID: "claude-1", Agent: "claude", PID: 123, Cwd: "/tmp", Connectable: true})
	if err != nil {
		t.Fatal(err)
	}
	got, err := b.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != "claude-1" {
		t.Fatalf("unexpected list: %+v", got)
	}
	if err := b.Deregister(ctx, "claude-1"); err != nil {
		t.Fatal(err)
	}
	got, _ = b.List(ctx)
	if len(got) != 0 {
		t.Fatalf("expected empty, got %+v", got)
	}
}

func TestSendDeliversWhenReady(t *testing.T) {
	d := &fakeDeliverer{ready: map[string]bool{"codex-1": true}}
	b := newTestBroker(t, d)
	ctx := context.Background()
	_, _ = b.Register(ctx, SessionRecord{ID: "claude-1", Agent: "claude"})
	_, _ = b.Register(ctx, SessionRecord{ID: "codex-1", Agent: "codex", Connectable: true})

	m, err := b.Send(ctx, proto.Message{From: "claude-1", To: "codex-1", Kind: proto.KindTask, Body: "hello", TS: time.Now().UTC()})
	if err != nil {
		t.Fatal(err)
	}
	if m.ID == "" {
		t.Fatal("expected id")
	}
	if d.count() != 1 {
		t.Fatalf("expected 1 delivery, got %d", d.count())
	}
}

func TestQueuedUntilReady(t *testing.T) {
	d := &fakeDeliverer{ready: map[string]bool{"codex-1": false}}
	b := newTestBroker(t, d)
	ctx := context.Background()
	_, _ = b.Register(ctx, SessionRecord{ID: "codex-1", Agent: "codex", Connectable: true})

	_, err := b.Send(ctx, proto.Message{From: "claude-1", To: "codex-1", Kind: proto.KindTask, Body: "wait", TS: time.Now().UTC()})
	if err != nil {
		t.Fatal(err)
	}
	if d.count() != 0 {
		t.Fatalf("expected 0 deliveries while not ready, got %d", d.count())
	}
	d.setReady("codex-1", true)
	b.flushQueued(ctx, "codex-1")
	if d.count() != 1 {
		t.Fatalf("expected 1 delivery after flush, got %d", d.count())
	}
}

func TestMessagesPersisted(t *testing.T) {
	d := &fakeDeliverer{ready: map[string]bool{"codex-1": true}}
	dir := t.TempDir()
	store, err := OpenStore(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	b := New(store, d, DefaultLimits())
	ctx := context.Background()
	_, _ = b.Send(ctx, proto.Message{From: "claude-1", To: "codex-1", Kind: proto.KindTask, Body: "persist me", TS: time.Now().UTC()})
	_ = b.Close()

	store2, err := OpenStore(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store2.Close()
	msgs, err := store2.AllQueuedMessages(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// delivered messages are marked delivered, so queued may be empty; check DB directly
	var count int
	row := store2.db.QueryRow(`SELECT COUNT(*) FROM messages`)
	if err := row.Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("expected 1 persisted message, got %d", count)
	}
	_ = msgs
}

func TestBroadcastFansOutAndMarksOriginalHandled(t *testing.T) {
	d := &fakeDeliverer{ready: map[string]bool{"a": true, "b": true}}
	b := newTestBroker(t, d)
	ctx := context.Background()
	_, _ = b.Register(ctx, SessionRecord{ID: "src", Agent: "claude"})
	_, _ = b.Register(ctx, SessionRecord{ID: "a", Agent: "codex", Connectable: true})
	_, _ = b.Register(ctx, SessionRecord{ID: "b", Agent: "gemini", Connectable: true})

	_, err := b.Send(ctx, proto.Message{From: "src", To: "*", Kind: proto.KindTask, Body: "hi all", TS: time.Now().UTC()})
	if err != nil {
		t.Fatal(err)
	}
	if d.count() != 2 {
		t.Fatalf("expected 2 deliveries, got %d", d.count())
	}
	var queuedStar int
	row := b.store.db.QueryRow(`SELECT COUNT(*) FROM messages WHERE to_id='*' AND status='queued'`)
	if err := row.Scan(&queuedStar); err != nil {
		t.Fatal(err)
	}
	if queuedStar != 0 {
		t.Fatalf("expected no queued broadcast originals, got %d", queuedStar)
	}
}

func TestServerRejectsInvalidSendPayload(t *testing.T) {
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
		if _, err := os.Stat(sock); err == nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	c, err := Dial(sock)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := c.Do("send", map[string]any{"body": "missing to"})
	_ = c.Close()
	if err != nil {
		t.Fatal(err)
	}
	if resp.OK || resp.Error != "send payload requires to" {
		t.Fatalf("unexpected response: %+v", resp)
	}
	cancel()
	_ = srv.Close()
	<-errCh
}

func TestHopLimitExceededEmitsPause(t *testing.T) {
	d := &fakeDeliverer{ready: map[string]bool{"codex-1": true}}
	store, err := OpenStore(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	b := New(store, d, Limits{MaxMessagesPerMinute: 60, MaxHopsPerThread: 2, MaxMessagesPerGroup: 500})
	ctx := context.Background()
	_, _ = b.Register(ctx, SessionRecord{ID: "claude-1", Agent: "claude"})
	_, _ = b.Register(ctx, SessionRecord{ID: "codex-1", Agent: "codex", Connectable: true})

	ch, cancel := b.Subscribe()
	defer cancel()

	thread := "thread-1"
	if _, err := b.Send(ctx, proto.Message{From: "claude-1", To: "codex-1", Kind: proto.KindTask, Body: "1", Thread: thread, TS: time.Now().UTC()}); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Send(ctx, proto.Message{From: "claude-1", To: "codex-1", Kind: proto.KindTask, Body: "2", Thread: thread, TS: time.Now().UTC()}); err != nil {
		t.Fatal(err)
	}
	_, err = b.Send(ctx, proto.Message{From: "claude-1", To: "codex-1", Kind: proto.KindTask, Body: "3", Thread: thread, TS: time.Now().UTC()})
	if err == nil {
		t.Fatal("expected hop limit error")
	}

	sawPause := false
	deadline := time.After(500 * time.Millisecond)
	for !sawPause {
		select {
		case ev := <-ch:
			if ev.Type == "control.pause" || ev.Type == "limit.exceeded" {
				sawPause = true
			}
		case <-deadline:
			t.Fatal("expected pause/limit event")
		}
	}
}

func TestGroupMessageLimitPausesGroup(t *testing.T) {
	d := &fakeDeliverer{ready: map[string]bool{"codex-1": true}}
	store, err := OpenStore(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	b := New(store, d, Limits{MaxMessagesPerMinute: 60, MaxHopsPerThread: 50, MaxMessagesPerGroup: 2})
	ctx := context.Background()
	_, _ = b.Register(ctx, SessionRecord{ID: "claude-1", Agent: "claude"})
	_, _ = b.Register(ctx, SessionRecord{ID: "codex-1", Agent: "codex", Connectable: true})

	now := time.Now().UTC().Format(time.RFC3339Nano)
	if _, err := b.store.db.ExecContext(ctx, `INSERT INTO groups(id,name,mode,lead,task,paused,created_at) VALUES('g1','','','','',0,?)`, now); err != nil {
		t.Fatal(err)
	}
	if _, err := b.store.db.ExecContext(ctx, `INSERT INTO group_members(group_id,session_id) VALUES('g1','claude-1')`); err != nil {
		t.Fatal(err)
	}
	if _, err := b.store.db.ExecContext(ctx, `INSERT INTO threads(id,group_id,created_at) VALUES('t1','g1',?)`, now); err != nil {
		t.Fatal(err)
	}

	for i := 0; i < 2; i++ {
		if _, err := b.Send(ctx, proto.Message{From: "claude-1", To: "codex-1", Kind: proto.KindTask, Body: "ok", Thread: "t1", TS: time.Now().UTC()}); err != nil {
			t.Fatalf("send %d: %v", i, err)
		}
	}
	if _, err := b.Send(ctx, proto.Message{From: "claude-1", To: "codex-1", Kind: proto.KindTask, Body: "over", Thread: "t1", TS: time.Now().UTC()}); err == nil {
		t.Fatal("expected group limit error")
	}
	paused, err := b.store.GroupPaused(ctx, "g1")
	if err != nil {
		t.Fatal(err)
	}
	if !paused {
		t.Fatal("expected group paused")
	}
	if _, err := b.Send(ctx, proto.Message{From: "claude-1", To: "codex-1", Kind: proto.KindTask, Body: "after pause", Thread: "t1", TS: time.Now().UTC()}); err == nil {
		t.Fatal("expected paused group error")
	}
}
