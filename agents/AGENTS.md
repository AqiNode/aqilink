# Aqilink — Project Brief for Coding Agents

Aqilink is a terminal tool that connects multiple already-running coding-agent
sessions (Claude Code, opencode, Codex CLI, Gemini CLI, Aider) so they can
message each other while working on tasks the user assigns.

## User flow (the contract — do not change without asking)
1. One-time: user runs `aqilink init` (installs shell shims + agent hooks).
2. User starts agents normally in any terminals (`claude`, `opencode`, ...).
   Shims transparently wrap them; each session registers with the daemon.
3. User opens a new terminal and runs `aqilink`.
4. TUI lists live sessions. User ticks 2..N, picks a mode, enters a task.
5. Agents exchange messages; TUI shows a live stream with pause/kill.

## Scope
- v1: terminal-based agents on Linux (macOS best-effort). Single machine.
- Sessions started before `aqilink init` are shown as "visible, not connectable".
- Desktop/GUI agents: out of scope for v1 (future adapter).

## Non-goals (v1)
- No network/remote machines, no auth beyond local unix socket permissions.
- No web UI. No cloud. No telemetry.
- No re-enabling TIOCSTI / kernel hacks.

## Architecture
```
 agent terminal A            agent terminal B
 [shim -> aqilink wrap]      [shim -> aqilink wrap]
        |  per-session unix socket  |
        +-----------+---------------+
                    v
             aqilink daemon (broker, SQLite, router, limits)
                    ^
                    |  unix socket
             aqilink TUI (picker, live view, controls)
```
- Wrapper: owns the pty, proxies I/O transparently, accepts inject commands.
- Hooks: second delivery path for agents that support hooks (inbox polling).
- Broker: addressing, routing, persistence, rate/turn limits.
- TUI: Bubble Tea client of the daemon.

## Stack and conventions
- Go 1.22+. Single static binary (CGO disabled). Subcommands via cobra.
- Deps: github.com/creack/pty, github.com/charmbracelet/bubbletea (+lipgloss),
  modernc.org/sqlite (pure Go), github.com/spf13/cobra. Prefer stdlib otherwise.
- Module: github.com/ollytechie/aqilink
- Layout:
  ```
  cmd/aqilink/            main + cobra commands
  internal/registry/      session registry + process-scan discovery
  internal/broker/        daemon, routing, SQLite store, limits
  internal/wrap/          pty wrapper, idle detection, injection
  internal/shim/          init/uninstall of shell shims
  internal/hooks/         agent hook installers + hook subcommands
  internal/tui/           Bubble Tea UI
  internal/orchestrate/   modes, worktrees, claims, budgets
  internal/proto/         shared message + IPC types
  ```
- Paths: socket `$XDG_RUNTIME_DIR/aqilink/aqilink.sock` (fallback `/tmp/aqilink-$UID/`),
  state `~/.local/state/aqilink/`, shims `~/.local/share/aqilink/shims/`.
- Socket perms 0600, dir 0700. Never log message bodies at info level.

## Message schema (internal/proto)
```json
{
  "id": "uuid",
  "thread": "uuid",
  "from": "claude-1",
  "to": "codex-2",          // or "*" for broadcast, or "user"
  "kind": "task|question|answer|result|handoff|status|control",
  "body": "short text, prefer paths/diffs over pasted content",
  "refs": ["path/to/file", "git:<sha>"],
  "ts": "RFC3339",
  "hops": 3                  // incremented per relay; used for turn budget
}
```
Control kinds: `pause`, `resume`, `stop`, `done`.

## Rules for every agent working in this repo
1. Read the prompt file for your module (`agents/NN-*.md`) fully before coding.
2. Stay inside your module. If an interface in `internal/proto` must change,
   update it and note it in `docs/interfaces.md` in the same change.
3. Every module ships with tests that match its acceptance criteria.
4. Keep the daemon crash-safe: pty wrapper must never break the user's agent
   if the daemon is down (fail open: behave like the plain agent).
5. No new dependencies without a one-line justification in the PR description.
6. Small commits, each building and passing `go vet ./... && go test ./...`.

## Build order
00-scaffold -> 01-registry-discovery -> 02-broker -> 03-pty-wrapper-shims ->
04-hooks -> 05-tui -> 06-orchestration
