# Agent Support

## v1 targets

| Agent | Detect | Wrap/shim | Hooks | Notes |
|---|---|---:|---:|---|
| Claude Code | yes | planned | planned | Primary hook target. |
| opencode | yes | planned | planned | PTY wrap works today. |
| Codex CLI | yes | planned | planned | PTY wrap works today. |
| Gemini CLI | yes | planned | planned | PTY wrap works today. |
| Aider | yes | planned | planned | PTY wrap works today. |

## Current MVP

- `aqilink wrap -- <agent cmd>` works for terminal agents; delivery is via per-session control socket injection.
- Process scan discovery is implemented on Linux; macOS is best-effort; other OSes return unsupported.
- Hook-based delivery and shim install/uninstall are not implemented yet.
