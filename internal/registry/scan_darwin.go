//go:build darwin

package registry

import (
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strconv"
	"strings"
)

func Scan() ([]Session, error) {
	out, err := exec.Command("ps", "-axo", "pid=,tty=,command=").Output()
	if err != nil {
		return nil, fmt.Errorf("ps: %w", err)
	}
	self := os.Getpid()
	var sessions []Session
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 3 {
			continue
		}
		pid, err := strconv.Atoi(fields[0])
		if err != nil || pid == self {
			continue
		}
		tty := fields[1]
		if tty != "??" && tty != "-" && !strings.HasPrefix(tty, "/") {
			tty = "/dev/" + tty
		}
		argv := fields[2:]
		agent, ok := Detect(argv)
		if !ok {
			continue
		}
		s := Session{PID: pid, Agent: agent, Tty: tty, State: "unknown"}
		s.Cwd = darwinCwd(pid)
		env := darwinEnv(pid)
		for _, kv := range env {
			switch {
			case strings.HasPrefix(kv, "AQILINK_SESSION="):
				s.Wrapped = true
				s.ID = strings.TrimPrefix(kv, "AQILINK_SESSION=")
			case strings.HasPrefix(kv, "TMUX="):
				s.InTmux = true
			}
		}
		s.Connectable = s.Wrapped || s.InTmux
		sessions = append(sessions, s)
	}
	sort.Slice(sessions, func(i, j int) bool { return sessions[i].PID < sessions[j].PID })
	counts := map[string]int{}
	for i := range sessions {
		if sessions[i].ID != "" {
			continue
		}
		counts[sessions[i].Agent]++
		sessions[i].ID = fmt.Sprintf("%s-%d", sessions[i].Agent, counts[sessions[i].Agent])
	}
	return sessions, nil
}

func darwinCwd(pid int) string {
	out, err := exec.Command("lsof", "-a", "-d", "cwd", "-p", strconv.Itoa(pid), "-Fn").Output()
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(out), "\n") {
		if strings.HasPrefix(line, "n") && len(line) > 1 {
			return line[1:]
		}
	}
	return ""
}

func darwinEnv(pid int) []string {
	out, err := exec.Command("ps", "eww", "-p", strconv.Itoa(pid), "-o", "command=").Output()
	if err != nil {
		return nil
	}
	// ps eww output includes command and env vars space-separated; env vars look like KEY=VALUE.
	parts := strings.Fields(string(out))
	var env []string
	for _, p := range parts {
		if strings.Contains(p, "=") {
			env = append(env, p)
		}
	}
	return env
}
