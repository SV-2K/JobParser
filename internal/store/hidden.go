package store

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// StatusHidden is a list-filter value, never stored in jobs.status: hiding a
// job keeps its real status. In ListFilter.Statuses it selects hidden jobs,
// which no other status value matches.
const StatusHidden = "hidden"

// hiddenCond matches jobs the user has hidden.
const hiddenCond = `id IN (SELECT job_id FROM hidden_jobs)`

// Hide hides a job from the default listing until Unhide. Hiding a hidden job
// is a no-op; an unknown id returns an error wrapping sql.ErrNoRows.
func (s *Store) Hide(ctx context.Context, id int64, now time.Time) error {
	var one int
	if err := s.db.QueryRowContext(ctx, `SELECT 1 FROM jobs WHERE id=?`, id).Scan(&one); err != nil {
		return fmt.Errorf("store: hide job %d: %w", id, err)
	}
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO hidden_jobs (job_id, hidden_at) VALUES (?,?) ON CONFLICT(job_id) DO NOTHING`,
		id, now.Unix()); err != nil {
		return fmt.Errorf("store: hide job %d: %w", id, err)
	}
	return nil
}

// Unhide puts a hidden job back in the listing with its status unchanged.
// Unhiding a visible or unknown job is a no-op.
func (s *Store) Unhide(ctx context.Context, id int64) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM hidden_jobs WHERE job_id=?`, id); err != nil {
		return fmt.Errorf("store: unhide job %d: %w", id, err)
	}
	return nil
}

// statusCond builds the condition for a status selection. Each job counts as
// exactly one display status: StatusHidden when hidden, else its stored
// status. An empty selection matches every visible job.
func statusCond(statuses []string) (string, []any) {
	var real []any
	showHidden := false
	for _, st := range statuses {
		if st == StatusHidden {
			showHidden = true
		} else {
			real = append(real, st)
		}
	}
	visible := "NOT " + hiddenCond
	if len(real) > 0 {
		visible += " AND status IN (" + strings.TrimSuffix(strings.Repeat("?,", len(real)), ",") + ")"
	}
	switch {
	case showHidden && len(real) == 0:
		return hiddenCond, nil
	case showHidden:
		return "(" + hiddenCond + " OR (" + visible + "))", real
	default:
		return visible, real
	}
}
