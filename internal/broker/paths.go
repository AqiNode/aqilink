package broker

import (
	"fmt"
	"os"
	"path/filepath"
)

func RuntimeDir() string {
	if d := os.Getenv("XDG_RUNTIME_DIR"); d != "" {
		return filepath.Join(d, "aqilink")
	}
	return filepath.Join(os.TempDir(), fmt.Sprintf("aqilink-%d", os.Getuid()))
}

func SocketPath() string {
	if p := os.Getenv("AQILINK_SOCKET"); p != "" {
		return p
	}
	return filepath.Join(RuntimeDir(), "aqilink.sock")
}

func StateDir() string {
	if d := os.Getenv("XDG_STATE_HOME"); d != "" {
		return filepath.Join(d, "aqilink")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "state", "aqilink")
}

func DBPath() string {
	return filepath.Join(StateDir(), "aqilink.db")
}

func EnsureRuntimeDir() error {
	return os.MkdirAll(RuntimeDir(), 0700)
}

func EnsureStateDir() error {
	return os.MkdirAll(StateDir(), 0700)
}
