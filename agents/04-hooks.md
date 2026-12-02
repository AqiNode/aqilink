# 04 — Agent Hooks (second delivery path)

## Goal
For agents with hook systems, deliver messages through the agent's own
mechanism instead of typing into the pty. More reliable, no idle guessing.

## Claude Code (first)
- `aqilink init` merges hook entries into `~/.claude/settings.json`
  (back up first, merge don't overwrite, idempotent, removable by `uninstall`).
- Hooks call `aqilink hook claude <event>`:
  - `UserPromptSubmit`: if the session has queued messages, return them as
    additional context for the prompt.
  - `Stop`: if messages arrived while the agent was working, tell the agent to
    continue with them (verify the exact hook output schema against the current
    Claude Code hooks documentation before implementing; do not guess).
- Hooks must be FAST (<50ms typical) and fail open: if the daemon is down,
  exit 0 with no output.
- Identify the session: pass through env set by the wrapper (`AQILINK_SESSION`).
  If missing (unwrapped session), hook is a no-op.

## Other agents
- Document, per agent, whether a hook mechanism exists. Implement only where it
  is real; otherwise the wrapper path is the adapter. Record findings in
  `docs/agent-support.md`.

## Delivery choice logic (in broker)
Prefer hook delivery when the session reports hook support; fall back to wrapper
injection. A message is delivered by exactly one path (no duplicates).

## Acceptance
- Message queued for a Claude Code session is received on the next prompt/stop
  event without any pty typing.
- Editing settings.json never destroys existing user hooks (test with fixtures).
- Hook with daemon down exits cleanly and quickly.

## Non-goals
Agents without verifiable hook support.
