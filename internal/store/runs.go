package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// SourceRun is the latest fetch status of one job source.
type SourceRun struct {
	Source, LastError                string
	LastRunAt, LastOKAt, LastErrorAt time.Time
	LastCount                        int
}

// RecordSourceRun stores the outcome of one fetch of source: last_run_at and
// last_count always; last_ok_at on success; last_error and last_error_at on error
// (last_ok_at is kept). A success leaves the previous error text and time in place;
// a run is failing only when last_error_at is after last_ok_at.
func (s *Store) RecordSourceRun(ctx context.Context, source string, now time.Time, count int, fetchErr error) error {
	var err error
	if fetchErr == nil {
		_, err = s.db.ExecContext(ctx,
			`INSERT INTO source_runs (source, last_run_at, last_ok_at, last_count) VALUES (?,?,?,?)
			 ON CONFLICT(source) DO UPDATE SET last_run_at=excluded.last_run_at,
			   last_ok_at=excluded.last_ok_at, last_count=excluded.last_count`,
			source, now.Unix(), now.Unix(), count)
	} else {
		_, err = s.db.ExecContext(ctx,
			`INSERT INTO source_runs (source, last_run_at, last_error, last_error_at, last_count) VALUES (?,?,?,?,?)
			 ON CONFLICT(source) DO UPDATE SET last_run_at=excluded.last_run_at,
			   last_error=excluded.last_error, last_error_at=excluded.last_error_at, last_count=excluded.last_count`,
			source, now.Unix(), fetchErr.Error(), now.Unix(), count)
	}
	if err != nil {
		return fmt.Errorf("store: record source run: %w", err)
	}
	return nil
}

// SourceRuns returns the status of every source that has run, ordered by source.
func (s *Store) SourceRuns(ctx context.Context) ([]SourceRun, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT source, last_run_at, last_ok_at, last_error, last_error_at, last_count FROM source_runs ORDER BY source`)
	if err != nil {
		return nil, fmt.Errorf("store: source runs: %w", err)
	}
	defer rows.Close()
	var out []SourceRun
	for rows.Next() {
		var r SourceRun
		var run, ok, errAt sql.NullInt64
		if err := rows.Scan(&r.Source, &run, &ok, &r.LastError, &errAt, &r.LastCount); err != nil {
			return nil, fmt.Errorf("store: scan source run: %w", err)
		}
		r.LastRunAt, r.LastOKAt, r.LastErrorAt = timeFromNull(run), timeFromNull(ok), timeFromNull(errAt)
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: source runs: %w", err)
	}
	return out, nil
}
