// Package registry tracks agent sessions: wrapped ones that announce themselves,
// and unwrapped ones found by scanning processes.
package registry

// Session describes one agent session on this machine.
type Session struct {
	ID          string // "claude-1"; for wrapped sessions, the id assigned by the wrapper
	Agent       string // claude|opencode|codex|gemini|aider
	PID         int
	Cwd         string
	Tty         string
	Wrapped     bool // started through the aqilink shim/wrapper
	InTmux      bool
	Connectable bool
	State       string // idle|working|blocked|unknown
}
