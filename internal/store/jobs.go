package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"JobParser/internal/job"
	"JobParser/internal/rating"
)

// Outcome says what Ingest did with a posting.
type Outcome int

const (
	Known Outcome = iota
	Merged
	Inserted
)

// Job processing states.
const (
	StateFiltered = "filtered"
	StatePending  = "pending"
	StateRated    = "rated"
	StateSkipped  = "skipped"
	StateFailed   = "failed"
)

// User-facing job statuses.
const (
	StatusNew     = "new"
	StatusViewed  = "viewed"
	StatusApplied = "applied"
)

// MergeWindow is how long after first sight a posting from another source merges into a job.
const MergeWindow = 30 * 24 * time.Hour

// SourceLink is one posting URL of a (possibly merged) job.
type SourceLink struct{ Source, URL string }

// JobRow is a job as shown in the list.
type JobRow struct {
	ID                                         int64
	Title, Company, Location, URL, Description string
	PostedAt                                   time.Time
	PostedKnown                                bool
	FirstSeenAt                                time.Time
	Salary                                     job.Salary
	State, Status                              string
	FreeText                                   bool
	Attempts                                   int
	RequestedAmount                            float64
	RequestedCurrency                          string
	Tech, Experience, Domain                   rating.Part
	EnglishC1                                  bool
	Hidden                                     bool // hidden by the user; Status is kept
	Notes                                      []string
	SkipReasons                                []rating.SkipReason
	Sources                                    []SourceLink // ordered by seen_at
}

// ListFilter selects jobs; zero values mean "no constraint", except that
// hidden jobs are listed only when Statuses holds StatusHidden.
type ListFilter struct {
	Query, Company       string
	PostedFrom, PostedTo time.Time
	Statuses             []string // stored statuses and/or StatusHidden
	ShowSkipped          bool
}

// Known reports whether (source, sourceJobID) has been ingested before.
func (s *Store) Known(ctx context.Context, source, sourceJobID string) (bool, error) {
	var one int
	err := s.db.QueryRowContext(ctx,
		`SELECT 1 FROM job_sources WHERE source=? AND source_job_id=?`, source, sourceJobID).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("store: known: %w", err)
	}
	return true, nil
}

