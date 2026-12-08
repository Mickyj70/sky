package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

const (
	DaemonFilename      = "daemon.db"
	daemonApplicationID = 0x534b5944 // SKYD
	daemonSchemaVersion = 1
)

var ErrDaemonLocked = errors.New("daemon already owns this data directory")

type DaemonState struct {
	Interval  time.Duration
	Remaining int
	NextPoll  time.Time
	RetryAt   time.Time
}

type DaemonStore struct {
	db *sql.DB
}

func OpenDaemon(ctx context.Context, dir string) (*DaemonStore, error) {
	path, err := secureDatabaseFile(dir, DaemonFilename)
	if err != nil {
		return nil, err
	}
	db, err := connect(path, false)
	if err != nil {
		return nil, err
	}
	if err := initializeDaemon(ctx, db); err != nil {
		db.Close()
		return nil, fmt.Errorf("open daemon database: %w", err)
	}
	return &DaemonStore{db: db}, nil
}

// LockDaemon holds a SQLite writer lock in a separate file for the life of
// the runner. The operating system releases it if the process exits.
func LockDaemon(ctx context.Context, dir string) (func() error, error) {
	// Read-side status probes take the same lock briefly. Give those probes
	// time to finish so a status command cannot derail a concurrent start.
	return lockDaemon(ctx, dir, 500)
}

// DaemonRunning checks ownership without waiting for a running tracker.
func DaemonRunning(ctx context.Context, dir string) (bool, error) {
	unlock, err := lockDaemon(ctx, dir, 0)
	if errors.Is(err, ErrDaemonLocked) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	return false, unlock()
}

func lockDaemon(ctx context.Context, dir string, waitMillis int) (func() error, error) {
	path, err := secureDatabaseFile(dir, "daemon-lock.db")
	if err != nil {
		return nil, err
	}
	db, err := connect(path, false)
	if err != nil {
		return nil, err
	}
	if _, err := db.ExecContext(ctx, fmt.Sprintf("PRAGMA busy_timeout=%d", waitMillis)); err != nil {
		db.Close()
		return nil, err
	}
	// Keep the lock until the runner has joined its in-flight work, including
	// when the caller cancels its context to initiate shutdown.
	tx, err := db.BeginTx(context.WithoutCancel(ctx), nil)
	if err != nil {
		db.Close()
		var sqliteErr *sqlite.Error
		if errors.As(err, &sqliteErr) && sqliteErr.Code()&0xff == sqlite3.SQLITE_BUSY {
			return nil, fmt.Errorf("acquire daemon lock: %w", ErrDaemonLocked)
		}
		return nil, fmt.Errorf("acquire daemon lock: %w", err)
	}
	return func() error { return errors.Join(tx.Rollback(), db.Close()) }, nil
}

func secureDatabaseFile(dir, name string) (string, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	path, err := filepath.Abs(filepath.Join(dir, name))
	if err != nil {
		return "", err
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if err == nil {
		if err := file.Close(); err != nil {
			return "", err
		}
	} else if !errors.Is(err, os.ErrExist) {
		return "", err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("database must be a regular file: %s", path)
	}
	return path, nil
}

func initializeDaemon(ctx context.Context, db *sql.DB) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	app, version, err := identity(ctx, tx)
	if err != nil {
		return err
	}
	switch {
	case app == 0 && version == 0:
		var objects int
		if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_schema WHERE name NOT GLOB 'sqlite_*'").Scan(&objects); err != nil {
			return err
		}
		if objects != 0 {
			return fmt.Errorf("refusing to initialize an unrelated database")
		}
		schema := fmt.Sprintf(`CREATE TABLE daemon_state (
			id INTEGER PRIMARY KEY CHECK (id = 1),
			interval_ns INTEGER NOT NULL CHECK (interval_ns > 0),
			remaining INTEGER NOT NULL CHECK (remaining >= 0),
			next_poll_ns INTEGER,
			retry_at_ns INTEGER
		) STRICT;
		PRAGMA application_id = %d;
		PRAGMA user_version = %d;`, daemonApplicationID, daemonSchemaVersion)
		if _, err := tx.ExecContext(ctx, schema); err != nil {
			return err
		}
	case app != daemonApplicationID:
		return fmt.Errorf("database is not a Sky daemon database")
	case version != daemonSchemaVersion:
		return fmt.Errorf("unsupported daemon schema %d", version)
	}
	// The daemon database is new in v1.2. Initialize the latest-observation
	// table as well when opening databases produced by earlier development builds.
	if _, err := tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS daemon_latest (
		kind TEXT NOT NULL CHECK (kind IN ('registration','hex')),
		identifier TEXT NOT NULL,
		payload BLOB NOT NULL,
		PRIMARY KEY (kind, identifier)
	) STRICT, WITHOUT ROWID`); err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, "SELECT interval_ns, remaining, next_poll_ns, retry_at_ns FROM daemon_state LIMIT 0")
	if err != nil {
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *DaemonStore) Close() error { return s.db.Close() }

// Configure explicitly sets a new allowance. Existing poll and retry deadlines
// survive configuration changes.
func (s *DaemonStore) Configure(ctx context.Context, interval time.Duration, allowance int) error {
	if interval <= 0 || allowance <= 0 {
		return fmt.Errorf("daemon interval and allowance must be positive")
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO daemon_state(id, interval_ns, remaining)
		VALUES(1, ?, ?) ON CONFLICT(id) DO UPDATE SET
		interval_ns = excluded.interval_ns, remaining = excluded.remaining`, interval.Nanoseconds(), allowance)
	return err
}

