package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"text/tabwriter"
	"time"

	"github.com/ollytechie/aqilink/internal/broker"
	"github.com/ollytechie/aqilink/internal/proto"
	"github.com/ollytechie/aqilink/internal/registry"
	"github.com/ollytechie/aqilink/internal/wrap"
	"github.com/spf13/cobra"
)

func stub(use, short string) *cobra.Command {
	return &cobra.Command{
		Use:   use,
		Short: short,
		RunE: func(cmd *cobra.Command, args []string) error {
			return fmt.Errorf("%q is not implemented yet", cmd.Name())
		},
	}
}

func daemonCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "daemon",
		Short: "Run the broker daemon",
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			return broker.RunDaemon(ctx)
		},
	}
}

func sendCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "send <to> <text>",
		Short: "Send a message to a session",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := broker.Dial(broker.SocketPath())
			if err != nil {
				return fmt.Errorf("daemon not reachable at %s: %w", broker.SocketPath(), err)
			}
			defer c.Close()
			resp, err := c.Do("send", map[string]any{
				"from": "user",
				"to":   args[0],
				"kind": string(proto.KindTask),
				"body": args[1],
				"ts":   time.Now().UTC(),
			})
			if err != nil {
				return err
			}
			if !resp.OK {
				return fmt.Errorf("%s", resp.Error)
			}
			fmt.Println("sent")
			return nil
		},
	}
}

func wrapCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "wrap -- <cmd> [args...]",
		Short: "Run an agent inside the aqilink pty wrapper",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			agent, _ := cmd.Flags().GetString("agent")
			ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			err := wrap.Run(ctx, wrap.Options{Agent: agent, Cmd: args[0], Args: args[1:]})
			if err == nil {
				return nil
			}
			var ee *exec.ExitError
			if errors.As(err, &ee) {
				if code := ee.ExitCode(); code >= 0 {
					os.Exit(code)
				}
				os.Exit(1)
			}
			return err
		},
	}
	cmd.Flags().String("agent", "", "Agent type override (claude|opencode|codex|gemini|aider)")
	return cmd
}

func lsCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "ls",
		Short: "List agent sessions found on this machine",
		RunE: func(cmd *cobra.Command, args []string) error {
			sessions, _ := registry.Scan()
			// merge daemon-registered sessions if available
			if c, err := broker.Dial(broker.SocketPath()); err == nil {
				defer c.Close()
				if resp, err := c.Do("list", nil); err == nil && resp.OK {
					if raw, ok := resp.Payload["sessions"].([]any); ok {
						seen := map[string]bool{}
						for _, s := range sessions {
							seen[s.ID] = true
						}
						for _, it := range raw {
							m, _ := it.(map[string]any)
							id, _ := m["id"].(string)
							if id == "" || seen[id] {
								continue
							}
							s := registry.Session{
								ID:          id,
								Agent:       str(m["agent"]),
								PID:         intFrom(m["pid"]),
								Cwd:         str(m["cwd"]),
								Tty:         str(m["tty"]),
								Wrapped:     boolFrom(m["wrapped"]),
								InTmux:      boolFrom(m["in_tmux"]),
								Connectable: boolFrom(m["connectable"]),
								State:       str(m["state"]),
							}
							sessions = append(sessions, s)
						}
					}
				}
			}

			if len(sessions) == 0 {
				fmt.Println("no agent sessions found")
				return nil
			}
			w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
			fmt.Fprintln(w, "ID\tAGENT\tPID\tCONNECTABLE\tSTATE\tCWD")
			for _, s := range sessions {
				c := "no (visible only)"
				if s.Connectable {
					c = "yes"
				}
				state := s.State
				if state == "" {
					state = "unknown"
				}
				fmt.Fprintf(w, "%s\t%s\t%d\t%s\t%s\t%s\n", s.ID, s.Agent, s.PID, c, state, s.Cwd)
			}
			return w.Flush()
		},
	}
}

func str(v any) string { s, _ := v.(string); return s }
func intFrom(v any) int {
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	}
	return 0
}
func boolFrom(v any) bool { b, _ := v.(bool); return b }

func main() {
	root := &cobra.Command{
		Use:           "aqilink",
		Short:         "Connect running coding-agent sessions so they can work together",
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			fmt.Println("TUI not implemented yet. Try: aqilink ls")
			return nil
		},
	}
	root.AddCommand(
		stub("init", "Install shell shims and agent hooks (one-time)"),
		stub("uninstall", "Remove shims and hooks"),
		daemonCmd(),
		wrapCmd(),
		stub("hook", "Agent hook entrypoint (internal)"),
		sendCmd(),
		lsCmd(),
	)
	if err := root.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
