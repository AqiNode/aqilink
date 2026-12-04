package wrap

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/creack/pty"
	"github.com/ollytechie/aqilink/internal/broker"
	"github.com/ollytechie/aqilink/internal/proto"
	"github.com/ollytechie/aqilink/internal/registry"
	"golang.org/x/term"
)

type Options struct {
	Agent string
	Cmd   string
	Args  []string
}

type session struct {
	id         string
	agent      string
	cmd        *exec.Cmd
	ptmx       *os.File
	controlLn  net.Listener
	controlSock string
	daemon     *broker.Client

	mu         sync.Mutex
	lastOutput time.Time
	lastStdin  time.Time
}

func Run(ctx context.Context, opts Options) error {
	if opts.Cmd == "" {
		return fmt.Errorf("missing command")
	}
	agent := opts.Agent
	if agent == "" {
		agent = detectAgent(opts.Cmd, opts.Args)
	}
	if agent == "" {
		agent = filepath.Base(opts.Cmd)
	}

	id := fmt.Sprintf("%s-%d", agent, os.Getpid())
	cmd := exec.CommandContext(ctx, opts.Cmd, opts.Args...)
	cmd.Env = append(os.Environ(), "AQILINK_SESSION="+id, "AQILINK_AGENT="+agent)
	ptmx, err := pty.Start(cmd)
	if err != nil {
		return fmt.Errorf("start pty: %w", err)
	}
	defer func() { _ = ptmx.Close() }()
	s := &session{
		id:         id,
		agent:      agent,
		cmd:        cmd,
		ptmx:       ptmx,
		lastOutput: time.Now(),
		lastStdin:  time.Now(),
	}

	// raw mode
	var oldState *term.State
	if term.IsTerminal(int(os.Stdin.Fd())) {
		st, err := term.MakeRaw(int(os.Stdin.Fd()))
		if err == nil {
			oldState = st
			defer func() { _ = term.Restore(int(os.Stdin.Fd()), oldState) }()
		}
	}
	_ = pty.InheritSize(os.Stdin, ptmx)
	sigCh := make(chan os.Signal, 8)
	signal.Notify(sigCh, syscall.SIGWINCH, syscall.SIGTERM, syscall.SIGINT)
	defer signal.Stop(sigCh)

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	// control socket
	if err := s.startControl(ctx); err != nil {
		log.Printf("aqilink wrap: control socket: %v", err)
	}
	if s.controlLn != nil {
		defer func() { _ = s.controlLn.Close(); _ = os.Remove(s.controlSock) }()
	}

	// register with daemon (fail open)
	s.register(ctx)
	go s.heartbeat(ctx)

	// proxy output
	go func() {
		buf := make([]byte, 32*1024)
		for {
			n, err := ptmx.Read(buf)
			if n > 0 {
				s.mu.Lock()
				s.lastOutput = time.Now()
				s.mu.Unlock()
				_, _ = os.Stdout.Write(buf[:n])
			}
			if err != nil {
				cancel()
				return
			}
		}
	}()

	// proxy input
	go func() {
		buf := make([]byte, 4096)
		for {
			n, err := os.Stdin.Read(buf)
			if n > 0 {
				s.mu.Lock()
				s.lastStdin = time.Now()
				s.mu.Unlock()
				_, _ = ptmx.Write(buf[:n])
			}
			if err != nil {
				cancel()
				return
			}
		}
	}()

	// signals
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case sig := <-sigCh:
				switch sig {
				case syscall.SIGWINCH:
					_ = pty.InheritSize(os.Stdin, ptmx)
				case syscall.SIGTERM, syscall.SIGINT:
					if cmd.Process != nil {
						_ = cmd.Process.Signal(sig)
					}
				}
			}
		}
	}()

	err = cmd.Wait()
	cancel()
	s.deregister()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			_ = ee // propagate exit code via return? caller can inspect
		}
		return err
	}
	return nil
}

func detectAgent(cmd string, args []string) string {
	argv := append([]string{cmd}, args...)
	if a, ok := registry.Detect(argv); ok {
		return a
	}
	return ""
}

