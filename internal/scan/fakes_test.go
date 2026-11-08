package scan

import (
	"context"
	"io"
	"log/slog"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"JobParser/internal/config"
	"JobParser/internal/filter"
	"JobParser/internal/job"
	"JobParser/internal/rating"
	"JobParser/internal/sources"
	"JobParser/internal/store"
)

var t0 = time.Date(2026, 11, 6, 12, 0, 0, 0, time.UTC)

// fakeSource is a board returning fixed postings (or err); it counts calls.
type fakeSource struct {
	name     string
	postings []job.Posting
	err      error
	gauge    *gauge // optional: tracks concurrent fetches

	mu    sync.Mutex
	calls int
	since []time.Time
}

func (f *fakeSource) Name() string { return f.name }

func (f *fakeSource) Fetch(_ context.Context, since time.Time) ([]job.Posting, error) {
	if f.gauge != nil {
		f.gauge.enter()
		time.Sleep(20 * time.Millisecond)
		f.gauge.leave()
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	f.since = append(f.since, since)
	return f.postings, f.err
}

func (f *fakeSource) Calls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

// fakeCompanySource serves postings (or an error) per slug and counts calls per slug.
type fakeCompanySource struct {
	ats     string
	results map[string][]job.Posting
	errs    map[string]error

	mu    sync.Mutex
	calls map[string]int
}

func (f *fakeCompanySource) ATS() string { return f.ats }

func (f *fakeCompanySource) FetchCompany(_ context.Context, slug string) ([]job.Posting, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.calls == nil {
		f.calls = map[string]int{}
	}
	f.calls[slug]++
	return f.results[slug], f.errs[slug]
}

func (f *fakeCompanySource) Calls(slug string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls[slug]
}

// fakeDetailer records the ids it details and fills Description, or fails with err.
type fakeDetailer struct {
	err      error
	location string // set on detailed postings when not empty

	mu  sync.Mutex
	ids []string
}

func (f *fakeDetailer) Detail(_ context.Context, p job.Posting) (job.Posting, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.ids = append(f.ids, p.SourceJobID)
	if f.err != nil {
		return job.Posting{}, f.err
	}
	p.Description = "detailed description"
	if f.location != "" {
		p.Location = f.location
	}
	return p, nil
}

func (f *fakeDetailer) IDs() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.ids)
}

// detailSource is a board that also implements sources.Detailer.
type detailSource struct {
	*fakeSource
	*fakeDetailer
}

// detailCompanySource is a careers-page system that also implements sources.Detailer.
type detailCompanySource struct {
	*fakeCompanySource
	*fakeDetailer
}

// fakeRater returns err (all calls), errs[title], results[title] or a default result.
type fakeRater struct {
	err     error
	errs    map[string]error
	results map[string]rating.Result

	mu     sync.Mutex
	inputs []rating.Input
}

func (f *fakeRater) Rate(_ context.Context, in rating.Input) (rating.Result, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.inputs = append(f.inputs, in)
	if f.err != nil {
		return rating.Result{}, f.err
	}
	if err := f.errs[in.Job.Title]; err != nil {
		return rating.Result{}, err
	}
	if r, ok := f.results[in.Job.Title]; ok {
		return r, nil
	}
	return rating.Result{Tech: rating.Part{Score: 80, Reason: "Go"}}, nil
}

func (f *fakeRater) Titles() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for _, in := range f.inputs {
		out = append(out, in.Job.Title)
	}
	return out
}

// gauge tracks the current and peak number of concurrent fetches.
type gauge struct {
	mu        sync.Mutex
	cur, peak int
}

func (g *gauge) enter() { g.mu.Lock(); g.cur++; g.peak = max(g.peak, g.cur); g.mu.Unlock() }
func (g *gauge) leave() { g.mu.Lock(); g.cur--; g.mu.Unlock() }

func newStore(t *testing.T) *store.Store {
	t.Helper()
	s, err := store.Open(filepath.Join(t.TempDir(), "jobs.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func posting(source, id, title string) job.Posting {
	return job.Posting{Source: source, SourceJobID: id, URL: "https://example.com/" + source + "/" + id,
		Title: title, Company: "Acme", Description: "original"}
}

func newDeps(s *store.Store, r rating.Rater, boards ...sources.Source) Deps {
	def := config.Default()
	d := Deps{
		Store: s, Filter: filter.NewTitle(def.Filter.Include, def.Filter.Exclude), Rater: r,
		Profile: "# Profile", Prefs: rating.Prefs{HomeCountry: "Germany", Role: "backend"},
		Discovery: def.Discovery, MaxPerRun: 30, MaxPerDay: 300,
		Now: func() time.Time { return t0 }, Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	for _, b := range boards {
		d.Boards = append(d.Boards, Board{Source: b, Interval: time.Hour})
	}
	return d
}

func run(t *testing.T, d Deps) Summary {
	t.Helper()
	sum, err := Run(context.Background(), d)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	return sum
}

func sourceRun(t *testing.T, s *store.Store, name string) store.SourceRun {
	t.Helper()
	runs, err := s.SourceRuns(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range runs {
		if r.Source == name {
			return r
		}
	}
	t.Fatalf("no source run for %q", name)
	return store.SourceRun{}
}

// jobs returns every listed job (skipped included) by title.
func jobs(t *testing.T, s *store.Store) map[string]store.JobRow {
	t.Helper()
	rows, err := s.ListJobs(context.Background(), store.ListFilter{ShowSkipped: true})
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]store.JobRow{}
	for _, r := range rows {
		out[r.Title] = r
	}
	return out
}

func companies(t *testing.T, s *store.Store) map[string]store.Company {
	t.Helper()
	cs, err := s.ListCompanies(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]store.Company{}
	for _, c := range cs {
		out[c.ATS+"/"+c.Slug] = c
	}
	return out
}
