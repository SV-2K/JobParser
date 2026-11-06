package store

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"JobParser/internal/job"
)

var t0 = time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)

func newStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(t.TempDir() + "/test.db")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func p(source, id, title, company, location string) job.Posting {
	return job.Posting{
		Source: source, SourceJobID: id, URL: "https://" + source + "/" + id,
		Title: title, Company: company, Location: location, Description: "desc",
	}
}

func mustIngest(t *testing.T, s *Store, po job.Posting, passed bool, now time.Time) (int64, Outcome) {
	t.Helper()
	id, out, err := s.Ingest(context.Background(), po, passed, now)
	if err != nil {
		t.Fatalf("Ingest: %v", err)
	}
	return id, out
}

func list(t *testing.T, s *Store, f ListFilter) []JobRow {
	t.Helper()
	rows, err := s.ListJobs(context.Background(), f)
	if err != nil {
		t.Fatalf("ListJobs: %v", err)
	}
	return rows
}

func TestIngestKnownKeepsStatus(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	id, out := mustIngest(t, s, p("remoteok", "1", "Go Dev", "Acme", "Remote"), true, t0)
	if out != Inserted {
		t.Fatalf("outcome = %v", out)
	}
	if err := s.MarkApplied(ctx, id, 6000, "EUR"); err != nil {
		t.Fatal(err)
	}
	id2, out := mustIngest(t, s, p("remoteok", "1", "Go Dev", "Acme", "Remote"), true, t0.Add(time.Hour))
	if out != Known || id2 != id {
		t.Fatalf("got %d %v, want %d Known", id2, out, id)
	}
	known, err := s.Known(ctx, "remoteok", "1")
	if err != nil || !known {
		t.Fatalf("Known = %v, %v", known, err)
	}
	rows := list(t, s, ListFilter{Statuses: []string{StatusApplied}})
	if len(rows) != 1 || rows[0].Status != StatusApplied || rows[0].RequestedAmount != 6000 || rows[0].RequestedCurrency != "EUR" {
		t.Fatalf("rows = %+v", rows)
	}
}

func TestIngestMergesAcrossSources(t *testing.T) {
	s := newStore(t)
	id, _ := mustIngest(t, s, p("remoteok", "1", "Go Dev", "Acme", "Remote"), true, t0)
	id2, out := mustIngest(t, s, p("himalayas", "x", "Go Dev", "Acme", "Remote"), true, t0.Add(48*time.Hour))
	if out != Merged || id2 != id {
		t.Fatalf("got %d %v", id2, out)
	}
	rows := list(t, s, ListFilter{})
	if len(rows) != 1 || len(rows[0].Sources) != 2 {
		t.Fatalf("rows = %+v", rows)
	}
	if rows[0].Sources[0].Source != "remoteok" || rows[0].Sources[1].Source != "himalayas" {
		t.Fatalf("sources = %+v", rows[0].Sources)
	}
}

func TestIngestNoMergeAcrossLocations(t *testing.T) {
	s := newStore(t)
	mustIngest(t, s, p("remoteok", "1", "Go Dev", "Acme", "Berlin"), true, t0)
	_, out := mustIngest(t, s, p("himalayas", "2", "Go Dev", "Acme", "Remote EU"), true, t0)
	if out != Inserted || len(list(t, s, ListFilter{})) != 2 {
		t.Fatalf("outcome %v", out)
	}
}

func TestIngestRepostAfterWindow(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	id, _ := mustIngest(t, s, p("remoteok", "1", "Go Dev", "Acme", "Remote"), true, t0)
	if err := s.MarkApplied(ctx, id, 0, ""); err != nil {
		t.Fatal(err)
	}
	id2, out := mustIngest(t, s, p("remoteok", "2", "Go Dev", "Acme", "Remote"), true, t0.Add(31*24*time.Hour))
	if out != Inserted || id2 == id {
		t.Fatalf("got %d %v", id2, out)
	}
	rows := list(t, s, ListFilter{Statuses: []string{StatusNew}})
	if len(rows) != 1 || rows[0].ID != id2 {
		t.Fatalf("rows = %+v", rows)
	}
}

func TestFilteredNeverListed(t *testing.T) {
	s := newStore(t)
	_, out := mustIngest(t, s, p("remoteok", "1", "Sales", "Acme", "Remote"), false, t0)
	if out != Inserted {
		t.Fatalf("outcome %v", out)
	}
	if rows := list(t, s, ListFilter{ShowSkipped: true}); len(rows) != 0 {
		t.Fatalf("rows = %+v", rows)
	}
	names, err := s.CompanyNames(context.Background())
	if err != nil || len(names) != 0 {
		t.Fatalf("names = %v, %v", names, err)
	}
	// A filtered job must not absorb a later passed duplicate.
	_, out = mustIngest(t, s, p("himalayas", "2", "Sales", "Acme", "Remote"), true, t0)
	if out != Inserted {
		t.Fatalf("outcome %v", out)
	}
}

