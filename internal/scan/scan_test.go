package scan

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"JobParser/internal/job"
	"JobParser/internal/rating"
	"JobParser/internal/sources"
	"JobParser/internal/store"
)

func TestRunIngestsFiltersAndRates(t *testing.T) {
	s := newStore(t)
	r := &fakeRater{}
	b := &fakeSource{name: "remoteok", postings: []job.Posting{
		posting("remoteok", "1", "Senior Go Engineer"), posting("remoteok", "2", "Sales Manager")}}
	sum := run(t, newDeps(s, r, b))
	if want := (Summary{Fetched: 2, New: 2, Filtered: 1, Rated: 1}); sum != want {
		t.Errorf("summary = %+v, want %+v", sum, want)
	}
	js := jobs(t, s)
	if j, ok := js["Senior Go Engineer"]; len(js) != 1 || !ok || j.State != store.StateRated || j.Tech.Score != 80 {
		t.Errorf("listed jobs = %+v", js)
	}
	if in := r.inputs[0]; len(r.inputs) != 1 || in.Profile != "# Profile" || in.Prefs.Role != "backend" || in.Job.Title != "Senior Go Engineer" {
		t.Errorf("rater inputs = %+v", r.inputs)
	}
	if run := sourceRun(t, s, "remoteok"); !run.LastOKAt.Equal(t0) || run.LastCount != 2 || run.LastError != "" {
		t.Errorf("remoteok run = %+v", run)
	}
	if run := sourceRun(t, s, ClaudeSource); !run.LastOKAt.Equal(t0) || run.LastCount != 1 || run.LastError != "" {
		t.Errorf("claude run = %+v", run)
	}
}

func TestRunSourceFailureIsolated(t *testing.T) {
	s := newStore(t)
	a := &fakeSource{name: "remotive", err: fmt.Errorf("decode: invalid character '<'")}
	bad := posting("jobicy", "0", "Go Engineer Broken")
	bad.URL = "" // rejected by Ingest; must not abort the source
	b := &fakeSource{name: "jobicy", postings: []job.Posting{bad, posting("jobicy", "1", "Go Engineer")}}
	sum := run(t, newDeps(s, &fakeRater{}, a, b))
	if sum.Fetched != 2 || sum.New != 1 {
		t.Errorf("summary = %+v", sum)
	}
	if j, ok := jobs(t, s)["Go Engineer"]; !ok || j.Sources[0].Source != "jobicy" {
		t.Errorf("jobicy job not stored: %+v", jobs(t, s))
	}
	ra := sourceRun(t, s, "remotive")
	if !strings.Contains(ra.LastError, "invalid character") || !ra.LastErrorAt.Equal(t0) || !ra.LastOKAt.IsZero() || ra.LastCount != 0 {
		t.Errorf("remotive run = %+v", ra)
	}
	if rb := sourceRun(t, s, "jobicy"); rb.LastError != "" || !rb.LastOKAt.Equal(t0) || rb.LastCount != 2 {
		t.Errorf("jobicy run = %+v", rb)
	}
}

func TestRunRespectsIntervals(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	// Last OK run 90m ago, last (failed) run 30m ago: due counts from the last
	// run, while since is the last OK run.
	lastOK, last := t0.Add(-90*time.Minute), t0.Add(-30*time.Minute)
	if err := s.RecordSourceRun(ctx, "remoteok", lastOK, 5, nil); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordSourceRun(ctx, "remoteok", last, 0, errors.New("http 503")); err != nil {
		t.Fatal(err)
	}
	b := &fakeSource{name: "remoteok", postings: []job.Posting{posting("remoteok", "1", "Go Engineer")}}
	d := newDeps(s, &fakeRater{}, b)
	if sum := run(t, d); b.Calls() != 0 || sum.Fetched != 0 {
		t.Fatalf("30m after last run: calls = %d, summary %+v", b.Calls(), sum)
	}
	d.Now = func() time.Time { return last.Add(61 * time.Minute) }
	run(t, d)
	if b.Calls() != 1 || !b.since[0].Equal(lastOK) {
		t.Errorf("61m after last run: calls = %d, since = %v (want %v)", b.Calls(), b.since, lastOK)
	}
}

