package store

import (
	"context"
	"testing"
	"time"

	"JobParser/internal/job"
	"JobParser/internal/rating"
)

func setState(t *testing.T, s *Store, id int64, state string, stale bool) {
	t.Helper()
	if _, err := s.db.Exec(`UPDATE jobs SET state=?, stale=? WHERE id=?`, state, boolInt(stale), id); err != nil {
		t.Fatal(err)
	}
}

func getJob(t *testing.T, s *Store, id int64) JobRow {
	t.Helper()
	j, err := scanJob(s.db.QueryRow(`SELECT `+jobColumns+` FROM jobs WHERE id=?`, id))
	if err != nil {
		t.Fatal(err)
	}
	return j
}

func isStale(t *testing.T, s *Store, id int64) bool {
	t.Helper()
	var v int
	if err := s.db.QueryRow(`SELECT stale FROM jobs WHERE id=?`, id).Scan(&v); err != nil {
		t.Fatal(err)
	}
	return v == 1
}

func queueIDs(t *testing.T, s *Store, limit int) []int64 {
	t.Helper()
	q, err := s.RatingQueue(context.Background(), limit)
	if err != nil {
		t.Fatal(err)
	}
	var ids []int64
	for _, it := range q {
		ids = append(ids, it.ID)
	}
	return ids
}

