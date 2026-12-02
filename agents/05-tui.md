# 05 — TUI

## Goal
`aqilink` (no args) opens a Bubble Tea UI: pick sessions, set up a group,
watch it run, intervene.

## Screens
1. **Picker:** list sessions (agent, name, cwd, state). Connectable ones
   are selectable (space to tick, `a` select all). Non-connectable are greyed
   with the reason. Live-updating via the daemon event stream.
2. **Setup:** mode (`lead+workers` default, `mesh`, `pipeline`), pick the lead
   (if applicable), enter the task. Optional per-agent subtask lines.
   Toggle: use git worktrees (default on if cwd is a git repo).
3. **Live view:**
   - Left: agents with state (working/idle/blocked/paused) and message counts.
   - Right: message stream (from -> to, kind, body preview), filterable per agent.
   - Footer: budget meter (messages/hops used vs limit), keybinds.
   - Keys: `p` pause/resume group, `x` stop group, `k` kill one agent's link,
     `m` message an agent as the user, `enter` expand a message, `q` detach
     (group keeps running in the daemon), `?` help.
4. **Detail:** transcript preview of one agent's recent output.

## Rules
- The TUI is a pure client of the daemon. All state lives in the daemon, so
  closing the TUI never kills a running group.
- Works at 80x24. Respect `NO_COLOR`.
- Distinct, accessible status indicators (not colour alone).

## Acceptance
- Golden-file tests of rendered views for each screen using fake data.
- Detach and re-attach restores the live view.
- Pause from the TUI stops all further deliveries within one tick.

## Non-goals
Mouse-heavy interaction, themes, web UI.
