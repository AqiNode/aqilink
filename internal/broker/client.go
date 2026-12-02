package broker

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"time"

	"github.com/ollytechie/aqilink/internal/proto"
)

type Client struct {
	conn net.Conn
	sc   *bufio.Scanner
	enc  *json.Encoder
}

func Dial(socketPath string) (*Client, error) {
	conn, err := net.DialTimeout("unix", socketPath, 2*time.Second)
	if err != nil {
		return nil, err
	}
	sc := bufio.NewScanner(conn)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	return &Client{conn: conn, sc: sc, enc: json.NewEncoder(conn)}, nil
}

func (c *Client) Close() error { return c.conn.Close() }

func (c *Client) Do(op string, payload map[string]any) (proto.Response, error) {
	req := proto.Request{Op: op, Payload: payload}
	if err := c.enc.Encode(req); err != nil {
		return proto.Response{}, err
	}
	if !c.sc.Scan() {
		if err := c.sc.Err(); err != nil {
			return proto.Response{}, err
		}
		return proto.Response{}, fmt.Errorf("empty response")
	}
	var resp proto.Response
	if err := json.Unmarshal(c.sc.Bytes(), &resp); err != nil {
		return proto.Response{}, err
	}
	return resp, nil
}

func (c *Client) Subscribe(payload map[string]any, fn func(Event) error) error {
	req := proto.Request{Op: "subscribe", Payload: payload}
	if err := c.enc.Encode(req); err != nil {
		return err
	}
	for c.sc.Scan() {
		var resp proto.Response
		if err := json.Unmarshal(c.sc.Bytes(), &resp); err != nil {
			return err
		}
		if !resp.OK {
			return fmt.Errorf("%s", resp.Error)
		}
		// first response may be ack; events have type in payload
		if t, _ := resp.Payload["type"].(string); t != "" {
			b, _ := json.Marshal(resp.Payload)
			var ev Event
			if err := json.Unmarshal(b, &ev); err == nil {
				if err := fn(ev); err != nil {
					return err
				}
			}
		}
	}
	return c.sc.Err()
}
