# Aqilink

Connect your running coding-agent sessions (Claude Code, opencode, Codex, Gemini CLI, Aider)
so they can message each other while working on tasks you assign.

Status: early scaffold. Implemented: `aqilink ls` (process scan + daemon merge), `aqilink daemon` (broker MVP), `aqilink send`. Remaining: `init`/`uninstall`/`wrap`/`hook`/TUI/orchestration.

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

# in another terminal, send a message to a session
aqilink send <session-id> "<text>"
```

### Typical dev flow (current MVP)

1. Start the daemon: `aqilink daemon`
2. In another terminal, inspect sessions: `aqilink ls`
3. Send a manual message: `aqilink send claude-1 "please review internal/broker/server.go"`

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