func TestRunBudget(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	for _, at := range []time.Time{t0.Add(-time.Hour), t0.Add(-2 * time.Hour), t0.Add(-25 * time.Hour)} {
		if err := s.RecordRatingCall(ctx, at); err != nil {
			t.Fatal(err)
		}
	}
	r := &fakeRater{}
	b := &fakeSource{name: "remoteok", postings: []job.Posting{posting("remoteok", "1", "Go Engineer A"),
		posting("remoteok", "2", "Go Engineer B"), posting("remoteok", "3", "Go Engineer C")}}
	d := newDeps(s, r, b)
	d.MaxPerRun, d.MaxPerDay = 2, 3
	if sum := run(t, d); sum.Rated != 1 || len(r.Titles()) != 1 {
		t.Errorf("summary = %+v, rater calls = %d", sum, len(r.Titles()))
	}
	states := map[string]int{}
	for _, j := range jobs(t, s) {
		states[j.State]++
	}
	if states[store.StateRated] != 1 || states[store.StatePending] != 2 {
		t.Errorf("states = %v", states)
	}
	// The daily budget is used up: no call, no queue, no claude run recorded.
	d.Now = func() time.Time { return t0.Add(time.Minute) }
	if sum := run(t, d); sum.Rated != 0 || len(r.Titles()) != 1 {
		t.Errorf("second run: summary = %+v, rater calls = %d", sum, len(r.Titles()))
	}
	if cr := sourceRun(t, s, ClaudeSource); !cr.LastRunAt.Equal(t0) {
		t.Errorf("claude run touched without budget: %+v", cr)
	}
}

func TestRunBackendErrorStops(t *testing.T) {
	s := newStore(t)
	r := &fakeRater{err: fmt.Errorf("%w: claude failed: exit status 1", rating.ErrBackend)}
	b := &fakeSource{name: "remoteok", postings: []job.Posting{
		posting("remoteok", "1", "Go Engineer A"), posting("remoteok", "2", "Go Engineer B")}}
	sum := run(t, newDeps(s, r, b))
	if sum.Rated != 0 || sum.RatingFailures != 0 || !strings.Contains(sum.RatingError, "claude failed") {
		t.Errorf("summary = %+v", sum)
	}
	if n := len(r.Titles()); n != 1 {
		t.Errorf("rater calls = %d, want 1 (stop after backend error)", n)
	}
	js := jobs(t, s)
	for title, j := range js {
		if j.State != store.StatePending || j.Attempts != 0 {
			t.Errorf("%s: state %s attempts %d, want pending/0", title, j.State, j.Attempts)
		}
	}
	if len(js) != 2 {
		t.Errorf("jobs = %d, want 2", len(js))
	}
	cr := sourceRun(t, s, ClaudeSource)
	if !strings.Contains(cr.LastError, "claude failed") || !cr.LastErrorAt.Equal(t0) || !cr.LastOKAt.IsZero() {
		t.Errorf("claude run = %+v", cr)
	}
}

func TestRunBadOutputCountsAttempt(t *testing.T) {
	s := newStore(t)
	bad, good, skip := posting("remoteok", "1", "Go Engineer Bad"), posting("remoteok", "2", "Go Engineer Good"),
		posting("remoteok", "3", "Backend Engineer")
	bad.PostedAt, good.PostedAt, skip.PostedAt = t0.Add(-time.Hour), t0.Add(-2*time.Hour), t0.Add(-3*time.Hour)
	r := &fakeRater{
		errs:    map[string]error{bad.Title: fmt.Errorf("%w: decode structured_output", rating.ErrBadOutput)},
		results: map[string]rating.Result{skip.Title: {Skip: true, SkipReasons: []rating.SkipReason{{Kind: "location", Text: "US only"}}}},
	}
	b := &fakeSource{name: "remoteok", postings: []job.Posting{bad, good, skip}}
	sum := run(t, newDeps(s, r, b))
	if sum.Rated != 1 || sum.Skipped != 1 || sum.RatingFailures != 1 || sum.RatingError != "" {
		t.Errorf("summary = %+v", sum)
	}
	if got, want := r.Titles(), []string{bad.Title, good.Title, skip.Title}; !slices.Equal(got, want) {
		t.Errorf("rated order = %v, want %v", got, want)
	}
	js := jobs(t, s)
	if j := js[bad.Title]; j.State != store.StatePending || j.Attempts != 1 {
		t.Errorf("bad: state %s attempts %d, want pending/1", j.State, j.Attempts)
	}
	if js[good.Title].State != store.StateRated || js[skip.Title].State != store.StateSkipped {
		t.Errorf("good %s, skip %s", js[good.Title].State, js[skip.Title].State)
	}
	if cr := sourceRun(t, s, ClaudeSource); cr.LastError != "" || !cr.LastOKAt.Equal(t0) || cr.LastCount != 3 {
		t.Errorf("claude run = %+v", cr)
	}
}