// Ingest records a posting. passed=false stores it as filtered (never listed).
// It returns the job id and whether the posting was already known, merged into
// an existing job, or inserted as a new one.
func (s *Store) Ingest(ctx context.Context, p job.Posting, passed bool, now time.Time) (int64, Outcome, error) {
	if p.SourceJobID == "" || p.URL == "" || (p.Title == "" && !p.FreeText) {
		return 0, 0, fmt.Errorf("store: invalid posting (source=%q id=%q): source id, url and title are required", p.Source, p.SourceJobID)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, 0, fmt.Errorf("store: ingest begin: %w", err)
	}
	defer tx.Rollback()

	var id int64
	err = tx.QueryRowContext(ctx,
		`SELECT job_id FROM job_sources WHERE source=? AND source_job_id=?`, p.Source, p.SourceJobID).Scan(&id)
	if err == nil {
		return id, Known, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, 0, fmt.Errorf("store: ingest known check: %w", err)
	}

	key := job.MergeKey(p.Company, p.Title, p.Location)
	outcome := Inserted
	// A posting without a usable title (free text) has no identity to merge on.
	if passed && job.Normalize(p.Title) != "" {
		err = tx.QueryRowContext(ctx,
			`SELECT id FROM jobs WHERE merge_key=? AND state<>? AND first_seen_at>=?
			 ORDER BY first_seen_at DESC, id DESC LIMIT 1`,
			key, StateFiltered, now.Add(-MergeWindow).Unix()).Scan(&id)
		switch {
		case err == nil:
			outcome = Merged
		case errors.Is(err, sql.ErrNoRows):
		default:
			return 0, 0, fmt.Errorf("store: ingest merge lookup: %w", err)
		}
	}

	if outcome == Inserted {
		state := StatePending
		if !passed {
			state = StateFiltered
		}
		res, err := tx.ExecContext(ctx,
			`INSERT INTO jobs (merge_key, title, company, location, url, apply_url, description, free_text,
			   posted_at, first_seen_at, salary_min, salary_max, salary_currency, salary_period, salary_text, state)
			 VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			key, p.Title, p.Company, p.Location, p.URL, p.ApplyURL, p.Description, boolInt(p.FreeText),
			unixOrNil(p.PostedAt), now.Unix(), p.Salary.Min, p.Salary.Max, p.Salary.Currency,
			p.Salary.Period, p.Salary.Text, state)
		if err != nil {
			return 0, 0, fmt.Errorf("store: ingest insert job: %w", err)
		}
		if id, err = res.LastInsertId(); err != nil {
			return 0, 0, fmt.Errorf("store: ingest job id: %w", err)
		}
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO job_sources (source, source_job_id, job_id, url, seen_at) VALUES (?,?,?,?,?)`,
		p.Source, p.SourceJobID, id, p.URL, now.Unix()); err != nil {
		return 0, 0, fmt.Errorf("store: ingest insert source: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return 0, 0, fmt.Errorf("store: ingest commit: %w", err)
	}
	return id, outcome, nil
}

// MarkViewed moves a job from new to viewed (other statuses are kept) and returns its URL.
func (s *Store) MarkViewed(ctx context.Context, id int64) (string, error) {
	if _, err := s.db.ExecContext(ctx,
		`UPDATE jobs SET status=? WHERE id=? AND status=?`, StatusViewed, id, StatusNew); err != nil {
		return "", fmt.Errorf("store: mark viewed: %w", err)
	}
	var url string
	if err := s.db.QueryRowContext(ctx, `SELECT url FROM jobs WHERE id=?`, id).Scan(&url); err != nil {
		return "", fmt.Errorf("store: mark viewed url: %w", err)
	}
	return url, nil
}

// MarkApplied sets a job to applied with the requested salary (amount 0 = not given).
func (s *Store) MarkApplied(ctx context.Context, id int64, amount float64, currency string) error {
	res, err := s.db.ExecContext(ctx,
		`UPDATE jobs SET status=?, requested_amount=?, requested_currency=? WHERE id=?`,
		StatusApplied, amount, currency, id)
	if err != nil {
		return fmt.Errorf("store: mark applied: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("store: mark applied: job %d not found", id)
	}
	return nil
}

// jobColumns lists the columns scanJob reads, in order.
const jobColumns = `id, title, company, location, url, description, posted_at, first_seen_at,
	salary_min, salary_max, salary_currency, salary_period, salary_text, state, status, free_text, attempts,
	requested_amount, requested_currency, tech_score, tech_reason, exp_score, exp_reason,
	domain_score, domain_reason, english_c1, notes, skip_reasons,
	EXISTS(SELECT 1 FROM hidden_jobs h WHERE h.job_id=jobs.id)`

type rowScanner interface{ Scan(dest ...any) error }

func scanJob(r rowScanner) (JobRow, error) {
	var j JobRow
	var posted sql.NullInt64
	var seen int64
	var free, c1, hidden int
	var notes, skips string
	err := r.Scan(&j.ID, &j.Title, &j.Company, &j.Location, &j.URL, &j.Description, &posted, &seen,
		&j.Salary.Min, &j.Salary.Max, &j.Salary.Currency, &j.Salary.Period, &j.Salary.Text,
		&j.State, &j.Status, &free, &j.Attempts, &j.RequestedAmount, &j.RequestedCurrency,
		&j.Tech.Score, &j.Tech.Reason, &j.Experience.Score, &j.Experience.Reason,
		&j.Domain.Score, &j.Domain.Reason, &c1, &notes, &skips, &hidden)
	if err != nil {
		return j, err
	}
	j.PostedAt, j.PostedKnown = timeFromNull(posted), posted.Valid
	j.FirstSeenAt = time.Unix(seen, 0).UTC()
	j.FreeText, j.EnglishC1, j.Hidden = free != 0, c1 != 0, hidden != 0
	if err := decodeJSON(notes, &j.Notes); err != nil {
		return j, fmt.Errorf("notes of job %d: %w", j.ID, err)
	}
	if err := decodeJSON(skips, &j.SkipReasons); err != nil {
		return j, fmt.Errorf("skip_reasons of job %d: %w", j.ID, err)
	}
	return j, nil
}

// decodeJSON decodes a JSON array column; empty or '[]' yields a nil slice.
func decodeJSON[T any](s string, dst *[]T) error {
	*dst = nil
	if s == "" {
		return nil
	}
	if err := json.Unmarshal([]byte(s), dst); err != nil {
		return err
	}
	if len(*dst) == 0 {
		*dst = nil
	}
	return nil
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// where builds the WHERE clause for f. state is fixed when non-empty
// (used by CountSkipped); otherwise filtered is excluded and skipped
// is included only when f.ShowSkipped.
func (f ListFilter) where(onlyState string) (string, []any) {
	var conds []string
	var args []any
	if onlyState != "" {
		conds = append(conds, "state=?")
		args = append(args, onlyState)
	} else if f.ShowSkipped {
		conds = append(conds, "state<>?")
		args = append(args, StateFiltered)
	} else {
		conds = append(conds, "state NOT IN (?,?)")
		args = append(args, StateFiltered, StateSkipped)
	}
	if f.Query != "" {
		conds = append(conds, `(instr(lower(title), lower(?))>0 OR instr(lower(company), lower(?))>0)`)
		args = append(args, f.Query, f.Query)
	}
	if f.Company != "" {
		conds = append(conds, "company=?")
		args = append(args, f.Company)
	}
	if !f.PostedFrom.IsZero() {
		conds = append(conds, "COALESCE(posted_at, first_seen_at)>=?")
		args = append(args, f.PostedFrom.Unix())
	}
	if !f.PostedTo.IsZero() {
		conds = append(conds, "COALESCE(posted_at, first_seen_at)<=?")
		args = append(args, f.PostedTo.Unix())
	}
	cond, statusArgs := statusCond(f.Statuses)
	conds = append(conds, cond)
	args = append(args, statusArgs...)
	return strings.Join(conds, " AND "), args
}

// ListJobs returns jobs matching f (filtered jobs never; skipped only with ShowSkipped),
// newest first by COALESCE(posted_at, first_seen_at), then id.
func (s *Store) ListJobs(ctx context.Context, f ListFilter) ([]JobRow, error) {
	where, args := f.where("")
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+jobColumns+` FROM jobs WHERE `+where+` ORDER BY COALESCE(posted_at, first_seen_at) DESC, id DESC`, args...)
	if err != nil {
		return nil, fmt.Errorf("store: list jobs: %w", err)
	}
	defer rows.Close()
	var out []JobRow
	idx := map[int64]int{}
	for rows.Next() {
		j, err := scanJob(rows)
		if err != nil {
			return nil, fmt.Errorf("store: scan job: %w", err)
		}
		idx[j.ID] = len(out)
		out = append(out, j)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: list jobs: %w", err)
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	return out, s.loadSources(ctx, out, idx)
}

// loadSources fills Sources for the given rows with one extra query.
func (s *Store) loadSources(ctx context.Context, jobs []JobRow, idx map[int64]int) error {
	if len(jobs) == 0 {
		return nil
	}
	// Query by chunks to stay under SQLite's variable limit.
	const chunk = 500
	for start := 0; start < len(jobs); start += chunk {
		end := min(start+chunk, len(jobs))
		args := make([]any, 0, end-start)
		for _, j := range jobs[start:end] {
			args = append(args, j.ID)
		}
		rows, err := s.db.QueryContext(ctx,
			`SELECT job_id, source, url FROM job_sources WHERE job_id IN (`+
				strings.TrimSuffix(strings.Repeat("?,", len(args)), ",")+`) ORDER BY seen_at, rowid`, args...)
		if err != nil {
			return fmt.Errorf("store: load sources: %w", err)
		}
		for rows.Next() {
			var id int64
			var l SourceLink
			if err := rows.Scan(&id, &l.Source, &l.URL); err != nil {
				rows.Close()
				return fmt.Errorf("store: scan source: %w", err)
			}
			jobs[idx[id]].Sources = append(jobs[idx[id]].Sources, l)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return fmt.Errorf("store: load sources: %w", err)
		}
	}
	return nil
}

// CountSkipped counts skipped jobs matching the other filter fields.
func (s *Store) CountSkipped(ctx context.Context, f ListFilter) (int, error) {
	where, args := f.where(StateSkipped)
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM jobs WHERE `+where, args...).Scan(&n); err != nil {
		return 0, fmt.Errorf("store: count skipped: %w", err)
	}
	return n, nil
}

// CompanyNames returns the distinct non-empty company names of non-filtered jobs, sorted.
func (s *Store) CompanyNames(ctx context.Context) ([]string, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT DISTINCT company FROM jobs WHERE state<>? AND company<>'' ORDER BY company COLLATE NOCASE, company`, StateFiltered)
	if err != nil {
		return nil, fmt.Errorf("store: company names: %w", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// NewSince counts non-filtered jobs first seen at or after t.
func (s *Store) NewSince(ctx context.Context, t time.Time) (int, error) {
	var n int
	if err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM jobs WHERE state<>? AND first_seen_at>=?`, StateFiltered, t.Unix()).Scan(&n); err != nil {
		return 0, fmt.Errorf("store: new since: %w", err)
	}
	return n, nil
}
