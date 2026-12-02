# Aqilink

Connect your running coding-agent sessions (Claude Code, opencode, Codex, Gemini CLI, Aider)
so they can message each other while working on tasks you assign.

Status: early scaffold. Implemented: `aqilink ls` (process scan + daemon merge), `aqilink daemon` (broker MVP), `aqilink send`, `aqilink wrap` (PTY wrapper MVP). Remaining: `init`/`uninstall`/`hook`/TUI/orchestration.

## Install

```bash
# from source
git clone https://github.com/AqiNode/aqilink.git
cd aqilink
go install ./cmd/aqilink

# or build locally
make build
./bin/aqilink --help
```

Ensure `$(go env GOPATH)/bin` is on your `PATH`.

## Usage

```bash
# list detected agent sessions (Linux process scan; merges daemon sessions when available)
aqilink ls

# start the local broker daemon (foreground)
aqilink daemon

# start an agent inside aqilink so it can receive messages
aqilink wrap -- claude
aqilink wrap -- opencode
aqilink wrap --agent codex -- codex --model ...

# send a message to a connected session
aqilink send <session-id> "<text>"
```

### Connect agents (current MVP)

To connect agents running in different terminals/projects (no tmux required), start them through `aqilink wrap`:

1. Start the daemon: `aqilink daemon`
2. In terminal A: `aqilink wrap -- claude`
3. In terminal B: `aqilink wrap -- codex`
4. Check sessions: `aqilink ls`
5. Send a message: `aqilink send codex-<pid> "please review internal/broker/server.go"`

`aqilink wrap` registers the session with the daemon, heartbeats, and exposes a control socket for message injection. If the daemon is down, the wrapped agent still runs normally (fail open). Injected messages are held until the session looks idle.

`aqilink send` requires the daemon socket. Default socket: `$XDG_RUNTIME_DIR/aqilink/aqilink.sock` (fallback `/tmp/aqilink-$UID/aqilink.sock`), override with `AQILINK_SOCKET`.

## Planned Flow

1. `aqilink init` (one-time: shell shims + hooks)
2. Start your agents normally in any terminals
3. Run `aqilink` in a new terminal, pick sessions, connect them

## Development

```bash
go test ./...
go vet ./...
make build
```

See `agents/` for the module-by-module build prompts.
