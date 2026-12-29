// Package history keeps a searchable on-disk log of chat lines.
//
// Both clients feed it from their own transcripts, so it knows nothing about
// either one. Rows are keyed by profile ID and a case-folded buffer name. Writes
// go through a channel to a single goroutine that commits in batches, which
// keeps disk I/O off the event path.
package history

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite" // pure-Go driver, so CGO_ENABLED=0 builds keep working
)

// Record is one stored chat line.
type Record struct {
	Profile string
	// Buffer is the display name. Key is the case-folded form used for lookups.
	Buffer, Key string
	MsgID       string
	At          time.Time
	Author      string
	Text        string
	Kind        int
	Highlight   bool
	Action      bool
}

// Store is safe for concurrent use. A nil *Store ignores every call, so callers
// need no checks when history is switched off.
type Store struct {
	db     *sql.DB
	in     chan Record
	done   chan struct{}
	once   sync.Once
	closed chan struct{}
	sync   chan chan struct{}
}

const schema = `
CREATE TABLE IF NOT EXISTS lines (
	id        INTEGER PRIMARY KEY,
	profile   TEXT NOT NULL,
	buffer    TEXT NOT NULL,
	key       TEXT NOT NULL,
	msgid     TEXT NOT NULL DEFAULT '',
	at        INTEGER NOT NULL,
	author    TEXT NOT NULL DEFAULT '',
	text      TEXT NOT NULL,
	kind      INTEGER NOT NULL DEFAULT 0,
	highlight INTEGER NOT NULL DEFAULT 0,
	action    INTEGER NOT NULL DEFAULT 0
);
CREATE UNIQUE INDEX IF NOT EXISTS lines_msgid ON lines(profile, key, msgid) WHERE msgid != '';
CREATE INDEX IF NOT EXISTS lines_buffer ON lines(profile, key, at);
CREATE INDEX IF NOT EXISTS lines_at ON lines(at);
`

// DefaultPath is where the log lives, next to config.toml.
func DefaultPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "irkki", "history.db"), nil
}

// Open creates the database at path with mode 0600 if it is missing.
func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	if f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600); err != nil {
		return nil, err
	} else {
		_ = f.Close()
	}
	// WAL and a busy timeout let the terminal and desktop clients share the file.
	dsn := "file:" + filepath.ToSlash(path) + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=synchronous(NORMAL)"
	if filepath.VolumeName(path) != "" {
		dsn = "file:/" + filepath.ToSlash(path) + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=synchronous(NORMAL)"
	}
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(2)
	if _, err := db.Exec(schema); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("history: %w", err)
	}
	s := &Store{db: db, in: make(chan Record, 4096), done: make(chan struct{}), closed: make(chan struct{}), sync: make(chan chan struct{})}
	go s.writer()
	return s, nil
}

// Add queues a line. It never blocks: when the queue is full the line is dropped,
// which only costs a gap in the log.
func (s *Store) Add(r Record) {
	if s == nil || r.Profile == "" || r.Text == "" {
		return
	}
	if r.Key == "" {
		r.Key = strings.ToLower(r.Buffer)
	}
	select {
	case <-s.closed:
	case s.in <- r:
	default:
	}
}

func (s *Store) writer() {
	defer close(s.done)
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	var batch []Record
	flush := func() {
		if len(batch) > 0 {
			s.write(batch)
			batch = batch[:0]
		}
	}
	for {
		select {
		case r := <-s.in:
			batch = append(batch, r)
			if len(batch) >= 256 {
				flush()
			}
		case <-tick.C:
			flush()
		case ack := <-s.sync:
			for drained := false; !drained; {
				select {
				case r := <-s.in:
					batch = append(batch, r)
				default:
					drained = true
				}
			}
			flush()
			close(ack)
		case <-s.closed:
			for {
				select {
				case r := <-s.in:
					batch = append(batch, r)
				default:
					flush()
					return
				}
			}
		}
	}
}