func TestRunDetailerOnlyForNewPassing(t *testing.T) {
	s := newStore(t)
	known := posting("nofluffjobs", "1", "Go Engineer Known")
	if _, _, err := s.Ingest(context.Background(), known, true, t0.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	det := &fakeDetailer{}
	board := detailSource{&fakeSource{name: "nofluffjobs", postings: []job.Posting{
		known, posting("nofluffjobs", "2", "Go Developer"), posting("nofluffjobs", "3", "Sales Lead")}}, det}
	compDet := &fakeDetailer{err: errors.New("workday detail: http 404")}
	comp := detailCompanySource{&fakeCompanySource{ats: "workday", results: map[string][]job.Posting{
		"acme/site": {posting("workday", "acme/site/1", "Backend Engineer")}}}, compDet}
	d := newDeps(s, &fakeRater{}, board)
	d.ATS = map[string]ATS{"workday": {Source: comp, Interval: time.Hour}}
	d.CompanySeeds = map[string][]string{"workday": {"acme/site"}}
	run(t, d)
	if ids := det.IDs(); !slices.Equal(ids, []string{"2"}) {
		t.Errorf("board detailer ids = %v, want [2]", ids)
	}
	if ids := compDet.IDs(); !slices.Equal(ids, []string{"acme/site/1"}) {
		t.Errorf("company detailer ids = %v, want [acme/site/1]", ids)
	}
	js := jobs(t, s)
	if got := js["Go Developer"].Description; got != "detailed description" {
		t.Errorf("detailed description = %q", got)
	}
	if j, ok := js["Backend Engineer"]; !ok || j.Description != "original" {
		t.Errorf("posting with failed detail = %+v %v, want kept with original description", j, ok)
	}
}

func TestRunDiscoversCompanies(t *testing.T) {
	for _, enabled := range []bool{true, false} {
		s := newStore(t)
		gh := posting("remoteok", "1", "Go Engineer")
		gh.ApplyURL = "https://boards.greenhouse.io/brightcart/jobs/1"
		lv := posting("remoteok", "2", "Sales Manager")
		lv.ApplyURL = "https://jobs.lever.co/salesco/abc"
		ash := posting("remoteok", "3", "Backend Engineer")
		ash.Description = "Apply at https://jobs.ashbyhq.com/ramp/123"
		d := newDeps(s, &fakeRater{}, &fakeSource{name: "remoteok", postings: []job.Posting{gh, lv, ash}})
		d.ATS = map[string]ATS{
			"greenhouse": {Source: &fakeCompanySource{ats: "greenhouse"}, Interval: time.Hour},
			"lever":      {Source: &fakeCompanySource{ats: "lever"}, Interval: time.Hour},
		}
		d.Discovery.Enabled = enabled
		run(t, d)
		cs := companies(t, s)
		if !enabled {
			if len(cs) != 0 {
				t.Errorf("discovery disabled: companies = %v", cs)
			}
			continue
		}
		if c, ok := cs["greenhouse/brightcart"]; len(cs) != 1 || !ok || c.Origin != store.OriginDiscovered || !c.AddedAt.Equal(t0) {
			t.Errorf("companies = %+v, want only discovered greenhouse/brightcart", cs)
		}
	}
}

func TestRunPollsCompanies(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	if _, err := s.AddDiscovered(ctx, "lever", "finch", t0.Add(-24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordCompanyPoll(ctx, "lever", "finch", t0.Add(-2*time.Hour), false, nil); err != nil {
		t.Fatal(err)
	}
	if err := s.IgnoreCompany(ctx, "greenhouse", "ignoredco"); err != nil {
		t.Fatal(err)
	}
	gh := &fakeCompanySource{ats: "greenhouse",
		results: map[string][]job.Posting{
			"gitlab":    {posting("greenhouse", "gitlab/1", "Senior Go Engineer")},
			"salesco":   {posting("greenhouse", "salesco/1", "Sales Manager")},
			"ignoredco": {posting("greenhouse", "ignoredco/1", "Go Engineer")},
		},
		errs: map[string]error{"broken": errors.New("greenhouse broken: http 500")}}
	lv := &fakeCompanySource{ats: "lever", results: map[string][]job.Posting{"finch": {posting("lever", "finch/1", "Go Engineer")}}}
	d := newDeps(s, &fakeRater{})
	d.ATS = map[string]ATS{"greenhouse": {Source: gh, Interval: time.Hour}, "lever": {Source: lv, Interval: time.Hour}}
	d.CompanySeeds = map[string][]string{"greenhouse": {"gitlab", "salesco", "broken"}}
	sum := run(t, d)
	for slug, want := range map[string]int{"gitlab": 1, "salesco": 1, "broken": 1, "ignoredco": 0} {
		if got := gh.Calls(slug); got != want {
			t.Errorf("greenhouse/%s calls = %d, want %d", slug, got, want)
		}
	}
	if got := lv.Calls("finch"); got != 0 {
		t.Errorf("lever/finch (polled 2h ago) calls = %d, want 0", got)
	}
	if sum.New != 2 || sum.Filtered != 1 {
		t.Errorf("summary = %+v", sum)
	}
	cs := companies(t, s)
	if c := cs["greenhouse/gitlab"]; !c.LastPolledAt.Equal(t0) || !c.LastRelevantAt.Equal(t0) || c.LastError != "" {
		t.Errorf("gitlab = %+v", c)
	}
	if c := cs["greenhouse/salesco"]; !c.LastPolledAt.Equal(t0) || !c.LastRelevantAt.IsZero() {
		t.Errorf("salesco (filtered only) = %+v", c)
	}
	if c := cs["greenhouse/broken"]; !strings.Contains(c.LastError, "http 500") || !c.LastErrorAt.Equal(t0) {
		t.Errorf("broken = %+v", c)
	}
	if c := cs["lever/finch"]; !c.LastPolledAt.Equal(t0.Add(-2 * time.Hour)) {
		t.Errorf("finch = %+v", c)
	}
}

func TestRunMissingProfile(t *testing.T) {
	s := newStore(t)
	r := &fakeRater{}
	b := &fakeSource{name: "remoteok", postings: []job.Posting{posting("remoteok", "1", "Go Engineer")}}
	d := newDeps(s, r, b)
	d.Profile = ""
	sum := run(t, d)
	if b.Calls() != 1 || sum.New != 1 || sum.Rated != 0 || len(r.Titles()) != 0 {
		t.Errorf("calls = %d, summary = %+v, rater calls = %d", b.Calls(), sum, len(r.Titles()))
	}
	if cr := sourceRun(t, s, ClaudeSource); !strings.Contains(cr.LastError, "jobparser profile") {
		t.Errorf("claude run = %+v", cr)
	}
}

func TestRunFetchConcurrencyLimit(t *testing.T) {
	s := newStore(t)
	g := &gauge{}
	var boards []sources.Source
	var fakes []*fakeSource
	for i := range 10 {
		f := &fakeSource{name: fmt.Sprintf("board%d", i), gauge: g}
		boards, fakes = append(boards, f), append(fakes, f)
	}
	run(t, newDeps(s, &fakeRater{}, boards...))
	for _, f := range fakes {
		if f.Calls() != 1 {
			t.Errorf("%s calls = %d", f.name, f.Calls())
		}
	}
	if g.peak > 4 || g.peak < 2 {
		t.Errorf("peak concurrent fetches = %d, want 2..4", g.peak)
	}
}

func TestLock(t *testing.T) {
	path := filepath.Join(t.TempDir(), "scan.lock")
	unlock, err := Lock(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Lock(path); !errors.Is(err, ErrLocked) {
		t.Fatalf("second Lock err = %v, want ErrLocked", err)
	}
	unlock()
	unlock2, err := Lock(path)
	if err != nil {
		t.Fatalf("Lock after unlock: %v", err)
	}
	unlock2()
}
