// Package scan runs one scan: it fetches the due sources, ingests their new
// postings, discovers companies, records run status and rates queued jobs
// within the rating budget.
package scan

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"JobParser/internal/config"
	"JobParser/internal/filter"
	"JobParser/internal/job"
	"JobParser/internal/rating"
	"JobParser/internal/sources"
	"JobParser/internal/sources/ats"
	"JobParser/internal/store"
)

// ClaudeSource is the source_runs row for the rating backend.
const ClaudeSource = "claude"

// NetworkSource is the source_runs row for the pre-scan network wait.
const NetworkSource = "network"

// maxFetchers caps the number of sources fetched at the same time.
const maxFetchers = 4

var errProfileMissing = errors.New(`profile missing: run "jobparser profile"`)

// Board is a job board fetched as a whole once Interval has passed.
type Board struct {
	Source   sources.Source
	Interval time.Duration
}

// ATS is an enabled careers-page system; its config companies are polled every Interval.
type ATS struct {
	Source   sources.CompanySource
	Interval time.Duration
}

// Deps is everything one scan needs.
type Deps struct {
	Store        *store.Store
	Boards       []Board
	ATS          map[string]ATS // only enabled ATS
	CompanySeeds map[string][]string
	Discovery    config.Discovery
	Filter       *filter.Title
	Location     *filter.Location // nil passes every location
	Rater        rating.Rater
	Profile      string
	Prefs        rating.Prefs
	MaxPerRun    int
	MaxPerDay    int
	Now          func() time.Time // nil means time.Now
	Log          *slog.Logger     // nil means slog.Default()
	// WaitNetwork blocks until the network is usable, or returns why it is not.
	// It runs before anything else; nil means the network is assumed up.
	WaitNetwork func(context.Context) error
}

// Summary counts what one scan did.
type Summary struct {
	Fetched        int    // postings received from sources
	New            int    // jobs inserted, filtered ones included
	Merged         int    // postings attached to an existing job
	Filtered       int    // inserted jobs that failed the title or location filter
	Refiltered     int    // stored unrated jobs hidden because the filters now reject them
	Rated          int    // jobs rated
	Skipped        int    // jobs rated as skip
	RatingFailures int    // per-job rating failures (one attempt counted each)
	RatingError    string // why rating stopped early, if it did
	NetworkDown    bool   // the network never came up; nothing was fetched or rated
}

// fetchTask is one fetch: a whole board, or one company on an ATS.
type fetchTask struct {
	board   sources.Source // nil for a company
	since   time.Time      // the board's last OK run
	company store.Company
	ats     sources.CompanySource
}

func (t fetchTask) String() string {
	if t.board != nil {
		return t.board.Name()
	}
	return t.company.ATS + "/" + t.company.Slug
}

func (t fetchTask) fetch(ctx context.Context) ([]job.Posting, error) {
	if t.board != nil {
		return t.board.Fetch(ctx, t.since)
	}
	return t.ats.FetchCompany(ctx, t.company.Slug)
}

// detailer returns the task's source as a Detailer, if it is one.
func (t fetchTask) detailer() (sources.Detailer, bool) {
	var src any = t.ats
	if t.board != nil {
		src = t.board
	}
	det, ok := src.(sources.Detailer)
	return det, ok
}

type fetchResult struct {
	task     fetchTask
	postings []job.Posting
	err      error
}

// Run performs one scan. A failing source is recorded with its error and never
// stops the others; a failing posting is logged and never stops its source.
// If d.WaitNetwork reports the network down, Run records only that as the
// NetworkSource run and does nothing else, so every source stays due for the
// next scan, and sets Summary.NetworkDown. Run returns an error only when the store fails or ctx is
// cancelled; the summary then covers the work done so far.
func Run(ctx context.Context, d Deps) (Summary, error) {
	r := &runner{d: d, log: d.Log}
	if d.Now != nil {
		r.now = d.Now()
	} else {
		r.now = time.Now()
	}
	if r.log == nil {
		r.log = slog.Default()
	}
	err := r.run(ctx)
	return r.sum, err
}

type runner struct {
	d   Deps
	now time.Time
	log *slog.Logger
	sum Summary
}

