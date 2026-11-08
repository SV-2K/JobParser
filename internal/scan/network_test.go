package scan

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"JobParser/internal/job"
	"JobParser/internal/store"
)

func TestRunSkipsWhenNetworkDown(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	// A queued job and a config company: a scan that still rated or synced
	// companies would touch them.
	if _, _, err := s.Ingest(ctx, posting("jobicy", "9", "Go Engineer"), true, t0.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	r := &fakeRater{}
	b := &fakeSource{name: "remoteok", postings: []job.Posting{posting("remoteok", "1", "Senior Go Engineer")}}
	d := newDeps(s, r, b)
	d.CompanySeeds = map[string][]string{"greenhouse": {"acme"}}
	d.WaitNetwork = func(context.Context) error {
		return errors.New("network not ready after 1m0s: dial tcp: lookup remoteok.com: no such host")
	}
	if sum := run(t, d); sum != (Summary{NetworkDown: true}) {
		t.Errorf("summary = %+v, want only NetworkDown", sum)
	}
	if b.Calls() != 0 || len(r.Titles()) != 0 {
		t.Errorf("fetch calls = %d, rated = %v; want none", b.Calls(), r.Titles())
	}
	if j := jobs(t, s)["Go Engineer"]; j.State != store.StatePending {
		t.Errorf("queued job state = %q, want still pending", j.State)
	}
	if n, err := s.RatingCallsSince(ctx, t0.Add(-24*time.Hour)); err != nil || n != 0 {
		t.Errorf("rating calls = %d, err = %v; want 0", n, err)
	}
	if cs := companies(t, s); len(cs) != 0 {
		t.Errorf("companies = %v, want none synced", cs)
	}
	// Only the network row is recorded: every source stays due, the rating
	// backend is not shown failing, and the page footer shows the outage.
	runs, err := s.SourceRuns(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 || runs[0].Source != NetworkSource || !strings.Contains(runs[0].LastError, "no such host") ||
		!runs[0].LastErrorAt.Equal(t0) {
		t.Errorf("source runs = %+v, want one failing %q row", runs, NetworkSource)
	}
}

func TestRunWaitsForNetworkBeforeFetching(t *testing.T) {
	s := newStore(t)
	b := &fakeSource{name: "remoteok", postings: []job.Posting{posting("remoteok", "1", "Senior Go Engineer")}}
	d := newDeps(s, &fakeRater{}, b)
	waited := false
	d.WaitNetwork = func(context.Context) error {
		if b.Calls() != 0 {
			t.Error("fetched before the network wait")
		}
		waited = true
		return nil
	}
	sum := run(t, d)
	if !waited || b.Calls() != 1 || sum.NetworkDown || sum.Fetched != 1 {
		t.Errorf("waited = %v, calls = %d, summary = %+v", waited, b.Calls(), sum)
	}
	if nr := sourceRun(t, s, NetworkSource); !nr.LastOKAt.Equal(t0) || nr.LastError != "" {
		t.Errorf("network run = %+v, want OK at t0", nr)
	}
}

func TestRunCancelledDuringNetworkWait(t *testing.T) {
	s := newStore(t)
	b := &fakeSource{name: "remoteok"}
	d := newDeps(s, &fakeRater{}, b)
	ctx, cancel := context.WithCancel(context.Background())
	d.WaitNetwork = func(ctx context.Context) error {
		cancel()
		return ctx.Err()
	}
	sum, err := Run(ctx, d)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Run err = %v, want context.Canceled", err)
	}
	if b.Calls() != 0 || sum.NetworkDown {
		t.Errorf("calls = %d, summary = %+v", b.Calls(), sum)
	}
}
