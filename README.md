# Aqilink

Connect your running coding-agent sessions (Claude Code, opencode, Codex, Gemini CLI, Aider)
so they can message each other while working on tasks you assign.

Status: early scaffold. Implemented: `aqilink ls` (process scan + daemon merge), `aqilink daemon` (broker MVP), `aqilink send`. Remaining: init/uninstall/wrap/hooks/tui/orchestration.

## Flow
1. `aqilink init` (one-time: shell shims + hooks)
2. Start your agents normally in any terminals
3. Run `aqilink` in a new terminal, pick sessions, connect them

## Build
```
go mod tidy
make build && ./bin/aqilink ls
```
See `agents/` for the module-by-module build prompts.
