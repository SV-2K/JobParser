package store

import (
	"context"
	"fmt"
	"strings"
)

// UnratedJob is a job waiting for a rating, with the fields the filters read.
type UnratedJob struct {
	ID              int64
	Title, Location string
	FreeText        bool
}

// Unrated returns every pending or failed job, oldest first, so the scan can
// apply the current filters to jobs stored under older ones.
func (s *Store) Unrated(ctx context.Context) ([]UnratedJob, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, title, location, free_text FROM jobs WHERE state IN (?,?) ORDER BY id`, StatePending, StateFailed)
	if err != nil {
		return nil, fmt.Errorf("store: unrated: %w", err)
	}
	defer rows.Close()
	var out []UnratedJob
	for rows.Next() {
		var j UnratedJob
		var free int
		if err := rows.Scan(&j.ID, &j.Title, &j.Location, &free); err != nil {
			return nil, fmt.Errorf("store: scan unrated: %w", err)
		}
		j.FreeText = free == 1
		out = append(out, j)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: unrated: %w", err)
	}
	return out, nil
}

// markFilteredBatch bounds the number of SQL variables per UPDATE.
const markFilteredBatch = 500

// MarkFiltered hides the given jobs as filtered so they are never rated or
// listed. Only pending and failed jobs change: a rated or skipped job keeps
// its rating. It returns how many jobs changed.
func (s *Store) MarkFiltered(ctx context.Context, ids []int64) (int, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("store: mark filtered: %w", err)
	}
	defer tx.Rollback()
	changed := 0
	for start := 0; start < len(ids); start += markFilteredBatch {
		batch := ids[start:min(start+markFilteredBatch, len(ids))]
		args := []any{StateFiltered, StatePending, StateFailed}
		for _, id := range batch {
			args = append(args, id)
		}
		res, err := tx.ExecContext(ctx,
			`UPDATE jobs SET state=? WHERE state IN (?,?) AND id IN (`+
				strings.TrimSuffix(strings.Repeat("?,", len(batch)), ",")+`)`, args...)
		if err != nil {
			return 0, fmt.Errorf("store: mark filtered: %w", err)
		}
		n, err := res.RowsAffected()
		if err != nil {
			return 0, fmt.Errorf("store: mark filtered: %w", err)
		}
		changed += int(n)
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("store: mark filtered: %w", err)
	}
	return changed, nil
}
