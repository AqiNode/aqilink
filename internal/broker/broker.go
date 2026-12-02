package broker

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/ollytechie/aqilink/internal/proto"
)

type Deliverer interface {
	Deliver(ctx context.Context, sessionID string, m proto.Message) error
	Ready(sessionID string) bool
}

type Event struct {
	Type    string         `json:"type"`
	Session *SessionRecord `json:"session,omitempty"`
	Message *proto.Message `json:"message,omitempty"`
	Error   string         `json:"error,omitempty"`
	TS      time.Time      `json:"ts"`
}

type Limits struct {
	MaxMessagesPerMinute int
	MaxHopsPerThread     int
	MaxMessagesPerGroup  int
}

func DefaultLimits() Limits {
	return Limits{MaxMessagesPerMinute: 60, MaxHopsPerThread: 50, MaxMessagesPerGroup: 500}
}

type Broker struct {
	store     *Store
	deliverer Deliverer
	limits    Limits

	mu          sync.Mutex
	sessions    map[string]SessionRecord
	subs        map[int]chan Event
	nextSub     int
	msgCount    map[string][]time.Time // per session, for rate limit
	threadHops  map[string]int
	groupMsgCnt map[string]int
	groupPaused map[string]bool
}

func New(store *Store, d Deliverer, limits Limits) *Broker {
	b := &Broker{
		store:       store,
		limits:      limits,
		sessions:    map[string]SessionRecord{},
		subs:        map[int]chan Event{},
		msgCount:    map[string][]time.Time{},
		threadHops:  map[string]int{},
		groupMsgCnt: map[string]int{},
		groupPaused: map[string]bool{},
	}
	if d == nil {
		d = noopDeliverer{}
	}
	b.deliverer = d
	return b
}

func (b *Broker) SetDeliverer(d Deliverer) {
	if d == nil {
		d = noopDeliverer{}
	}
	b.mu.Lock()
	b.deliverer = d
	b.mu.Unlock()
}

type noopDeliverer struct{}

func (noopDeliverer) Deliver(context.Context, string, proto.Message) error { return nil }
func (noopDeliverer) Ready(string) bool                                     { return true }

func (b *Broker) Close() error { return b.store.Close() }

func (b *Broker) Subscribe() (<-chan Event, func()) {
	ch := make(chan Event, 64)
	b.mu.Lock()
	id := b.nextSub
	b.nextSub++
	b.subs[id] = ch
	b.mu.Unlock()
	return ch, func() {
		b.mu.Lock()
		if c, ok := b.subs[id]; ok {
			delete(b.subs, id)
			close(c)
		}
		b.mu.Unlock()
	}
}

func (b *Broker) emit(e Event) {
	if e.TS.IsZero() {
		e.TS = time.Now().UTC()
	}
	b.mu.Lock()
	for _, ch := range b.subs {
		select {
		case ch <- e:
		default:
		}
	}
	b.mu.Unlock()
}

func (b *Broker) Register(ctx context.Context, s SessionRecord) (SessionRecord, error) {
	if s.ID == "" {
		return SessionRecord{}, fmt.Errorf("session id required")
	}
	now := time.Now().UTC()
	if s.StartedAt.IsZero() {
		s.StartedAt = now
	}
	s.LastSeen = now
	if s.State == "" {
		s.State = "unknown"
	}
	if err := b.store.UpsertSession(ctx, s); err != nil {
		return SessionRecord{}, err
	}
	b.mu.Lock()
	b.sessions[s.ID] = s
	b.mu.Unlock()
	b.emit(Event{Type: "session.registered", Session: &s})
	b.flushQueued(ctx, s.ID)
	return s, nil
}

func (b *Broker) Heartbeat(ctx context.Context, id string) error {
	now := time.Now().UTC()
	if err := b.store.Heartbeat(ctx, id, now); err != nil {
		return err
	}
	b.mu.Lock()
	if s, ok := b.sessions[id]; ok {
		s.LastSeen = now
		b.sessions[id] = s
	}
	b.mu.Unlock()
	return nil
}

func (b *Broker) Deregister(ctx context.Context, id string) error {
	if err := b.store.DeleteSession(ctx, id); err != nil {
		return err
	}
	b.mu.Lock()
	delete(b.sessions, id)
	b.mu.Unlock()
	b.emit(Event{Type: "session.deregistered", Session: &SessionRecord{ID: id}})
	return nil
}

