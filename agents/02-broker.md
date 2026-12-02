# 02 — Broker (daemon)

## Goal
A local daemon that routes messages between sessions, persists everything,
and enforces limits.

## Tasks
- `aqilink daemon` (foreground) and auto-start from any other command if not running
  (lockfile + socket probe; double-fork not required, use `exec` of self with setsid).
- Unix socket server, JSON-lines protocol from `internal/proto`.
- SQLite (modernc) schema: `sessions`, `messages`, `threads`, `groups`.
  WAL mode. Messages are append-only.
- Routing: direct (`to: id`), broadcast (`*`), and `user`.
- Per-session inbox with delivery status: `queued -> delivered -> acked`.
  Delivery is performed by an **adapter** (wrapper inject or hook inbox);
  broker only hands messages to the adapter interface:
  ```go
  type Deliverer interface {
    Deliver(ctx context.Context, sessionID string, m proto.Message) error
    Ready(sessionID string) bool   // false while the agent is mid-turn
  }
  ```
- Queue messages until `Ready()` is true; deliver in order per recipient.
- Groups: a connected set of sessions with a mode, a lead (optional), and a task.
- Limits (config, with sane defaults): max messages/min per session, max hops per
  thread, max total messages per group. When exceeded: pause the group and
  emit a `control: pause` event to the TUI. Never silently drop.
- Event stream for the TUI: subscribe to live messages and state changes.
- `aqilink send <to> "<text>"` for manual testing.

## Acceptance
- Two fake sessions exchange messages; ordering preserved; all persisted.
- A message to a not-ready session is queued and delivered once ready.
- Exceeding hop limit pauses the group and notifies subscribers.
- Daemon restart preserves queued messages.
- Race detector clean: `go test -race ./internal/broker/...`

## Non-goals
Remote networking, encryption, multi-user.
