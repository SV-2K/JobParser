package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"JobParser/internal/job"
	"JobParser/internal/rating"
)

// maxRatingAttempts is how many failed rating attempts move a job to failed.
const maxRatingAttempts = 3

// QueueItem is a job waiting to be (re)rated.
type QueueItem struct {
	ID      int64
	Posting job.Posting
}

// RatingQueue returns at most limit jobs to rate: pending jobs with attempts left
// first, then stale rated/skipped jobs; each group newest first. limit <= 0 returns none.
func (s *Store) RatingQueue(ctx context.Context, limit int) ([]QueueItem, error) {
	if limit <= 0 {
		return nil, nil
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT j.id, j.title, j.company, j.location, j.url, j.apply_url, j.description, j.posted_at,
		   j.salary_min, j.salary_max, j.salary_currency, j.salary_period, j.salary_text, j.free_text,
		   COALESCE((SELECT source FROM job_sources WHERE job_id=j.id ORDER BY seen_at, rowid LIMIT 1), ''),
		   COALESCE((SELECT source_job_id FROM job_sources WHERE job_id=j.id ORDER BY seen_at, rowid LIMIT 1), '')
		 FROM jobs j
		 WHERE (j.state=? AND j.attempts<?) OR (j.stale=1 AND j.state IN (?,?))
		 ORDER BY (j.state=?) DESC, COALESCE(j.posted_at, j.first_seen_at) DESC, j.id DESC
		 LIMIT ?`,
		StatePending, maxRatingAttempts, StateRated, StateSkipped, StatePending, limit)
	if err != nil {
		return nil, fmt.Errorf("store: rating queue: %w", err)
	}
	defer rows.Close()
	var out []QueueItem
	for rows.Next() {
		var it QueueItem
		var posted sql.NullInt64
		var free int
		po := &it.Posting
		if err := rows.Scan(&it.ID, &po.Title, &po.Company, &po.Location, &po.URL, &po.ApplyURL, &po.Description,
			&posted, &po.Salary.Min, &po.Salary.Max, &po.Salary.Currency, &po.Salary.Period, &po.Salary.Text,
			&free, &po.Source, &po.SourceJobID); err != nil {
			return nil, fmt.Errorf("store: scan queue item: %w", err)
		}
		po.PostedAt, po.FreeText = timeFromNull(posted), free != 0
		out = append(out, it)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: rating queue: %w", err)
	}
	return out, nil
}

// SaveRating stores a rating result: state rated or skipped, the parts, notes and
// skip reasons; clears stale and attempts. The extracted salary fills in only an empty
// stored one; free-text jobs take the non-empty title, company and location.
func (s *Store) SaveRating(ctx context.Context, id int64, r rating.Result, now time.Time) error {
	state := StateRated
	if r.Skip {
		state = StateSkipped
	}
	notes, err := json.Marshal(nonNil(r.Notes))
	if err != nil {
		return fmt.Errorf("store: save rating: %w", err)
	}
	skips, err := json.Marshal(nonNil(r.SkipReasons))
	if err != nil {
		return fmt.Errorf("store: save rating: %w", err)
	}
	sal := r.Salary.ToSalary()
	res, err := s.db.ExecContext(ctx,
		`UPDATE jobs SET state=?, stale=0, attempts=0, rated_at=?,
		   tech_score=?, tech_reason=?, exp_score=?, exp_reason=?, domain_score=?, domain_reason=?,
		   english_c1=?, notes=?, skip_reasons=?,
		   salary_min      = CASE WHEN salary_min=0 AND salary_max=0 AND salary_text='' THEN ? ELSE salary_min END,
		   salary_max      = CASE WHEN salary_min=0 AND salary_max=0 AND salary_text='' THEN ? ELSE salary_max END,
		   salary_currency = CASE WHEN salary_min=0 AND salary_max=0 AND salary_text='' THEN ? ELSE salary_currency END,
		   salary_period   = CASE WHEN salary_min=0 AND salary_max=0 AND salary_text='' THEN ? ELSE salary_period END,
		   salary_text     = CASE WHEN salary_min=0 AND salary_max=0 AND salary_text='' THEN ? ELSE salary_text END,
		   title    = CASE WHEN free_text=1 AND ?<>'' THEN ? ELSE title END,
		   company  = CASE WHEN free_text=1 AND ?<>'' THEN ? ELSE company END,
		   location = CASE WHEN free_text=1 AND ?<>'' THEN ? ELSE location END
		 WHERE id=?`,
		state, now.Unix(),
		r.Tech.Score, r.Tech.Reason, r.Experience.Score, r.Experience.Reason, r.Domain.Score, r.Domain.Reason,
		boolInt(r.EnglishC1), string(notes), string(skips),
		sal.Min, sal.Max, sal.Currency, sal.Period, sal.Text,
		r.Title, r.Title, r.Company, r.Company, r.Location, r.Location, id)
	if err != nil {
		return fmt.Errorf("store: save rating: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("store: save rating: job %d not found", id)
	}
	return nil
}

func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

// RecordRatingFailure counts a failed rating attempt; the third one sets state failed.
func (s *Store) RecordRatingFailure(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx,
		`UPDATE jobs SET attempts=attempts+1,
		   state=CASE WHEN attempts+1>=? THEN ? ELSE state END WHERE id=?`,
		maxRatingAttempts, StateFailed, id)
	if err != nil {
		return fmt.Errorf("store: record rating failure: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("store: record rating failure: job %d not found", id)
	}
	return nil
}

// RecordRatingCall logs one call to the rating model (for the daily budget).
func (s *Store) RecordRatingCall(ctx context.Context, now time.Time) error {
	if _, err := s.db.ExecContext(ctx, `INSERT INTO rating_calls (at) VALUES (?)`, now.Unix()); err != nil {
		return fmt.Errorf("store: record rating call: %w", err)
	}
	return nil
}

// RatingCallsSince counts rating calls made at or after t.
func (s *Store) RatingCallsSince(ctx context.Context, t time.Time) (int, error) {
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM rating_calls WHERE at>=?`, t.Unix()).Scan(&n); err != nil {
		return 0, fmt.Errorf("store: rating calls since: %w", err)
	}
	return n, nil
}

// MarkStale queues jobs for re-rating and returns how many rows changed. Rated and
// skipped jobs become stale; failed jobs return to pending with attempts reset.
// With all=false only non-applied jobs first seen at or after since are touched.
// Filtered and pending jobs are never touched.
func (s *Store) MarkStale(ctx context.Context, since time.Time, all bool) (int, error) {
	scope, scopeArgs := "", []any(nil)
	if !all {
		scope, scopeArgs = ` AND status<>? AND first_seen_at>=?`, []any{StatusApplied, since.Unix()}
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("store: mark stale begin: %w", err)
	}
	defer tx.Rollback()
	total := 0
	for _, q := range []struct {
		stmt string
		args []any
	}{
		{`UPDATE jobs SET stale=1 WHERE state IN (?,?) AND stale=0` + scope,
			append([]any{StateRated, StateSkipped}, scopeArgs...)},
		{`UPDATE jobs SET state=?, attempts=0 WHERE state=?` + scope,
			append([]any{StatePending, StateFailed}, scopeArgs...)},
	} {
		res, err := tx.ExecContext(ctx, q.stmt, q.args...)
		if err != nil {
			return 0, fmt.Errorf("store: mark stale: %w", err)
		}
		n, _ := res.RowsAffected()
		total += int(n)
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("store: mark stale commit: %w", err)
	}
	return total, nil
}
