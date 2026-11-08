package scan

import (
	"context"
	"slices"
	"testing"
	"time"

	"JobParser/internal/config"
	"JobParser/internal/filter"
	"JobParser/internal/job"
	"JobParser/internal/store"
)

// Jobs stored under older, looser filters are hidden before rating once the
// filters reject them; jobs that still pass are rated as usual.
func TestRunHidesPendingJobsTheFiltersNowReject(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	hn := posting("hackernews", "1", "Acme | Kyiv | Golang engineer")
	hn.FreeText = true
	for _, p := range []job.Posting{posting("remoteok", "2", "Senior Data Engineer"), posting("remoteok", "3", "Senior Go Engineer"), hn} {
		if _, _, err := s.Ingest(ctx, p, true, t0.Add(-time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	r := &fakeRater{}
	d := newDeps(s, r)
	def := config.Default()
	d.Filter = filter.NewTitle(def.Filter.Include, append(slices.Clone(def.Filter.Exclude), "data engineer"))
	d.Location = filter.NewLocation([]string{"Kyiv"})

	sum := run(t, d)
	if sum.Refiltered != 2 || sum.Rated != 1 {
		t.Errorf("summary = %+v, want 2 refiltered and 1 rated", sum)
	}
	if got := r.Titles(); !slices.Equal(got, []string{"Senior Go Engineer"}) {
		t.Errorf("rated = %v, want only the Go job", got)
	}
	if n, err := s.RatingCallsSince(ctx, t0.Add(-24*time.Hour)); err != nil || n != 1 {
		t.Errorf("rating calls = %d, err = %v; want 1 (hidden jobs cost no call)", n, err)
	}
	if js := jobs(t, s); len(js) != 1 || js["Senior Go Engineer"].State != store.StateRated {
		t.Errorf("listed = %v, want only the rated Go job", js)
	}
}
