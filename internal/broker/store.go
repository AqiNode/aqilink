package broker

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	_ "modernc.org/sqlite"

	"github.com/ollytechie/aqilink/internal/proto"
)

type Store struct {
	db *sql.DB
}

func OpenStore(path string) (*Store, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`PRAGMA journal_mode=WAL; PRAGMA busy_timeout=5000;`); err != nil {
		db.Close()
		return nil, err
	}
	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) migrate() error {
	_, err := s.db.Exec(`
CREATE TABLE IF NOT EXISTS sessions (
	id TEXT PRIMARY KEY,
	agent TEXT NOT NULL,
	pid INTEGER NOT NULL,
	cwd TEXT NOT NULL DEFAULT '',
	tty TEXT NOT NULL DEFAULT '',
	wrapped INTEGER NOT NULL DEFAULT 0,
	in_tmux INTEGER NOT NULL DEFAULT 0,
	connectable INTEGER NOT NULL DEFAULT 0,
	state TEXT NOT NULL DEFAULT 'unknown',
	control_socket TEXT NOT NULL DEFAULT '',
	started_at TEXT NOT NULL,
	last_seen TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS groups (
	id TEXT PRIMARY KEY,
	name TEXT NOT NULL DEFAULT '',
	mode TEXT NOT NULL DEFAULT '',
	lead TEXT NOT NULL DEFAULT '',
	task TEXT NOT NULL DEFAULT '',
	paused INTEGER NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS group_members (
	group_id TEXT NOT NULL,
	session_id TEXT NOT NULL,
	PRIMARY KEY(group_id, session_id)
);
CREATE TABLE IF NOT EXISTS threads (
	id TEXT PRIMARY KEY,
	group_id TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS messages (
	id TEXT PRIMARY KEY,
	thread TEXT NOT NULL,
	group_id TEXT NOT NULL DEFAULT '',
	from_id TEXT NOT NULL,
	to_id TEXT NOT NULL,
	kind TEXT NOT NULL,
	body TEXT NOT NULL,
	refs TEXT NOT NULL DEFAULT '[]',
	ts TEXT NOT NULL,
	hops INTEGER NOT NULL DEFAULT 0,
	status TEXT NOT NULL DEFAULT 'queued'
);
CREATE INDEX IF NOT EXISTS idx_messages_to_status ON messages(to_id, status);
CREATE INDEX IF NOT EXISTS idx_messages_thread ON messages(thread);
`)
	if err != nil {
		return err
	}
	// migration for existing DBs
	_, _ = s.db.Exec(`ALTER TABLE sessions ADD COLUMN control_socket TEXT NOT NULL DEFAULT ''`)
	return nil
}

func (s *Store) UpsertSession(ctx context.Context, sess SessionRecord) error {
	_, err := s.db.ExecContext(ctx, `
INSERT INTO sessions(id, agent, pid, cwd, tty, wrapped, in_tmux, connectable, state, control_socket, started_at, last_seen)
VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET
	agent=excluded.agent, pid=excluded.pid, cwd=excluded.cwd, tty=excluded.tty,
	wrapped=excluded.wrapped, in_tmux=excluded.in_tmux, connectable=excluded.connectable,
	state=excluded.state, control_socket=excluded.control_socket, last_seen=excluded.last_seen
`, sess.ID, sess.Agent, sess.PID, sess.Cwd, sess.Tty, b2i(sess.Wrapped), b2i(sess.InTmux), b2i(sess.Connectable), sess.State, sess.ControlSocket, sess.StartedAt.Format(time.RFC3339Nano), sess.LastSeen.Format(time.RFC3339Nano))
	return err
}

func (s *Store) Heartbeat(ctx context.Context, id string, at time.Time) error {
	_, err := s.db.ExecContext(ctx, `UPDATE sessions SET last_seen=? WHERE id=?`, at.Format(time.RFC3339Nano), id)
	return err
}