// State returns sql.ErrNoRows until an operator configures the daemon.
func (s *DaemonStore) State(ctx context.Context) (DaemonState, error) {
	var state DaemonState
	var next, retry sql.NullInt64
	err := s.db.QueryRowContext(ctx, "SELECT interval_ns, remaining, next_poll_ns, retry_at_ns FROM daemon_state WHERE id = 1").
		Scan(&state.Interval, &state.Remaining, &next, &retry)
	if next.Valid {
		state.NextPoll = time.Unix(0, next.Int64).UTC()
	}
	if retry.Valid {
		state.RetryAt = time.Unix(0, retry.Int64).UTC()
	}
	return state, err
}

// BeginCycle claims a due cycle and advances the schedule from now. It skips
// missed cycles and does not spend an allowance until a request is reserved.
func (s *DaemonStore) BeginCycle(ctx context.Context, now time.Time) (bool, error) {
	stamp := now.UnixNano()
	result, err := s.db.ExecContext(ctx, `UPDATE daemon_state
		SET next_poll_ns = ? + interval_ns
		WHERE id = 1 AND remaining > 0
		AND (next_poll_ns IS NULL OR next_poll_ns <= ?)
		AND (retry_at_ns IS NULL OR retry_at_ns <= ?)`, stamp, stamp, stamp)
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	return count == 1, err
}

// Reserve commits one request before dispatch. The daemon calls it inside a
// claimed cycle. A cooldown received mid-cycle also blocks subsequent requests.
func (s *DaemonStore) Reserve(ctx context.Context, now time.Time) (bool, error) {
	result, err := s.db.ExecContext(ctx, `UPDATE daemon_state SET remaining = remaining - 1
		WHERE id = 1 AND remaining > 0 AND (retry_at_ns IS NULL OR retry_at_ns <= ?)`, now.UnixNano())
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	return count == 1, err
}

// RecordCooldown extends the provider retry deadline. A delayed response with
// an earlier deadline cannot shorten the current cooldown.
func (s *DaemonStore) RecordCooldown(ctx context.Context, retryAt time.Time) error {
	_, err := s.db.ExecContext(ctx, `UPDATE daemon_state SET retry_at_ns = ?
		WHERE id = 1 AND (retry_at_ns IS NULL OR retry_at_ns < ?)`, retryAt.UnixNano(), retryAt.UnixNano())
	return err
}

// SaveObservation replaces the last known observation for one target. The
// history database remains independent and optional.
func (s *DaemonStore) SaveObservation(ctx context.Context, kind Kind, identifier string, payload []byte) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO daemon_latest(kind, identifier, payload) VALUES(?, ?, ?)
		ON CONFLICT(kind, identifier) DO UPDATE SET payload = excluded.payload`, kind, identifier, payload)
	return err
}

func (s *DaemonStore) LatestObservations(ctx context.Context) ([][]byte, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT payload FROM daemon_latest ORDER BY kind, identifier")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var payloads [][]byte
	for rows.Next() {
		var payload []byte
		if err := rows.Scan(&payload); err != nil {
			return nil, err
		}
		payloads = append(payloads, payload)
	}
	return payloads, rows.Err()
}
