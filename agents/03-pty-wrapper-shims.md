# 03 — PTY Wrapper and Shell Shims (main adapter)

## Goal
Make "start the agent normally" produce a session aqilink can inject into,
without the user changing how they launch agents.

## Part A: `aqilink wrap -- <cmd> [args]`
- Allocate a pty (creack/pty), run the real agent on the slave side.
- Put the user's terminal in raw mode; proxy stdin->master and master->stdout.
  Forward SIGWINCH (resize), SIGINT/SIGTERM/SIGTSTP/SIGCONT correctly.
  Restore terminal state on exit, always.
- **Must feel identical to running the agent directly.** No visible latency,
  colors/alt-screen/mouse all work.
- **Fail open:** if the daemon is unreachable, still run the agent as normal.
  Retry registration in the background.
- Register with the daemon (agent type, cwd, pid) and heartbeat.
- Per-session control socket accepting `inject{text}` and `state` requests.
- **Idle detection** (when is it safe to inject?): combine
  (a) no pty output for N ms (default 800ms), and
  (b) an optional per-agent prompt regex from the detection table.
  Expose `Ready()`. Never inject while the user is actively typing
  (track last stdin activity; default hold-off 2s).
- **Injection:** write text to the pty master, using bracketed-paste
  (`ESC[200~ ... ESC[201~`) for multi-line bodies, then `\r` to submit.
  Prefix injected text with a clear tag, e.g. `[aqilink from codex-2]`, so the
  receiving agent knows the source.
- Optional: capture a rolling transcript buffer (last ~200 lines, ANSI-stripped)
  for the TUI preview. Local memory only, not persisted by default.

## Part B: Shell shims (`aqilink init` / `aqilink uninstall`)
- For each detected agent binary (claude, opencode, codex, gemini, aider):
  create `~/.local/share/aqilink/shims/<name>`, a tiny script that finds the REAL
  binary (first match on PATH excluding the shims dir) and `exec aqilink wrap -- <real> "$@"`.
- Add a clearly marked block to the user's shell rc (bash/zsh/fish detected from
  `$SHELL`) that prepends the shims dir to PATH. Idempotent. Backs up the rc file.
- `aqilink uninstall` removes shims and the rc block cleanly.
- `aqilink init --dry-run` prints exactly what it would change.
- Bypass: `AQILINK_DISABLE=1 claude` runs the agent unwrapped.

## Acceptance
- With the shim installed, `claude` behaves identically (manual test checklist in
  `docs/wrap-manual-tests.md`: resize, ctrl-c, alt-screen, long output, paste).
- Daemon down: agent still works.
- `inject` from `aqilink send` lands in the agent's input and submits, only when idle.
- Injection is held while the user is typing.
- init/uninstall are idempotent and reversible; tested against temp HOME dirs.

## Non-goals
Wrapping GUI apps. Injecting into unwrapped sessions.