func (r *runner) run(ctx context.Context) error {
	up, err := r.waitNetwork(ctx)
	if err != nil {
		return fmt.Errorf("scan: %w", err)
	}
	if !up {
		return nil
	}
	if err := r.d.Store.SyncConfigCompanies(ctx, r.d.CompanySeeds, r.now); err != nil {
		return fmt.Errorf("scan: %w", err)
	}
	tasks, err := r.dueTasks(ctx)
	if err != nil {
		return fmt.Errorf("scan: %w", err)
	}
	fetchCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	// All store writes happen here, in this goroutine.
	for res := range fetchAll(fetchCtx, tasks) {
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("scan: %w", err)
		}
		if err := r.ingestResult(ctx, res); err != nil {
			return fmt.Errorf("scan: %w", err)
		}
	}
	if err := r.refilter(ctx); err != nil {
		return fmt.Errorf("scan: refilter: %w", err)
	}
	if err := r.rate(ctx); err != nil {
		return fmt.Errorf("scan: rate: %w", err)
	}
	return nil
}

// waitNetwork runs d.WaitNetwork, records its outcome as the NetworkSource run
// (so the page footer shows an outage), and reports whether the scan goes on.
func (r *runner) waitNetwork(ctx context.Context) (bool, error) {
	if r.d.WaitNetwork == nil {
		return true, nil
	}
	waitErr := r.d.WaitNetwork(ctx)
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if err := r.d.Store.RecordSourceRun(ctx, NetworkSource, r.now, 0, waitErr); err != nil {
		return false, err
	}
	if waitErr != nil {
		r.log.Warn("scan: network not ready; skipping this scan", "err", waitErr)
		r.sum.NetworkDown = true
		return false, nil
	}
	return true, nil
}

// dueTasks lists the boards and the non-ignored companies on enabled ATS whose
// interval has passed.
func (r *runner) dueTasks(ctx context.Context) ([]fetchTask, error) {
	runs, err := r.d.Store.SourceRuns(ctx)
	if err != nil {
		return nil, err
	}
	byName := make(map[string]store.SourceRun, len(runs))
	for _, run := range runs {
		byName[run.Source] = run
	}
	var tasks []fetchTask
	for _, b := range r.d.Boards {
		run := byName[b.Source.Name()]
		if due(run.LastRunAt, b.Interval, r.now) {
			tasks = append(tasks, fetchTask{board: b.Source, since: run.LastOKAt})
		}
	}
	companies, err := r.d.Store.ListCompanies(ctx)
	if err != nil {
		return nil, err
	}
	for _, c := range companies {
		a, ok := r.d.ATS[c.ATS]
		if !ok || c.Ignored {
			continue
		}
		if due(c.LastPolledAt, companyInterval(c, a.Interval, r.d.Discovery, r.now), r.now) {
			tasks = append(tasks, fetchTask{company: c, ats: a.Source})
		}
	}
	return tasks, nil
}

// fetchAll fetches tasks with at most maxFetchers goroutines. The returned
// channel has room for every result, so a reader that stops early never blocks
// the fetchers; it is closed once every fetch has finished.
func fetchAll(ctx context.Context, tasks []fetchTask) <-chan fetchResult {
	queue := make(chan fetchTask, len(tasks))
	for _, t := range tasks {
		queue <- t
	}
	close(queue)
	results := make(chan fetchResult, len(tasks))
	var wg sync.WaitGroup
	for range min(maxFetchers, len(tasks)) {
		wg.Go(func() {
			for t := range queue {
				if err := ctx.Err(); err != nil {
					results <- fetchResult{task: t, err: err}
					continue
				}
				postings, err := t.fetch(ctx)
				results <- fetchResult{task: t, postings: postings, err: err}
			}
		})
	}
	go func() {
		wg.Wait()
		close(results)
	}()
	return results
}

// ingestResult ingests one fetch's postings and records the source's run.
// A fetch error is recorded as the source's error with count 0.
func (r *runner) ingestResult(ctx context.Context, res fetchResult) error {
	t := res.task
	if res.err != nil {
		r.log.Warn("scan: fetch failed", "source", t.String(), "err", res.err)
		return r.record(ctx, t, 0, false, res.err)
	}
	r.log.Debug("scan: fetched", "source", t.String(), "postings", len(res.postings))
	r.sum.Fetched += len(res.postings)
	relevant := false
	for _, p := range res.postings {
		if r.ingest(ctx, t, p) {
			relevant = true
		}
	}
	return r.record(ctx, t, len(res.postings), relevant, nil)
}

func (r *runner) record(ctx context.Context, t fetchTask, count int, relevant bool, fetchErr error) error {
	if t.board != nil {
		return r.d.Store.RecordSourceRun(ctx, t.board.Name(), r.now, count, fetchErr)
	}
	return r.d.Store.RecordCompanyPoll(ctx, t.company.ATS, t.company.Slug, r.now, relevant, fetchErr)
}

