package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

const AlertsFilename = "alerts.db"
const alertsApplicationID = 0x534b5941 // SKYA

type AlertStore struct{ db *sql.DB }

type AlertEvent struct {
	ID         int64     `json:"id"`
	RuleID     int64     `json:"rule_id"`
	RuleName   string    `json:"rule_name"`
	Kind       Kind      `json:"target_kind"`
	Identifier string    `json:"target"`
	Type       string    `json:"type"`
	ObservedAt time.Time `json:"observed_at"`
}

// OpenAlerts opens existing alert data, or creates it if requested. No rules
// have been configured when it returns a nil store without an error.
func OpenAlerts(ctx context.Context, dir string, create bool) (*AlertStore, error) {
	path := filepath.Join(dir, AlertsFilename)
	if !create {
		if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
			return nil, nil
		} else if err != nil {
			return nil, err
		}
	}
	path, err := secureDatabaseFile(dir, AlertsFilename)
	if err != nil {
		return nil, err
	}
	db, err := connect(path, false)
	if err != nil {
		return nil, err
	}
	if err := initializeAlerts(ctx, db); err != nil {
		db.Close()
		return nil, fmt.Errorf("open alerts: %w", err)
	}
	return &AlertStore{db: db}, nil
}

func initializeAlerts(ctx context.Context, db *sql.DB) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	app, version, err := identity(ctx, tx)
	if err != nil {
		return err
	}
	if app == 0 && version == 0 {
		var count int
		if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_schema WHERE name NOT GLOB 'sqlite_*'").Scan(&count); err != nil {
			return err
		}
		if count != 0 {
			return fmt.Errorf("refusing to initialize an unrelated database")
		}
		schema := fmt.Sprintf(`
			CREATE TABLE alert_rules (
				id INTEGER PRIMARY KEY AUTOINCREMENT,
				kind TEXT NOT NULL, identifier TEXT NOT NULL, spec TEXT NOT NULL,
				previous INTEGER, last_poll_ns INTEGER, last_reading_ns INTEGER
			) STRICT;
			CREATE INDEX alert_rules_target ON alert_rules(kind, identifier);
			CREATE TABLE alert_inbox (
				id INTEGER PRIMARY KEY AUTOINCREMENT,
				rule_id INTEGER NOT NULL, rule_name TEXT NOT NULL,
				kind TEXT NOT NULL, identifier TEXT NOT NULL, event_type TEXT NOT NULL,
				observed_ns INTEGER NOT NULL,
				UNIQUE(rule_id, observed_ns)
			) STRICT;
			PRAGMA application_id = %d;
			PRAGMA user_version = 1;`, alertsApplicationID)
		if _, err := tx.ExecContext(ctx, schema); err != nil {
			return err
		}
	} else if app != alertsApplicationID || version != 1 {
		return fmt.Errorf("unsupported Sky alerts database (application %d, schema %d)", app, version)
	}
	return tx.Commit()
}

func (s *AlertStore) Close() error { return s.db.Close() }

func (s *AlertStore) Create(ctx context.Context, rule AlertRule) (SavedAlert, error) {
	if err := rule.Normalize(); err != nil {
		return SavedAlert{}, err
	}
	spec, err := json.Marshal(rule)
	if err != nil {
		return SavedAlert{}, err
	}
	result, err := s.db.ExecContext(ctx, "INSERT INTO alert_rules(kind, identifier, spec) VALUES(?, ?, ?)", rule.Kind, rule.Identifier, string(spec))
	if err != nil {
		return SavedAlert{}, err
	}
	id, err := result.LastInsertId()
	return SavedAlert{ID: id, AlertRule: rule}, err
}

func (s *AlertStore) List(ctx context.Context) ([]SavedAlert, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id, spec FROM alert_rules ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	rules := []SavedAlert{}
	for rows.Next() {
		var rule SavedAlert
		var spec string
		if err := rows.Scan(&rule.ID, &spec); err != nil {
			return nil, err
		}
		if err := decodeAlertRule(spec, &rule.AlertRule); err != nil {
			return nil, err
		}
		rules = append(rules, rule)
	}
	return rules, rows.Err()
}

func decodeAlertRule(spec string, rule *AlertRule) error {
	if err := json.Unmarshal([]byte(spec), rule); err != nil {
		return err
	}
	return rule.Normalize()
}

func (s *AlertStore) Remove(ctx context.Context, id int64) (bool, error) {
	result, err := s.db.ExecContext(ctx, "DELETE FROM alert_rules WHERE id = ?", id)
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	return count == 1, err
}

// Apply stores rule state and any inbox events in a single transaction.
// Duplicate and older readings cannot generate a second event.
func (s *AlertStore) Apply(ctx context.Context, sample AlertSample) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	poll := sample.At.UnixNano()
	rows, err := tx.QueryContext(ctx, `SELECT id, spec, previous, last_reading_ns
		FROM alert_rules WHERE kind = ? AND identifier = ?
		AND (last_poll_ns IS NULL OR last_poll_ns < ?) ORDER BY id`, sample.Kind, sample.Identifier, poll)
	if err != nil {
		return err
	}
	type ruleState struct {
		id       int64
		reading  sql.NullInt64
		previous sql.NullBool
		spec     string
	}
	var rules []ruleState
	for rows.Next() {
		var rule ruleState
		if err := rows.Scan(&rule.id, &rule.spec, &rule.previous, &rule.reading); err != nil {
			rows.Close()
			return err
		}
		rules = append(rules, rule)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for _, saved := range rules {
		var rule AlertRule
		if err := decodeAlertRule(saved.spec, &rule); err != nil {
			return err
		}
		next, observedAt, event := rule.evaluate(sample)
		var previous any = saved.previous
		reading := saved.reading
		switch {
		case observedAt.IsZero():
			previous = nil
		case !reading.Valid || observedAt.UnixNano() > reading.Int64:
			if saved.previous.Valid && saved.previous.Bool != next &&
				observedAt.Sub(time.Unix(0, reading.Int64)) <= rule.MaxGap {
				if _, err := tx.ExecContext(ctx, `INSERT INTO alert_inbox(rule_id, rule_name, kind, identifier, event_type, observed_ns)
					VALUES(?, ?, ?, ?, ?, ?) ON CONFLICT(rule_id, observed_ns) DO NOTHING`,
					saved.id, rule.Name, rule.Kind, rule.Identifier, event, observedAt.UnixNano()); err != nil {
					return err
				}
			}
			previous = next
			reading = sql.NullInt64{Int64: observedAt.UnixNano(), Valid: true}
		}
		if _, err := tx.ExecContext(ctx, "UPDATE alert_rules SET previous=?, last_poll_ns=?, last_reading_ns=? WHERE id=?",
			previous, poll, reading, saved.id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *AlertStore) Events(ctx context.Context, after int64, limit int) ([]AlertEvent, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, rule_id, rule_name, kind, identifier, event_type, observed_ns
		FROM alert_inbox WHERE id > ? ORDER BY id LIMIT ?`, after, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	events := []AlertEvent{}
	for rows.Next() {
		var event AlertEvent
		var observed int64
		if err := rows.Scan(&event.ID, &event.RuleID, &event.RuleName, &event.Kind, &event.Identifier, &event.Type, &observed); err != nil {
			return nil, err
		}
		event.ObservedAt = time.Unix(0, observed).UTC()
		events = append(events, event)
	}
	return events, rows.Err()
}
