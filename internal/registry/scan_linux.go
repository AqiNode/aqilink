//go:build linux

package registry

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

func splitNul(b []byte) []string {
	s := strings.TrimRight(string(b), "\x00")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\x00")
}

// Scan finds agent processes owned by the current user by reading /proc.
// Environment is only readable for our own processes, which is what we want.
func Scan() ([]Session, error) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil, err
	}
	self := os.Getpid()
	var out []Session

	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil || pid == self {
			continue
		}
		base := filepath.Join("/proc", e.Name())

		raw, err := os.ReadFile(filepath.Join(base, "cmdline"))
		if err != nil || len(raw) == 0 {
			continue
		}
		agent, ok := Detect(splitNul(raw))
		if !ok {
			continue
		}

		s := Session{PID: pid, Agent: agent, State: "unknown"}
		s.Cwd, _ = os.Readlink(filepath.Join(base, "cwd"))
		s.Tty, _ = os.Readlink(filepath.Join(base, "fd", "0"))

		if env, err := os.ReadFile(filepath.Join(base, "environ")); err == nil {
			for _, kv := range splitNul(env) {
				switch {
				case strings.HasPrefix(kv, "AQILINK_SESSION="):
					s.Wrapped = true
					s.ID = strings.TrimPrefix(kv, "AQILINK_SESSION=")
				case strings.HasPrefix(kv, "TMUX="):
					s.InTmux = true
				}
			}
		}
		s.Connectable = s.Wrapped || s.InTmux
		out = append(out, s)
	}

	sort.Slice(out, func(i, j int) bool { return out[i].PID < out[j].PID })

	counts := map[string]int{}
	for i := range out {
		if out[i].ID != "" {
			continue
		}
		counts[out[i].Agent]++
		out[i].ID = fmt.Sprintf("%s-%d", out[i].Agent, counts[out[i].Agent])
	}
	return out, nil
}