// ingest stores one posting unless it is known: it applies the title and
// location filters, details a new passing posting, ingests it and discovers
// companies from a new passing job. Errors are logged and skip only this
// posting. It reports whether the posting was new, passed the filters and was
// stored.
func (r *runner) ingest(ctx context.Context, t fetchTask, p job.Posting) bool {
	log := r.log.With("source", t.String(), "id", p.SourceJobID)
	known, err := r.d.Store.Known(ctx, p.Source, p.SourceJobID)
	if err != nil {
		log.Error("scan: known check failed", "err", err)
		return false
	}
	if known {
		return false
	}
	passed := r.d.Filter.Pass(p.Title) && r.locationOK(p)
	if det, ok := t.detailer(); ok && passed {
		if detailed, err := det.Detail(ctx, p); err != nil {
			log.Warn("scan: detail failed, keeping posting", "err", err)
		} else {
			p = detailed
			passed = r.locationOK(p) // the detail may name the location
		}
	}
	_, outcome, err := r.d.Store.Ingest(ctx, p, passed, r.now)
	if err != nil {
		log.Warn("scan: ingest failed", "err", err)
		return false
	}
	switch outcome {
	case store.Inserted:
		r.sum.New++
		if !passed {
			r.sum.Filtered++
			return false
		}
		r.discover(ctx, p)
	case store.Merged:
		r.sum.Merged++
	default:
		return false
	}
	return passed
}

// locationOK reports whether p passes the location filter. Free-text sources
// (Hacker News, RSS feeds) have no location field and name the place in the
// title, so the title is checked when the location is missing.
func (r *runner) locationOK(p job.Posting) bool {
	if !r.d.Location.Pass(p.Location) {
		return false
	}
	return (p.Location != "" && !p.FreeText) || r.d.Location.PassTitle(p.Title)
}

// discover adds the careers pages on enabled ATS linked from a new passing job
// as discovered companies.
func (r *runner) discover(ctx context.Context, p job.Posting) {
	if !r.d.Discovery.Enabled {
		return
	}
	for _, ref := range ats.Discover(p.URL + "\n" + p.ApplyURL + "\n" + p.Description) {
		if _, ok := r.d.ATS[ref.ATS]; !ok {
			continue
		}
		added, err := r.d.Store.AddDiscovered(ctx, ref.ATS, ref.Slug, r.now)
		if err != nil {
			r.log.Error("scan: add discovered company failed", "ats", ref.ATS, "slug", ref.Slug, "err", err)
			continue
		}
		if added {
			r.log.Info("scan: discovered company", "ats", ref.ATS, "slug", ref.Slug)
		}
	}
}

// rate rates queued jobs within min(MaxPerRun, MaxPerDay - calls in the last
// 24h). A backend error stops rating and leaves the jobs pending with attempts
// unchanged; any other rating error counts one failed attempt for that job.
func (r *runner) rate(ctx context.Context) error {
	st := r.d.Store
	if r.d.Profile == "" {
		r.sum.RatingError = errProfileMissing.Error()
		r.log.Warn("scan: rating skipped", "err", errProfileMissing)
		return st.RecordSourceRun(ctx, ClaudeSource, r.now, 0, errProfileMissing)
	}
	used, err := st.RatingCallsSince(ctx, r.now.Add(-24*time.Hour))
	if err != nil {
		return err
	}
	budget := min(r.d.MaxPerRun, r.d.MaxPerDay-used)
	if budget <= 0 {
		r.log.Info("scan: rating budget used up", "calls_last_24h", used)
		return nil
	}
	items, err := st.RatingQueue(ctx, budget)
	if err != nil {
		return err
	}
	calls := 0
	for _, it := range items {
		if err := st.RecordRatingCall(ctx, r.now); err != nil {
			return err
		}
		calls++
		res, err := r.d.Rater.Rate(ctx, rating.Input{Profile: r.d.Profile, Prefs: r.d.Prefs, Job: it.Posting})
		switch {
		case err == nil:
		case ctx.Err() != nil:
			return ctx.Err()
		case errors.Is(err, rating.ErrBackend):
			r.sum.RatingError = err.Error()
			r.log.Error("scan: rating backend failed, stopping rating", "err", err)
			return st.RecordSourceRun(ctx, ClaudeSource, r.now, r.sum.Rated+r.sum.Skipped, err)
		default:
			r.sum.RatingFailures++
			r.log.Warn("scan: rating failed", "job", it.ID, "err", err)
			if err := st.RecordRatingFailure(ctx, it.ID); err != nil {
				return err
			}
			continue
		}
		if err := st.SaveRating(ctx, it.ID, res, r.now); err != nil {
			return err
		}
		if res.Skip {
			r.sum.Skipped++
		} else {
			r.sum.Rated++
		}
	}
	if calls == 0 {
		return nil
	}
	return st.RecordSourceRun(ctx, ClaudeSource, r.now, calls, nil)
}