func TestMarkViewedOnlyFromNew(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	a, _ := mustIngest(t, s, p("remoteok", "1", "A", "Acme", "Remote"), true, t0)
	b, _ := mustIngest(t, s, p("remoteok", "2", "B", "Acme", "Remote"), true, t0)
	url, err := s.MarkViewed(ctx, a)
	if err != nil || url != "https://remoteok/1" {
		t.Fatalf("url=%q err=%v", url, err)
	}
	if err := s.MarkApplied(ctx, b, 0, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.MarkViewed(ctx, b); err != nil {
		t.Fatal(err)
	}
	for _, r := range list(t, s, ListFilter{}) {
		want := StatusViewed
		if r.ID == b {
			want = StatusApplied
		}
		if r.Status != want {
			t.Errorf("job %d status %q, want %q", r.ID, r.Status, want)
		}
	}
}

func TestListFilters(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	po := p("remoteok", "1", "Senior Go Engineer", "Acme", "Remote")
	po.PostedAt = t0.Add(-10 * 24 * time.Hour)
	a, _ := mustIngest(t, s, po, true, t0)
	b, _ := mustIngest(t, s, p("remoteok", "2", "Python Dev", "Globex", "Remote"), true, t0)
	c, _ := mustIngest(t, s, p("remoteok", "3", "Rust Dev", "Initech", "Remote"), true, t0)
	if _, err := s.db.ExecContext(ctx, `UPDATE jobs SET state=? WHERE id=?`, StateSkipped, c); err != nil {
		t.Fatal(err)
	}

	ids := func(f ListFilter) map[int64]bool {
		m := map[int64]bool{}
		for _, r := range list(t, s, f) {
			m[r.ID] = true
		}
		return m
	}
	if m := ids(ListFilter{Query: "go eng"}); len(m) != 1 || !m[a] {
		t.Errorf("query title: %v", m)
	}
	if m := ids(ListFilter{Query: "GLOBEX"}); len(m) != 1 || !m[b] {
		t.Errorf("query company: %v", m)
	}
	if m := ids(ListFilter{Company: "Acme"}); len(m) != 1 || !m[a] {
		t.Errorf("company: %v", m)
	}
	if m := ids(ListFilter{Company: "acme"}); len(m) != 0 {
		t.Errorf("company must be exact: %v", m)
	}
	// a posted 10 days before t0; b first seen at t0.
	if m := ids(ListFilter{PostedFrom: t0.Add(-24 * time.Hour)}); len(m) != 1 || !m[b] {
		t.Errorf("PostedFrom: %v", m)
	}
	if m := ids(ListFilter{PostedTo: t0.Add(-24 * time.Hour)}); len(m) != 1 || !m[a] {
		t.Errorf("PostedTo: %v", m)
	}
	if m := ids(ListFilter{}); m[c] || len(m) != 2 {
		t.Errorf("skipped visible: %v", m)
	}
	if m := ids(ListFilter{ShowSkipped: true}); !m[c] || len(m) != 3 {
		t.Errorf("ShowSkipped: %v", m)
	}
	n, err := s.CountSkipped(ctx, ListFilter{})
	if err != nil || n != 1 {
		t.Errorf("CountSkipped = %d, %v", n, err)
	}
	n, err = s.CountSkipped(ctx, ListFilter{Company: "Acme"})
	if err != nil || n != 0 {
		t.Errorf("CountSkipped filtered = %d, %v", n, err)
	}
	got, err := s.NewSince(ctx, t0)
	if err != nil || got != 3 {
		t.Errorf("NewSince = %d, %v", got, err)
	}
	names, _ := s.CompanyNames(ctx)
	if len(names) != 3 || names[0] != "Acme" {
		t.Errorf("names = %v", names)
	}
	rows := list(t, s, ListFilter{Company: "Acme"})
	if !rows[0].PostedKnown || !rows[0].PostedAt.Equal(po.PostedAt) {
		t.Errorf("posted = %+v", rows[0])
	}
}

func TestIngestValidation(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	noURL := p("remoteok", "1", "T", "A", "L")
	noURL.URL = ""
	bad := []job.Posting{
		p("remoteok", "", "T", "A", "L"),
		noURL,
		p("remoteok", "1", "", "A", "L"),
	}
	for i, po := range bad {
		if _, _, err := s.Ingest(ctx, po, true, t0); err == nil {
			t.Errorf("case %d: expected error", i)
		}
	}
	ft := p("hn", "1", "", "A", "L")
	ft.FreeText = true
	if _, out, err := s.Ingest(ctx, ft, true, t0); err != nil || out != Inserted {
		t.Errorf("free text: %v %v", out, err)
	}
}

func TestEmptyTitleNeverMerges(t *testing.T) {
	s := newStore(t)
	a := p("hn", "1", "", "", "")
	a.FreeText = true
	b := p("hn", "2", "", "", "")
	b.FreeText = true
	id1, o1 := mustIngest(t, s, a, true, t0)
	id2, o2 := mustIngest(t, s, b, true, t0.Add(time.Hour))
	if o1 != Inserted || o2 != Inserted || id1 == id2 {
		t.Fatalf("got (%d,%v) (%d,%v)", id1, o1, id2, o2)
	}
}

func TestPragmasOnEveryConnection(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	c1, err := s.db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer c1.Close()
	c2, err := s.db.Conn(ctx) // second concurrent connection
	if err != nil {
		t.Fatal(err)
	}
	defer c2.Close()
	for i, c := range []*sql.Conn{c1, c2} {
		var fk, bt int
		var jm string
		if err := c.QueryRowContext(ctx, `PRAGMA foreign_keys`).Scan(&fk); err != nil || fk != 1 {
			t.Errorf("conn %d foreign_keys = %d, %v", i, fk, err)
		}
		if err := c.QueryRowContext(ctx, `PRAGMA busy_timeout`).Scan(&bt); err != nil || bt != 5000 {
			t.Errorf("conn %d busy_timeout = %d, %v", i, bt, err)
		}
		if err := c.QueryRowContext(ctx, `PRAGMA journal_mode`).Scan(&jm); err != nil || jm != "wal" {
			t.Errorf("conn %d journal_mode = %q, %v", i, jm, err)
		}
	}
}