func (s *Store) write(batch []Record) {
	tx, err := s.db.Begin()
	if err != nil {
		return
	}
	stmt, err := tx.Prepare(`INSERT OR IGNORE INTO lines(profile,buffer,key,msgid,at,author,text,kind,highlight,action) VALUES(?,?,?,?,?,?,?,?,?,?)`)
	if err != nil {
		_ = tx.Rollback()
		return
	}
	defer stmt.Close()
	for _, r := range batch {
		_, _ = stmt.Exec(r.Profile, r.Buffer, r.Key, r.MsgID, r.At.UnixNano(), r.Author, r.Text, r.Kind, flag(r.Highlight), flag(r.Action))
	}
	_ = tx.Commit()
}

// Flush blocks until every line queued so far is on disk.
func (s *Store) Flush() {
	if s == nil {
		return
	}
	ack := make(chan struct{})
	select {
	case s.sync <- ack:
		<-ack
	case <-s.closed:
	}
}

// Close drains the queue and releases the file.
func (s *Store) Close() error {
	if s == nil {
		return nil
	}
	var err error
	s.once.Do(func() {
		close(s.closed)
		<-s.done
		err = s.db.Close()
	})
	return err
}

// Before returns up to limit lines of one buffer older than before, newest
// last. A zero before means "from the end".
func (s *Store) Before(profile, key string, before time.Time, limit int) ([]Record, error) {
	return s.BeforeContext(context.Background(), profile, key, before, limit)
}

func (s *Store) BeforeContext(ctx context.Context, profile, key string, before time.Time, limit int) ([]Record, error) {
	if s == nil {
		return nil, nil
	}
	upper := int64(1<<63 - 1)
	if !before.IsZero() {
		upper = before.UnixNano()
	}
	rows, err := s.db.QueryContext(ctx, `SELECT profile,buffer,key,msgid,at,author,text,kind,highlight,action FROM lines
		WHERE profile=? AND key=? AND at<? ORDER BY at DESC, id DESC LIMIT ?`, profile, key, upper, limit)
	if err != nil {
		return nil, err
	}
	out, err := scan(rows)
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out, err
}

// Query describes a search. Empty fields match everything.
type Query struct {
	Text    string // case-insensitive substring
	Profile string // limit to one network
	Key     string // limit to one case-folded buffer name
	Author  string
	Limit   int
}

// Search returns matches newest first.
func (s *Store) Search(q Query) ([]Record, error) {
	if s == nil {
		return nil, nil
	}
	if q.Limit <= 0 {
		q.Limit = 200
	}
	var where []string
	var args []any
	if q.Text != "" {
		where = append(where, `text LIKE ? ESCAPE '\'`)
		args = append(args, "%"+likeEscape(q.Text)+"%")
	}
	if q.Profile != "" {
		where = append(where, "profile=?")
		args = append(args, q.Profile)
	}
	if q.Key != "" {
		where = append(where, "key=?")
		args = append(args, q.Key)
	}
	if q.Author != "" {
		where = append(where, "author=? COLLATE NOCASE")
		args = append(args, q.Author)
	}
	if len(where) == 0 {
		return nil, errors.New("history: empty search")
	}
	args = append(args, q.Limit)
	rows, err := s.db.Query(`SELECT profile,buffer,key,msgid,at,author,text,kind,highlight,action FROM lines WHERE `+
		strings.Join(where, " AND ")+` ORDER BY at DESC, id DESC LIMIT ?`, args...)
	if err != nil {
		return nil, err
	}
	return scan(rows)
}

// Delete removes everything stored for a profile. It returns the row count.
func (s *Store) Delete(profile string) (int64, error) {
	if s == nil {
		return 0, nil
	}
	res, err := s.db.Exec(`DELETE FROM lines WHERE profile=?`, profile)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func likeEscape(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(s)
}

func scan(rows *sql.Rows) ([]Record, error) {
	defer rows.Close()
	var out []Record
	for rows.Next() {
		var r Record
		var at int64
		var hl, act int
		if err := rows.Scan(&r.Profile, &r.Buffer, &r.Key, &r.MsgID, &at, &r.Author, &r.Text, &r.Kind, &hl, &act); err != nil {
			return out, err
		}
		r.At = time.Unix(0, at)
		r.Highlight, r.Action = hl != 0, act != 0
		out = append(out, r)
	}
	return out, rows.Err()
}

func flag(b bool) int {
	if b {
		return 1
	}
	return 0
}
