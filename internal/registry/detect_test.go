package registry

import "testing"

func TestDetect(t *testing.T) {
	cases := []struct {
		name  string
		argv  []string
		agent string
		ok    bool
	}{
		{"claude direct", []string{"claude"}, "claude", true},
		{"claude shim path", []string{"/home/u/.local/bin/claude", "--resume"}, "claude", true},
		{"opencode", []string{"/usr/local/bin/opencode"}, "opencode", true},
		{"codex via node", []string{"node", "/usr/bin/codex", "--model", "x"}, "codex", true},
		{"gemini via node with flags", []string{"node", "--no-warnings", "/usr/bin/gemini"}, "gemini", true},
		{"aider via python -m", []string{"python3", "-m", "aider"}, "aider", true},
		{"shell mentioning claude", []string{"bash", "-c", "echo claude"}, "", false},
		{"vim editing a file named claude", []string{"vim", "claude"}, "", false},
		{"empty", nil, "", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			agent, ok := Detect(c.argv)
			if agent != c.agent || ok != c.ok {
				t.Fatalf("Detect(%v) = (%q, %v), want (%q, %v)", c.argv, agent, ok, c.agent, c.ok)
			}
		})
	}
}
