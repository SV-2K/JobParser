package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// Company origins.
const (
	OriginConfig     = "config"
	OriginDiscovered = "discovered"
)

// Company is an ATS board (ats + slug) polled for jobs.
type Company struct {
	ATS, Slug, Origin string // origin: "config" | "discovered"
	Ignored           bool
	AddedAt           time.Time
	LastPolledAt      time.Time
	LastRelevantAt    time.Time
	LastErrorAt       time.Time
	LastError         string
}

// SyncConfigCompanies makes the config-origin rows match seeds (ats -> slugs):
// each seed is upserted with origin config (an existing discovered row becomes config;
// ignored and added_at are kept), and config rows missing from seeds are deleted.
func (s *Store) SyncConfigCompanies(ctx context.Context, seeds map[string][]string, now time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store: sync companies begin: %w", err)
	}
	defer tx.Rollback()
	want := map[[2]string]bool{}
	for ats, slugs := range seeds {
		for _, slug := range slugs {
			want[[2]string{ats, slug}] = true
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO companies (ats, slug, origin, added_at) VALUES (?,?,?,?)
				 ON CONFLICT(ats, slug) DO UPDATE SET origin=excluded.origin`,
				ats, slug, OriginConfig, now.Unix()); err != nil {
				return fmt.Errorf("store: sync companies upsert: %w", err)
			}
		}
	}
	rows, err := tx.QueryContext(ctx, `SELECT ats, slug FROM companies WHERE origin=?`, OriginConfig)
	if err != nil {
		return fmt.Errorf("store: sync companies list: %w", err)
	}
	var stale [][2]string
	for rows.Next() {
		var k [2]string
		if err := rows.Scan(&k[0], &k[1]); err != nil {
			rows.Close()
			return fmt.Errorf("store: sync companies scan: %w", err)
		}
		if !want[k] {
			stale = append(stale, k)
		}
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return fmt.Errorf("store: sync companies list: %w", err)
	}
	for _, k := range stale {
		if _, err := tx.ExecContext(ctx, `DELETE FROM companies WHERE ats=? AND slug=?`, k[0], k[1]); err != nil {
			return fmt.Errorf("store: sync companies delete: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("store: sync companies commit: %w", err)
	}
	return nil
}

// AddDiscovered records a discovered board; it returns false when the row already
// exists (ignored or not).
func (s *Store) AddDiscovered(ctx context.Context, ats, slug string, now time.Time) (bool, error) {
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO companies (ats, slug, origin, added_at) VALUES (?,?,?,?) ON CONFLICT(ats, slug) DO NOTHING`,
		ats, slug, OriginDiscovered, now.Unix())
	if err != nil {
		return false, fmt.Errorf("store: add discovered: %w", err)
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// ListCompanies returns all companies ordered by ats, slug.
func (s *Store) ListCompanies(ctx context.Context) ([]Company, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT ats, slug, origin, ignored, added_at, last_polled_at, last_relevant_at, last_error, last_error_at
		 FROM companies ORDER BY ats, slug`)
	if err != nil {
		return nil, fmt.Errorf("store: list companies: %w", err)
	}
	defer rows.Close()
	var out []Company
	for rows.Next() {
		var c Company
		var ignored int
		var added int64
		var polled, relevant, errAt sql.NullInt64
		if err := rows.Scan(&c.ATS, &c.Slug, &c.Origin, &ignored, &added, &polled, &relevant, &c.LastError, &errAt); err != nil {
			return nil, fmt.Errorf("store: scan company: %w", err)
		}
		c.Ignored, c.AddedAt = ignored != 0, time.Unix(added, 0).UTC()
		c.LastPolledAt, c.LastRelevantAt, c.LastErrorAt = timeFromNull(polled), timeFromNull(relevant), timeFromNull(errAt)
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: list companies: %w", err)
	}
	return out, nil
}

// RemoveCompany deletes a company row (no error if absent).
func (s *Store) RemoveCompany(ctx context.Context, ats, slug string) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM companies WHERE ats=? AND slug=?`, ats, slug); err != nil {
		return fmt.Errorf("store: remove company: %w", err)
	}
	return nil
}

// IgnoreCompany marks a company ignored; a missing row is inserted as discovered.
func (s *Store) IgnoreCompany(ctx context.Context, ats, slug string) error {
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO companies (ats, slug, origin, ignored, added_at) VALUES (?,?,?,1,?)
		 ON CONFLICT(ats, slug) DO UPDATE SET ignored=1`,
		ats, slug, OriginDiscovered, time.Now().Unix()); err != nil {
		return fmt.Errorf("store: ignore company: %w", err)
	}
	return nil
}

// RecordCompanyPoll stores the outcome of polling a company board: last_polled_at always;
// last_error/last_error_at on error, cleared error on success; last_relevant_at when relevant.
func (s *Store) RecordCompanyPoll(ctx context.Context, ats, slug string, now time.Time, relevant bool, fetchErr error) error {
	errText, errAt := "", any(nil)
	if fetchErr != nil {
		errText, errAt = fetchErr.Error(), now.Unix()
	}
	var q string
	args := []any{now.Unix(), errText}
	if fetchErr != nil {
		q = `UPDATE companies SET last_polled_at=?, last_error=?, last_error_at=?`
		args = append(args, errAt)
	} else {
		q = `UPDATE companies SET last_polled_at=?, last_error=?`
	}
	if relevant {
		q += `, last_relevant_at=?`
		args = append(args, now.Unix())
	}
	args = append(args, ats, slug)
	if _, err := s.db.ExecContext(ctx, q+` WHERE ats=? AND slug=?`, args...); err != nil {
		return fmt.Errorf("store: record company poll: %w", err)
	}
	return nil
}