func (s *Store) DeleteSession(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE id=?`, id)
	return err
}

func (s *Store) ListSessions(ctx context.Context) ([]SessionRecord, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, agent, pid, cwd, tty, wrapped, in_tmux, connectable, state, control_socket, started_at, last_seen FROM sessions ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SessionRecord
	for rows.Next() {
		var r SessionRecord
		var wrapped, inTmux, connectable int
		var startedAt, lastSeen string
		if err := rows.Scan(&r.ID, &r.Agent, &r.PID, &r.Cwd, &r.Tty, &wrapped, &inTmux, &connectable, &r.State, &r.ControlSocket, &startedAt, &lastSeen); err != nil {
			return nil, err
		}
		r.Wrapped, r.InTmux, r.Connectable = wrapped == 1, inTmux == 1, connectable == 1
		r.StartedAt, _ = time.Parse(time.RFC3339Nano, startedAt)
		r.LastSeen, _ = time.Parse(time.RFC3339Nano, lastSeen)
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) InsertMessage(ctx context.Context, m proto.Message, groupID, status string) error {
	refs, _ := json.Marshal(m.Refs)
	if m.Refs == nil {
		refs = []byte("[]")
	}
	_, err := s.db.ExecContext(ctx, `
INSERT INTO messages(id, thread, group_id, from_id, to_id, kind, body, refs, ts, hops, status)
VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
`, m.ID, m.Thread, groupID, m.From, m.To, string(m.Kind), m.Body, string(refs), m.TS.Format(time.RFC3339Nano), m.Hops, status)
	return err
}

func (s *Store) UpdateMessageStatus(ctx context.Context, id, status string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE messages SET status=? WHERE id=?`, status, id)
	return err
}

func (s *Store) QueuedMessagesFor(ctx context.Context, sessionID string) ([]proto.Message, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, thread, from_id, to_id, kind, body, refs, ts, hops FROM messages WHERE to_id=? AND status='queued' ORDER BY ts`, sessionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanMessages(rows)
}

func (s *Store) AllQueuedMessages(ctx context.Context) ([]proto.Message, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, thread, from_id, to_id, kind, body, refs, ts, hops FROM messages WHERE status='queued' ORDER BY ts`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanMessages(rows)
}

func scanMessages(rows *sql.Rows) ([]proto.Message, error) {
	var out []proto.Message
	for rows.Next() {
		var m proto.Message
		var kind, refs, ts string
		if err := rows.Scan(&m.ID, &m.Thread, &m.From, &m.To, &kind, &m.Body, &refs, &ts, &m.Hops); err != nil {
			return nil, err
		}
		m.Kind = proto.Kind(kind)
		_ = json.Unmarshal([]byte(refs), &m.Refs)
		m.TS, _ = time.Parse(time.RFC3339Nano, ts)
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Store) GroupIDForThread(ctx context.Context, thread string) (string, error) {
	var groupID string
	err := s.db.QueryRowContext(ctx, `SELECT group_id FROM threads WHERE id=?`, thread).Scan(&groupID)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return groupID, err
}

func (s *Store) GroupIDsForSession(ctx context.Context, sessionID string) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT group_id FROM group_members WHERE session_id=?`, sessionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

func (s *Store) MessageCountForGroup(ctx context.Context, groupID string) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM messages WHERE group_id=?`, groupID).Scan(&n)
	return n, err
}

func (s *Store) MessageCountForThread(ctx context.Context, thread string) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM messages WHERE thread=?`, thread).Scan(&n)
	return n, err
}

func (s *Store) SetGroupPaused(ctx context.Context, groupID string, paused bool) error {
	_, err := s.db.ExecContext(ctx, `UPDATE groups SET paused=? WHERE id=?`, b2i(paused), groupID)
	return err
}

func (s *Store) GroupPaused(ctx context.Context, groupID string) (bool, error) {
	var paused int
	err := s.db.QueryRowContext(ctx, `SELECT paused FROM groups WHERE id=?`, groupID).Scan(&paused)
	if err == sql.ErrNoRows {
		return false, nil
	}
	return paused == 1, err
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

type SessionRecord struct {
	ID            string    `json:"id"`
	Agent         string    `json:"agent"`
	PID           int       `json:"pid"`
	Cwd           string    `json:"cwd"`
	Tty           string    `json:"tty"`
	Wrapped       bool      `json:"wrapped"`
	InTmux        bool      `json:"in_tmux"`
	Connectable   bool      `json:"connectable"`
	State         string    `json:"state"`
	ControlSocket string    `json:"control_socket"`
	StartedAt     time.Time `json:"started_at"`
	LastSeen      time.Time `json:"last_seen"`
}

func (r SessionRecord) Validate() error {
	if r.ID == "" {
		return fmt.Errorf("session id required")
	}
	return nil
}
