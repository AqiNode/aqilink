# Wrap Manual Tests

Run with a real agent after `aqilink daemon` is running:

```bash
aqilink daemon
aqilink wrap -- <agent>
```

## Checklist

- [ ] Normal startup, prompt, colors, and interactive input behave like unwrapped agent.
- [ ] Terminal resize (SIGWINCH) updates layout correctly.
- [ ] Ctrl-C / SIGTERM are forwarded and terminal state is restored on exit.
- [ ] Alt-screen apps (editors, TUIs) render correctly.
- [ ] Long output scrolls without visible corruption/latency.
- [ ] Paste/multiline input works.
- [ ] `aqilink send <session-id> "..."` injects only when idle.
- [ ] Injection is held while user is actively typing.
- [ ] With daemon down, wrapped agent still runs normally (fail open).
