// Package proto holds the message and IPC types shared by all aqilink components.
package proto

import "time"

type Kind string

const (
	KindTask     Kind = "task"
	KindQuestion Kind = "question"
	KindAnswer   Kind = "answer"
	KindResult   Kind = "result"
	KindHandoff  Kind = "handoff"
	KindStatus   Kind = "status"
	KindControl  Kind = "control"
)

// Control bodies used with KindControl.
const (
	ControlPause  = "pause"
	ControlResume = "resume"
	ControlStop   = "stop"
	ControlDone   = "done"
)

// Message is the unit routed between sessions.
type Message struct {
	ID     string    `json:"id"`
	Thread string    `json:"thread"`
	From   string    `json:"from"`
	To     string    `json:"to"` // session id, "*" for broadcast, or "user"
	Kind   Kind      `json:"kind"`
	Body   string    `json:"body"`
	Refs   []string  `json:"refs,omitempty"`
	TS     time.Time `json:"ts"`
	Hops   int       `json:"hops"`
}

// Request and Response are the JSON-lines envelopes on the daemon socket.
type Request struct {
	Op      string         `json:"op"`
	Payload map[string]any `json:"payload,omitempty"`
}

type Response struct {
	OK      bool           `json:"ok"`
	Error   string         `json:"error,omitempty"`
	Payload map[string]any `json:"payload,omitempty"`
}
