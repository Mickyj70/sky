package history

import (
	"context"
	"database/sql"
	"time"
)

// Scan visits a consistent, ordered window without loading the full archive.
func (s *Store) Scan(ctx context.Context, since, until *time.Time, visit func(Record) error) error {
	filter, err := (Filter{Since: since, Until: until, Limit: 1}).Validate()
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := validate(ctx, tx); err != nil {
		return err
	}
	where, args := filter.where()
	rows, err := tx.QueryContext(ctx, "SELECT key,kind,identifier,source,at_ns,payload FROM observations"+where+" ORDER BY at_ns,key", args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		record, _, err := scanRecord(rows)
		if err != nil {
			return err
		}
		if err := visit(record); err != nil {
			return err
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return tx.Commit()
}
