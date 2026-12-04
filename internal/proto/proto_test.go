package proto

import (
	"encoding/json"
	"testing"
	"time"
)

func TestMessageJSONRoundTrip(t *testing.T) {
	m := Message{
		ID:     "m1",
		Thread: "t1",
		From:   "claude-1",
		To:     "codex-1",
		Kind:   KindTask,
		Body:   "hello",
		Refs:   []string{"a.go"},
		TS:     time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
		Hops:   2,
	}
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	var got Message
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	if got.ID != m.ID || got.Thread != m.Thread || got.From != m.From || got.To != m.To || got.Kind != m.Kind || got.Body != m.Body || got.Hops != m.Hops {
		t.Fatalf("round trip mismatch: %+v", got)
	}
	if len(got.Refs) != 1 || got.Refs[0] != "a.go" {
		t.Fatalf("refs mismatch: %+v", got.Refs)
	}
	if !got.TS.Equal(m.TS) {
		t.Fatalf("ts mismatch: %v vs %v", got.TS, m.TS)
	}
}

func TestRequestResponseJSON(t *testing.T) {
	req := Request{Op: "send", Payload: map[string]any{"to": "x"}}
	b, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	var gotReq Request
	if err := json.Unmarshal(b, &gotReq); err != nil {
		t.Fatal(err)
	}
	if gotReq.Op != "send" {
		t.Fatalf("op: %q", gotReq.Op)
	}
	resp := Response{OK: true, Payload: map[string]any{"pong": true}}
	b, err = json.Marshal(resp)
	if err != nil {
		t.Fatal(err)
	}
	var gotResp Response
	if err := json.Unmarshal(b, &gotResp); err != nil {
		t.Fatal(err)
	}
	if !gotResp.OK {
		t.Fatal("expected ok")
	}
}