func (s *session) startControl(ctx context.Context) error {
	if err := broker.EnsureRuntimeDir(); err != nil {
		return err
	}
	dir := filepath.Join(broker.RuntimeDir(), "sessions")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	sock := filepath.Join(dir, fmt.Sprintf("%s.sock", s.id))
	_ = os.Remove(sock)
	ln, err := net.Listen("unix", sock)
	if err != nil {
		return err
	}
	_ = os.Chmod(sock, 0600)
	s.controlLn = ln
	s.controlSock = sock
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				select {
				case <-ctx.Done():
					return
				default:
					return
				}
			}
			go s.handleControl(c)
		}
	}()
	return nil
}

func (s *session) handleControl(conn net.Conn) {
	defer conn.Close()
	sc := bufio.NewScanner(conn)
	sc.Buffer(make([]byte, 0, 64*1024), 256*1024)
	enc := json.NewEncoder(conn)
	for sc.Scan() {
		var req proto.Request
		if err := json.Unmarshal(sc.Bytes(), &req); err != nil {
			_ = enc.Encode(proto.Response{OK: false, Error: "invalid request"})
			continue
		}
		switch req.Op {
		case "ping":
			_ = enc.Encode(proto.Response{OK: true, Payload: map[string]any{"pong": true}})
		case "state":
			s.mu.Lock()
			ready := s.readyLocked()
			lastOut := s.lastOutput
			lastIn := s.lastStdin
			s.mu.Unlock()
			_ = enc.Encode(proto.Response{OK: true, Payload: map[string]any{
				"id": s.id, "ready": ready, "last_output": lastOut, "last_stdin": lastIn,
			}})
		case "inject":
			body, _ := req.Payload["body"].(string)
			from, _ := req.Payload["from"].(string)
			if body == "" {
				_ = enc.Encode(proto.Response{OK: false, Error: "missing body"})
				continue
			}
			if err := s.injectWhenReady(from, body); err != nil {
				_ = enc.Encode(proto.Response{OK: false, Error: err.Error()})
				continue
			}
			_ = enc.Encode(proto.Response{OK: true})
		default:
			_ = enc.Encode(proto.Response{OK: false, Error: "unknown op"})
		}
	}
}

func (s *session) readyLocked() bool {
	now := time.Now()
	return now.Sub(s.lastOutput) >= 800*time.Millisecond && now.Sub(s.lastStdin) >= 2*time.Second
}

func (s *session) injectWhenReady(from, body string) error {
	deadline := time.Now().Add(55 * time.Second)
	for time.Now().Before(deadline) {
		s.mu.Lock()
		ready := s.readyLocked()
		s.mu.Unlock()
		if ready {
			return s.inject(from, body)
		}
		time.Sleep(100 * time.Millisecond)
	}
	return fmt.Errorf("timed out waiting for idle session")
}

func (s *session) inject(from, body string) error {
	prefix := fmt.Sprintf("[aqilink from %s] ", from)
	text := prefix + body
	var payload string
	if strings.Contains(text, "\n") {
		payload = "\x1b[200~" + text + "\x1b[201~\r"
	} else {
		payload = text + "\r"
	}
	_, err := io.WriteString(s.ptmx, payload)
	return err
}

func (s *session) register(ctx context.Context) {
	c, err := broker.Dial(broker.SocketPath())
	if err != nil {
		log.Printf("aqilink wrap: daemon unavailable (fail open): %v", err)
		return
	}
	s.daemon = c
	cwd, _ := os.Getwd()
	_, err = c.Do("register", map[string]any{
		"id":             s.id,
		"agent":          s.agent,
		"pid":            os.Getpid(),
		"cwd":            cwd,
		"tty":            os.Getenv("TTY"),
		"wrapped":        true,
		"connectable":    true,
		"state":          "idle",
		"control_socket": s.controlSock,
		"started_at":     time.Now().UTC(),
		"last_seen":      time.Now().UTC(),
	})
	if err != nil {
		log.Printf("aqilink wrap: register failed: %v", err)
	}
}

func (s *session) heartbeat(ctx context.Context) {
	t := time.NewTicker(5 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			c, err := broker.Dial(broker.SocketPath())
			if err != nil {
				continue
			}
			_, _ = c.Do("heartbeat", map[string]any{"id": s.id})
			_ = c.Close()
		}
	}
}

func (s *session) deregister() {
	c, err := broker.Dial(broker.SocketPath())
	if err != nil {
		return
	}
	defer c.Close()
	_, _ = c.Do("deregister", map[string]any{"id": s.id})
}
