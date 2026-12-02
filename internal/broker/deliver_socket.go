package broker

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"time"

	"github.com/ollytechie/aqilink/internal/proto"
)

type SocketDeliverer struct {
	lookup func(string) (SessionRecord, bool)
}

func NewSocketDeliverer(lookup func(string) (SessionRecord, bool)) *SocketDeliverer {
	return &SocketDeliverer{lookup: lookup}
}

func (d *SocketDeliverer) Ready(sessionID string) bool {
	s, ok := d.lookup(sessionID)
	if !ok {
		return false
	}
	return s.ControlSocket != ""
}

func (d *SocketDeliverer) Deliver(ctx context.Context, sessionID string, m proto.Message) error {
	s, ok := d.lookup(sessionID)
	if !ok || s.ControlSocket == "" {
		return fmt.Errorf("no control socket for %s", sessionID)
	}
	conn, err := net.DialTimeout("unix", s.ControlSocket, 2*time.Second)
	if err != nil {
		return err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(60 * time.Second))
	req := proto.Request{Op: "inject", Payload: map[string]any{
		"id":   m.ID,
		"from": m.From,
		"kind": string(m.Kind),
		"body": m.Body,
	}}
	if err := json.NewEncoder(conn).Encode(req); err != nil {
		return err
	}
	sc := bufio.NewScanner(conn)
	sc.Buffer(make([]byte, 0, 64*1024), 256*1024)
	if !sc.Scan() {
		if err := sc.Err(); err != nil {
			return err
		}
		return fmt.Errorf("no response from control socket")
	}
	var resp proto.Response
	if err := json.Unmarshal(sc.Bytes(), &resp); err != nil {
		return err
	}
	if !resp.OK {
		return fmt.Errorf("%s", resp.Error)
	}
	return nil
}
