# 06 — Orchestration

## Goal
Make multi-agent runs productive and safe: modes, budgets, isolation, done-detection.

## Modes
- **lead+workers (default):** lead receives the user task, splits it, sends
  `task` messages to workers; workers reply only to the lead with `result`/
  `question`. Lead decides when the whole task is `done`.
- **mesh:** any agent may message any other; broadcast discouraged. Stricter
  rate limits than star mode.
- **pipeline:** A -> B -> C. Each agent's `result` is forwarded to the next as a
  `handoff`.

## Injected protocol prompt
When a group starts, deliver a short system-style message to each agent
explaining: its address, who else is in the group, the allowed message kinds,
how to send (`aqilink send <to> "<text>"` via its shell tool), how to signal
`done`, and the rules: be brief, reference files/diffs instead of pasting,
do not thank or acknowledge unless asked, never message yourself.
Keep it under ~200 words; store the template in `internal/orchestrate/prompts/`.

## Isolation
- If the repo is a git repo, create one worktree per agent:
  `git worktree add ../<repo>-aqilink/<agent-id> -b aqilink/<agent-id>`.
  Tell each agent its worktree path. Offer merge/cleanup at group end.
- File claims: `aqilink claim <path>` / `release`, advisory locks in the broker.
  A message may be rejected with a "claimed by X" notice.

## Safety
- Budgets: max hops per thread, max messages per group, max wall time.
- Loop detection: same pair exchanging N near-identical messages -> pause + notify.
- Done detection: group ends when the lead sends `done`, or all workers `done`,
  or the user stops it.
- Kill switch always available and always wins.

## Acceptance
- Simulated 3-agent group (scripted fake agents) completes a task in star mode.
- Loop between two fake agents is detected and paused automatically.
- Worktrees are created, used, and cleaned up; dirty trees are never deleted.
- Budget exhaustion pauses, never drops, and tells the user why.

## Non-goals
Smart task decomposition (the lead agent does that), consensus voting.
