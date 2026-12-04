# Interfaces

## Proto (`internal/proto`)

- `Message`: routed unit between sessions. Fields: `id, thread, from, to, kind, body, refs, ts, hops`.
- `Kind`: `task|question|answer|result|handoff|status|control`.
- Control bodies: `pause|resume|stop|done`.
- IPC envelopes on daemon/session sockets: `Request{op,payload}` and `Response{ok,error,payload}` (JSON lines).

## Broker adapter

```go
type Deliverer interface {
    Deliver(ctx context.Context, sessionID string, m proto.Message) error
    Ready(sessionID string) bool
}
```

- `SocketDeliverer` delivers by dialing the session control socket and sending `op=inject`.
- Broker queues messages until `Ready()` is true, then delivers in order per recipient.

## Session control socket (`aqilink wrap`)

- `ping` -> `{pong:true}`
- `state` -> `{id, ready, last_output, last_stdin}`
- `inject` payload `{id, from, kind, body}` -> injects when idle, returns ok/error.

## Daemon socket ops

- `ping`, `register`, `heartbeat`, `deregister`, `list`, `send`, `subscribe`.
- `subscribe` streams event `Response` objects after an initial ack.