func (b *Broker) List(ctx context.Context) ([]SessionRecord, error) {
	sessions, err := b.store.ListSessions(ctx)
	if err != nil {
		return nil, err
	}
	return sessions, nil
}

func (b *Broker) GetSession(ctx context.Context, id string) (SessionRecord, bool) {
	b.mu.Lock()
	if s, ok := b.sessions[id]; ok {
		b.mu.Unlock()
		return s, true
	}
	b.mu.Unlock()
	sessions, err := b.store.ListSessions(ctx)
	if err != nil {
		return SessionRecord{}, false
	}
	for _, s := range sessions {
		if s.ID == id {
			b.mu.Lock()
			b.sessions[id] = s
			b.mu.Unlock()
			return s, true
		}
	}
	return SessionRecord{}, false
}

func (b *Broker) Send(ctx context.Context, m proto.Message) (proto.Message, error) {
	if m.ID == "" {
		m.ID = newID()
	}
	if m.TS.IsZero() {
		m.TS = time.Now().UTC()
	}
	if m.Kind == "" {
		m.Kind = proto.KindStatus
	}
	if m.Thread == "" {
		m.Thread = newID()
	}
	if err := b.checkLimits(m); err != nil {
		return m, err
	}
	if err := b.store.InsertMessage(ctx, m, "", "queued"); err != nil {
		return m, err
	}
	b.emit(Event{Type: "message.queued", Message: &m})
	if err := b.route(ctx, m); err != nil {
		log.Printf("route: %v", err)
	}
	return m, nil
}

func (b *Broker) checkLimits(m proto.Message) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	now := time.Now()
	window := now.Add(-time.Minute)
	times := b.msgCount[m.From]
	kept := times[:0]
	for _, t := range times {
		if t.After(window) {
			kept = append(kept, t)
		}
	}
	if b.limits.MaxMessagesPerMinute > 0 && len(kept) >= b.limits.MaxMessagesPerMinute {
		b.msgCount[m.From] = kept
		return fmt.Errorf("rate limit exceeded for %s", m.From)
	}
	b.msgCount[m.From] = append(kept, now)

	if b.limits.MaxHopsPerThread > 0 && m.Hops > b.limits.MaxHopsPerThread {
		return fmt.Errorf("hop limit exceeded for thread %s", m.Thread)
	}
	return nil
}

func (b *Broker) route(ctx context.Context, m proto.Message) error {
	if m.To == "*" {
		sessions, err := b.store.ListSessions(ctx)
		if err != nil {
			return err
		}
		for _, s := range sessions {
			if s.ID == m.From {
				continue
			}
			cp := m
			cp.To = s.ID
			cp.ID = newID()
			if err := b.store.InsertMessage(ctx, cp, "", "queued"); err != nil {
				return err
			}
			b.deliverOrQueue(ctx, cp)
		}
		_ = b.store.UpdateMessageStatus(ctx, m.ID, "delivered")
		return nil
	}
	if m.To == "user" {
		// User-targeted messages are persisted and emitted; TUI consumes event stream.
		_ = b.store.UpdateMessageStatus(ctx, m.ID, "delivered")
		b.emit(Event{Type: "message.user", Message: &m})
		return nil
	}
	b.deliverOrQueue(ctx, m)
	return nil
}

func (b *Broker) deliverOrQueue(ctx context.Context, m proto.Message) {
	if !b.deliverer.Ready(m.To) {
		return // stays queued
	}
	if err := b.deliverer.Deliver(ctx, m.To, m); err != nil {
		log.Printf("deliver %s: %v", m.To, err)
		return
	}
	_ = b.store.UpdateMessageStatus(ctx, m.ID, "delivered")
	b.emit(Event{Type: "message.delivered", Message: &m})
}

func (b *Broker) flushQueued(ctx context.Context, sessionID string) {
	msgs, err := b.store.QueuedMessagesFor(ctx, sessionID)
	if err != nil {
		log.Printf("flush queued: %v", err)
		return
	}
	for _, m := range msgs {
		b.deliverOrQueue(ctx, m)
	}
}

func (b *Broker) ReapDead(ctx context.Context) error {
	sessions, err := b.store.ListSessions(ctx)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	for _, s := range sessions {
		dead := now.Sub(s.LastSeen) > 15*time.Second
		if !dead && s.PID > 0 && !pidAlive(s.PID) {
			dead = true
		}
		if dead {
			_ = b.Deregister(ctx, s.ID)
		}
	}
	return nil
}

func newID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b[:])
}
