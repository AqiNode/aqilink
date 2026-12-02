# 01 — Registry and Discovery

## Goal
Know which agent sessions exist. Two sources:
1. **Registry (primary):** wrapped sessions announce themselves to the daemon.
2. **Process scan (secondary):** find agent processes that are NOT wrapped and
   list them as `visible, not connectable`.

## Session record
```go
type Session struct {
  ID          string    // short, human-friendly: "claude-1"
  Agent       string    // claude|opencode|codex|gemini|aider|unknown
  PID         int
  Cwd         string
  Tty         string
  Wrapped     bool
  InTmux      bool
  Connectable bool
  StartedAt   time.Time
  State       string    // idle|working|blocked|unknown
}
```

## Tasks
- Agent detection table (executable name + cmdline patterns) in one data-driven
  file so adding an agent is a one-line change.
- Process scan: read `/proc` on Linux (`ps`/`lsof` fallback on macOS). Resolve
  cwd via `/proc/PID/cwd`, tty via `/proc/PID/fd/0`.
- Detect tmux: check `TMUX`/`TMUX_PANE` in `/proc/PID/environ` when readable.
- Registry API over the daemon socket: `Register`, `Heartbeat`, `Deregister`, `List`.
- Reap sessions whose PID is gone (heartbeat timeout 10s + PID check).
- ID assignment: `<agent>-<n>`, stable for the life of the session, user can rename.
- `aqilink ls` prints a table of all sessions, grouped connectable / not.

## Acceptance
- Start 3 fake agent processes; `aqilink ls` shows them with correct agent type and cwd.
- Killing a process removes it from the list within 15s.
- Adding a new agent to the detection table requires no code outside the table.
- Unit tests for detection patterns with real-world cmdline samples.

## Non-goals
Connecting to sessions. Windows support.
