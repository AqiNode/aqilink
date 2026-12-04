package wrap

import (
	"os"
	"testing"
	"time"
)

func TestDetectAgent(t *testing.T) {
	if got := detectAgent("claude", []string{"--resume"}); got != "claude" {
		t.Fatalf("got %q", got)
	}
	if got := detectAgent("node", []string{"/usr/bin/codex"}); got != "codex" {
		t.Fatalf("got %q", got)
	}
	if got := detectAgent("bash", []string{"-c", "echo hi"}); got != "" {
		t.Fatalf("got %q", got)
	}
}

func TestReadyLocked(t *testing.T) {
	s := &session{lastOutput: time.Now(), lastStdin: time.Now()}
	if s.readyLocked() {
		t.Fatal("expected not ready")
	}
	s.lastOutput = time.Now().Add(-2 * time.Second)
	s.lastStdin = time.Now().Add(-3 * time.Second)
	if !s.readyLocked() {
		t.Fatal("expected ready")
	}
}

func TestInjectFormatting(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	s := &session{ptmx: w}
	if err := s.inject("user", "hello"); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 128)
	n, err := r.Read(buf)
	if err != nil {
		t.Fatal(err)
	}
	got := string(buf[:n])
	want := "[aqilink from user] hello\r"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestInjectMultilineUsesBracketedPaste(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	s := &session{ptmx: w}
	if err := s.inject("user", "line1\nline2"); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 256)
	n, err := r.Read(buf)
	if err != nil {
		t.Fatal(err)
	}
	got := string(buf[:n])
	if got != "\x1b[200~[aqilink from user] line1\nline2\x1b[201~\r" {
		t.Fatalf("got %q", got)
	}
}
