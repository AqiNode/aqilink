package registry

import (
	"path/filepath"
	"strings"
)

// AgentDef describes how to recognise an agent by executable name.
// Adding a new agent should only require a new line in Agents.
type AgentDef struct {
	Name string
	Exes []string
}

var Agents = []AgentDef{
	{"claude", []string{"claude"}},
	{"opencode", []string{"opencode"}},
	{"codex", []string{"codex"}},
	{"gemini", []string{"gemini"}},
	{"aider", []string{"aider"}},
}

// launchers are interpreters whose first non-flag argument is the real program.
var launchers = map[string]bool{
	"node": true, "nodejs": true, "bun": true, "deno": true,
	"python": true, "python3": true,
}

// Detect reports which agent (if any) a process is, given its argv.
// It only inspects argv[0] and, for interpreters, the first non-flag argument,
// so a shell merely mentioning "claude" in its arguments is not a match.
func Detect(argv []string) (string, bool) {
	if len(argv) == 0 {
		return "", false
	}
	first := filepath.Base(argv[0])
	cands := []string{first}
	if launchers[first] {
		for _, a := range argv[1:] {
			if strings.HasPrefix(a, "-") {
				continue
			}
			cands = append(cands, filepath.Base(a))
			break
		}
	}
	for _, c := range cands {
		for _, d := range Agents {
			for _, e := range d.Exes {
				if c == e {
					return d.Name, true
				}
			}
		}
	}
	return "", false
}
