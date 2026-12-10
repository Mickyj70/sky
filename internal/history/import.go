package history

import (
	"context"

	"github.com/Mickyj70/sky/internal/tracking"
)

// Import saves a batch of historical observations without applying live retention.
func (s *Store) Import(ctx context.Context, observations []tracking.Observation) (int, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	stmt, err := tx.PrepareContext(ctx, "INSERT INTO observations(key,kind,identifier,source,at_ns,payload) VALUES(?,?,?,?,?,?) ON CONFLICT(key) DO NOTHING")
	if err != nil {
		return 0, err
	}
	defer stmt.Close()
	count := 0
	for _, observation := range observations {
		o, key, payload, err := encode(observation)
		if err != nil {
			return 0, err
		}
		result, err := stmt.ExecContext(ctx, key, o.Target.Kind, o.Target.Identifier, o.Result.Source, o.At.UnixNano(), string(payload))
		if err != nil {
			return 0, err
		}
		n, err := result.RowsAffected()
		if err != nil {
			return 0, err
		}
		count += int(n)
	}
	return count, tx.Commit()
}