func eqIDs(a, b []int64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestRatingQueueOrder(t *testing.T) {
	s := newStore(t)
	mk := func(id string, posted time.Time) int64 {
		po := p("src", id, "Dev "+id, "Co"+id, "Remote")
		po.PostedAt = posted
		n, _ := mustIngest(t, s, po, true, t0)
		return n
	}
	a := mk("a", t0.Add(-3*time.Hour))
	b := mk("b", t0.Add(-2*time.Hour))
	c := mk("c", t0.Add(-1*time.Hour))
	stale := mk("s", t0.Add(-9*time.Hour))
	setState(t, s, stale, StateRated, true)
	failed := mk("f", t0)
	setState(t, s, failed, StateFailed, false)
	filtered := mk("x", t0)
	setState(t, s, filtered, StateFiltered, false)
	maxed := mk("att", t0)
	if _, err := s.db.Exec(`UPDATE jobs SET attempts=3 WHERE id=?`, maxed); err != nil {
		t.Fatal(err)
	}
	notStale := mk("r", t0)
	setState(t, s, notStale, StateRated, false)

	if got, want := queueIDs(t, s, 10), []int64{c, b, a, stale}; !eqIDs(got, want) {
		t.Errorf("queue = %v want %v", got, want)
	}
	if got, want := queueIDs(t, s, 2), []int64{c, b}; !eqIDs(got, want) {
		t.Errorf("limit 2 = %v want %v", got, want)
	}
	if got := queueIDs(t, s, 0); len(got) != 0 {
		t.Errorf("limit 0 = %v", got)
	}
}

func TestRatingQueuePosting(t *testing.T) {
	s := newStore(t)
	po := p("remoteok", "9", "Go Dev", "Acme", "Remote")
	po.ApplyURL, po.PostedAt = "https://apply", t0.Add(-time.Hour)
	po.Salary = job.Salary{Min: 1, Max: 2, Currency: "EUR", Period: "month", Text: "x"}
	id, _ := mustIngest(t, s, po, true, t0)
	mustIngest(t, s, p("lever", "L1", "Go Dev", "Acme", "Remote"), true, t0.Add(time.Hour)) // merges
	q, err := s.RatingQueue(context.Background(), 5)
	if err != nil || len(q) != 1 || q[0].ID != id {
		t.Fatalf("queue = %+v err=%v", q, err)
	}
	got := q[0].Posting
	if got.Source != "remoteok" || got.SourceJobID != "9" || got.Title != "Go Dev" || got.Company != "Acme" ||
		got.URL != po.URL || got.ApplyURL != "https://apply" || got.Description != "desc" ||
		!got.PostedAt.Equal(po.PostedAt) || got.Salary != po.Salary || got.FreeText {
		t.Errorf("posting = %+v", got)
	}
}

func TestSaveRatingStates(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	id, _ := mustIngest(t, s, p("a", "1", "Go Dev", "Acme", "Remote"), true, t0)
	r := rating.Result{
		Tech: rating.Part{Score: 8, Reason: "go"}, Experience: rating.Part{Score: 7, Reason: "yrs"},
		Domain: rating.Part{Score: 6, Reason: "dom"}, EnglishC1: true, Notes: []string{"n1"},
		Salary: rating.SalaryOut{Stated: true, Min: 5000, Currency: "EUR", Period: "month"},
	}
	if err := s.SaveRating(ctx, id, r, t0); err != nil {
		t.Fatal(err)
	}
	j := getJob(t, s, id)
	if j.State != StateRated || j.Tech.Score != 8 || j.Experience.Reason != "yrs" || j.Domain.Score != 6 ||
		!j.EnglishC1 || len(j.Notes) != 1 || j.Notes[0] != "n1" {
		t.Errorf("rated job = %+v", j)
	}
	if j.Salary.Min != 5000 || j.Salary.Currency != "EUR" {
		t.Errorf("empty salary should take r's: %+v", j.Salary)
	}

	id2, _ := mustIngest(t, s, p("a", "2", "Dev", "B", "Rome"), true, t0)
	if _, err := s.db.Exec(`UPDATE jobs SET stale=1, attempts=2 WHERE id=?`, id2); err != nil {
		t.Fatal(err)
	}
	sk := rating.Result{Skip: true, SkipReasons: []rating.SkipReason{{Kind: "location", Text: "onsite"}}}
	if err := s.SaveRating(ctx, id2, sk, t0); err != nil {
		t.Fatal(err)
	}
	j2 := getJob(t, s, id2)
	if j2.State != StateSkipped || len(j2.SkipReasons) != 1 || j2.SkipReasons[0].Text != "onsite" || j2.Attempts != 0 {
		t.Errorf("skipped job = %+v", j2)
	}
	if isStale(t, s, id2) {
		t.Error("stale not cleared")
	}

	po := p("a", "3", "Dev", "C", "Rome")
	po.Salary = job.Salary{Min: 90000, Currency: "USD", Period: "year"}
	id3, _ := mustIngest(t, s, po, true, t0)
	if err := s.SaveRating(ctx, id3, r, t0); err != nil {
		t.Fatal(err)
	}
	if j3 := getJob(t, s, id3); j3.Salary.Min != 90000 || j3.Salary.Currency != "USD" || j3.Salary.Period != "year" {
		t.Errorf("source salary overwritten: %+v", j3.Salary)
	}

	ft := job.Posting{Source: "tg", SourceJobID: "9", URL: "https://t/9", Description: "raw", FreeText: true}
	id4, _ := mustIngest(t, s, ft, true, t0)
	if err := s.SaveRating(ctx, id4, rating.Result{Title: "Go Dev", Company: "Zed", Location: "Berlin"}, t0); err != nil {
		t.Fatal(err)
	}
	if j4 := getJob(t, s, id4); j4.Title != "Go Dev" || j4.Company != "Zed" || j4.Location != "Berlin" {
		t.Errorf("free text job = %+v", j4)
	}
	if err := s.SaveRating(ctx, id, rating.Result{Title: "Other"}, t0); err != nil {
		t.Fatal(err)
	}
	if got := getJob(t, s, id); got.Title != "Go Dev" || got.Company != "Acme" {
		t.Errorf("non-free-text overwritten: %+v", got)
	}
	if err := s.SaveRating(ctx, 9999, r, t0); err == nil {
		t.Error("missing job: want error")
	}
}

func TestRatingFailures(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	id, _ := mustIngest(t, s, p("a", "1", "Go Dev", "Acme", "Remote"), true, t0)
	for i := 0; i < 3; i++ {
		if got := getJob(t, s, id).State; got != StatePending {
			t.Fatalf("before failure %d state = %s", i, got)
		}
		if err := s.RecordRatingFailure(ctx, id); err != nil {
			t.Fatal(err)
		}
	}
	j := getJob(t, s, id)
	if j.State != StateFailed || j.Attempts != 3 {
		t.Fatalf("job = %s/%d", j.State, j.Attempts)
	}
	if got := queueIDs(t, s, 10); len(got) != 0 {
		t.Errorf("failed in queue: %v", got)
	}
	n, err := s.MarkStale(ctx, t0.Add(-time.Hour), false)
	if err != nil || n != 1 {
		t.Fatalf("MarkStale = %d, %v", n, err)
	}
	if j := getJob(t, s, id); j.State != StatePending || j.Attempts != 0 {
		t.Errorf("after MarkStale = %s/%d", j.State, j.Attempts)
	}
	if err := s.RecordRatingFailure(ctx, 9999); err == nil {
		t.Error("missing job: want error")
	}
}

func TestMarkStaleScope(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	mk := func(id string, seen time.Time, state, status string) int64 {
		n, _ := mustIngest(t, s, p("a", id, "Dev "+id, "Co"+id, "R"), true, seen)
		if _, err := s.db.Exec(`UPDATE jobs SET state=?, status=? WHERE id=?`, state, status, n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	rated := mk("1", t0.Add(time.Hour), StateRated, StatusNew)
	skipped := mk("2", t0.Add(time.Hour), StateSkipped, StatusViewed)
	applied := mk("3", t0.Add(time.Hour), StateRated, StatusApplied)
	old := mk("4", t0.Add(-time.Hour), StateRated, StatusNew)
	pending := mk("5", t0.Add(time.Hour), StatePending, StatusNew)
	filtered := mk("6", t0.Add(time.Hour), StateFiltered, StatusNew)

	n, err := s.MarkStale(ctx, t0, false)
	if err != nil || n != 2 {
		t.Fatalf("MarkStale = %d, %v", n, err)
	}
	if !isStale(t, s, rated) || !isStale(t, s, skipped) || isStale(t, s, applied) || isStale(t, s, old) ||
		isStale(t, s, pending) || isStale(t, s, filtered) {
		t.Error("wrong scope for all=false")
	}
	n, err = s.MarkStale(ctx, t0, true)
	if err != nil || n != 2 { // applied + old are newly marked; rated/skipped already stale
		t.Fatalf("MarkStale all = %d, %v", n, err)
	}
	if !isStale(t, s, applied) || !isStale(t, s, old) || isStale(t, s, pending) || isStale(t, s, filtered) {
		t.Error("wrong scope for all=true")
	}
}

func TestRatingCallsSince(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	for _, d := range []time.Duration{0, time.Hour, 25 * time.Hour} {
		if err := s.RecordRatingCall(ctx, t0.Add(d)); err != nil {
			t.Fatal(err)
		}
	}
	n, err := s.RatingCallsSince(ctx, t0.Add(25*time.Hour-24*time.Hour))
	if err != nil || n != 2 {
		t.Errorf("n = %d, %v", n, err)
	}
}
