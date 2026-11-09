package store

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"
)

// listIDs returns the ids ListJobs yields for f.
func listIDs(t *testing.T, s *Store, f ListFilter) map[int64]bool {
	t.Helper()
	m := map[int64]bool{}
	for _, r := range list(t, s, f) {
		m[r.ID] = true
	}
	return m
}

func TestHideRemovesJobFromDefaultListing(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	keep, _ := mustIngest(t, s, p("remoteok", "1", "Go Engineer", "Acme", "Remote"), true, t0)
	gone, _ := mustIngest(t, s, p("remoteok", "2", "Rust Engineer", "Acme", "Remote"), true, t0)
	if _, err := s.MarkViewed(ctx, gone); err != nil {
		t.Fatal(err)
	}
	if err := s.Hide(ctx, gone, t0); err != nil {
		t.Fatalf("Hide: %v", err)
	}
	if err := s.Hide(ctx, gone, t0); err != nil {
		t.Fatalf("Hide twice: %v", err)
	}
	if m := listIDs(t, s, ListFilter{}); len(m) != 1 || !m[keep] {
		t.Errorf("default listing = %v, want only %d", m, keep)
	}
	if m := listIDs(t, s, ListFilter{Statuses: []string{StatusViewed}}); len(m) != 0 {
		t.Errorf("viewed listing = %v, want the hidden viewed job left out", m)
	}
	if got := getJob(t, s, gone); got.Status != StatusViewed {
		t.Errorf("status after hide = %q, want it kept as viewed", got.Status)
	}
}

func TestHiddenPseudoStatusSelectsHiddenJobs(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	fresh, _ := mustIngest(t, s, p("remoteok", "1", "Go Engineer", "Acme", "Remote"), true, t0)
	applied, _ := mustIngest(t, s, p("remoteok", "2", "Java Engineer", "Acme", "Remote"), true, t0)
	hidden, _ := mustIngest(t, s, p("remoteok", "3", "Rust Engineer", "Acme", "Remote"), true, t0)
	if err := s.MarkApplied(ctx, applied, 0, ""); err != nil {
		t.Fatal(err)
	}
	if err := s.Hide(ctx, hidden, t0); err != nil {
		t.Fatal(err)
	}
	if m := listIDs(t, s, ListFilter{Statuses: []string{StatusHidden}}); len(m) != 1 || !m[hidden] {
		t.Errorf("hidden only = %v, want only %d", m, hidden)
	}
	m := listIDs(t, s, ListFilter{Statuses: []string{StatusNew, StatusHidden}})
	if len(m) != 2 || !m[fresh] || !m[hidden] || m[applied] {
		t.Errorf("new + hidden = %v, want %d and %d", m, fresh, hidden)
	}
	rows := list(t, s, ListFilter{Statuses: []string{StatusHidden}})
	if len(rows) != 1 || !rows[0].Hidden {
		t.Errorf("hidden row = %+v, want Hidden set", rows)
	}
	if rows := list(t, s, ListFilter{}); len(rows) != 2 || rows[0].Hidden || rows[1].Hidden {
		t.Errorf("visible rows must not be marked hidden: %+v", rows)
	}
}

func TestHiddenSkippedJobsLeaveTheSkippedCount(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	id, _ := mustIngest(t, s, p("remoteok", "1", "Go Engineer", "Acme", "Berlin"), true, t0)
	setState(t, s, id, StateSkipped, false)
	if err := s.Hide(ctx, id, t0); err != nil {
		t.Fatal(err)
	}
	if n, err := s.CountSkipped(ctx, ListFilter{}); err != nil || n != 0 {
		t.Errorf("CountSkipped = %d, %v; want 0", n, err)
	}
	if m := listIDs(t, s, ListFilter{ShowSkipped: true, Statuses: []string{StatusHidden}}); !m[id] {
		t.Errorf("hidden skipped job missing from the hidden listing: %v", m)
	}
}

func TestUnhideRestoresJob(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	id, _ := mustIngest(t, s, p("remoteok", "1", "Go Engineer", "Acme", "Remote"), true, t0)
	if err := s.Hide(ctx, id, t0); err != nil {
		t.Fatal(err)
	}
	if err := s.Unhide(ctx, id); err != nil {
		t.Fatalf("Unhide: %v", err)
	}
	if err := s.Unhide(ctx, id); err != nil {
		t.Fatalf("Unhide twice: %v", err)
	}
	if m := listIDs(t, s, ListFilter{}); !m[id] {
		t.Errorf("unhidden job missing: %v", m)
	}
}

func TestHideStaysWhenThePostingIsSeenAgain(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	id, _ := mustIngest(t, s, p("remoteok", "1", "Go Engineer", "Acme", "Remote"), true, t0)
	if err := s.Hide(ctx, id, t0); err != nil {
		t.Fatal(err)
	}
	mustIngest(t, s, p("remoteok", "1", "Go Engineer", "Acme", "Remote"), true, t0.Add(time.Hour))
	mustIngest(t, s, p("arbeitnow", "9", "Go Engineer", "Acme", "Remote"), true, t0.Add(time.Hour))
	if m := listIDs(t, s, ListFilter{}); len(m) != 0 {
		t.Errorf("hidden job came back after a rescan or merge: %v", m)
	}
}

func TestHideUnknownJob(t *testing.T) {
	s := newStore(t)
	if err := s.Hide(context.Background(), 42, t0); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("Hide(42) = %v, want sql.ErrNoRows", err)
	}
}
