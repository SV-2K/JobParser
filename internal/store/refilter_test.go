package store

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"
)

func TestUnratedListsPendingAndFailedOnly(t *testing.T) {
	s := newStore(t)
	now := time.Date(2026, 11, 8, 12, 0, 0, 0, time.UTC)
	pending, _ := mustIngest(t, s, p("hn", "1", "Acme | Kyiv | Go", "", ""), true, now)
	failed, _ := mustIngest(t, s, p("remoteok", "2", "Data Engineer", "Acme", "Berlin"), true, now)
	rated, _ := mustIngest(t, s, p("remoteok", "3", "Go Engineer", "Acme", "Remote"), true, now)
	mustIngest(t, s, p("remoteok", "4", "Sales Lead", "Acme", "Remote"), false, now) // filtered
	setState(t, s, failed, StateFailed, false)
	setState(t, s, rated, StateRated, false)
	if _, err := s.db.Exec(`UPDATE jobs SET free_text=1 WHERE id=?`, pending); err != nil {
		t.Fatal(err)
	}

	got, err := s.Unrated(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := []UnratedJob{
		{ID: pending, Title: "Acme | Kyiv | Go", FreeText: true},
		{ID: failed, Title: "Data Engineer", Location: "Berlin"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("Unrated = %+v, want %+v", got, want)
	}
}

func TestMarkFilteredChangesOnlyUnratedJobs(t *testing.T) {
	s := newStore(t)
	now := time.Date(2026, 11, 8, 12, 0, 0, 0, time.UTC)
	pending, _ := mustIngest(t, s, p("remoteok", "1", "Data Engineer", "Acme", "Berlin"), true, now)
	failed, _ := mustIngest(t, s, p("remoteok", "2", "Solutions Architect", "Acme", "Remote"), true, now)
	rated, _ := mustIngest(t, s, p("remoteok", "3", "DevOps Engineer", "Acme", "Remote"), true, now)
	setState(t, s, failed, StateFailed, false)
	setState(t, s, rated, StateRated, false)

	n, err := s.MarkFiltered(context.Background(), []int64{pending, failed, rated})
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Errorf("changed = %d, want 2 (a rated job keeps its rating)", n)
	}
	for id, want := range map[int64]string{pending: StateFiltered, failed: StateFiltered, rated: StateRated} {
		if got := getJob(t, s, id).State; got != want {
			t.Errorf("job %d state = %q, want %q", id, got, want)
		}
	}
	if n, err := s.MarkFiltered(context.Background(), nil); err != nil || n != 0 {
		t.Errorf("empty list: n = %d, err = %v", n, err)
	}
}

// More ids than one UPDATE takes are marked in batches.
func TestMarkFilteredAcrossBatches(t *testing.T) {
	s := newStore(t)
	now := time.Date(2026, 11, 8, 12, 0, 0, 0, time.UTC)
	var ids []int64
	for i := range markFilteredBatch + 1 {
		id, _ := mustIngest(t, s, p("remoteok", fmt.Sprint(i), fmt.Sprintf("Data Engineer %d", i), "Acme", fmt.Sprint(i)), true, now)
		ids = append(ids, id)
	}
	n, err := s.MarkFiltered(context.Background(), ids)
	if err != nil || n != len(ids) {
		t.Fatalf("changed = %d, err = %v; want %d", n, err, len(ids))
	}
	if left, err := s.Unrated(context.Background()); err != nil || len(left) != 0 {
		t.Errorf("unrated left = %d, err = %v", len(left), err)
	}
}
