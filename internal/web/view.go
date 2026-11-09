package web

import (
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"JobParser/internal/config"
	"JobParser/internal/job"
	"JobParser/internal/rating"
	"JobParser/internal/sources"
	"JobParser/internal/store"
)

const dateLayout = "2006-01-02"

// query holds the parsed list filters of GET /.
type query struct {
	Q, Company           string
	PostedFrom, PostedTo string // raw YYYY-MM-DD values, echoed back into the form
	Statuses             []string
	MinScore             string
	Skipped              bool
	Sort, Dir            string // a sortColumns key; "asc" or "desc"
}

var validStatuses = []string{store.StatusNew, store.StatusViewed, store.StatusApplied, store.StatusHidden}

func parseQuery(r *http.Request) query {
	v := r.URL.Query()
	q := query{
		Q:        strings.TrimSpace(v.Get("q")),
		Company:  v.Get("company"),
		MinScore: strings.TrimSpace(v.Get("min_score")),
		Skipped:  v.Get("skipped") == "1",
		Sort:     v.Get("sort"),
		Dir:      v.Get("dir"),
	}
	if defaultDir(q.Sort) == "" {
		q.Sort, q.Dir = "score", ""
	}
	if q.Dir != "asc" && q.Dir != "desc" {
		q.Dir = defaultDir(q.Sort)
	}
	if _, err := time.ParseInLocation(dateLayout, v.Get("posted_from"), time.Local); err == nil {
		q.PostedFrom = v.Get("posted_from")
	}
	if _, err := time.ParseInLocation(dateLayout, v.Get("posted_to"), time.Local); err == nil {
		q.PostedTo = v.Get("posted_to")
	}
	for _, st := range v["status"] {
		if contains(validStatuses, st) && !contains(q.Statuses, st) {
			q.Statuses = append(q.Statuses, st)
		}
	}
	if len(q.Statuses) == 0 {
		q.Statuses = []string{store.StatusNew, store.StatusViewed}
	}
	if n, err := strconv.Atoi(q.MinScore); err != nil || n <= 0 {
		q.MinScore = ""
	}
	return q
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// filter converts the query into a store filter. posted_to is inclusive of its whole day.
func (q query) filter() store.ListFilter {
	f := store.ListFilter{Query: q.Q, Company: q.Company, Statuses: q.Statuses, ShowSkipped: q.Skipped}
	if t, err := time.ParseInLocation(dateLayout, q.PostedFrom, time.Local); err == nil {
		f.PostedFrom = t
	}
	if t, err := time.ParseInLocation(dateLayout, q.PostedTo, time.Local); err == nil {
		f.PostedTo = time.Date(t.Year(), t.Month(), t.Day()+1, 0, 0, 0, 0, time.Local).Add(-time.Second)
	}
	return f
}

// rowView is one job prepared for the template.
type rowView struct {
	ID          int64
	Title       string
	Company     string
	Location    string
	Salary      string
	Posted      string
	PostedGuess bool // posted date unknown: Posted reads "seen Nd ago"
	Score       string
	ScoreClass  string
	Rank        int // 0 rated, 1 pending/failed, 2 skipped
	ScoreNum    int
	Sort        time.Time // posted date, or first seen when unknown
	IsNew       bool
	StatusLabel string
	Applied     bool
	Asked       string
	Sources     []sourceLink
	Parts       []partView
	Notes       []string
	SkipReasons []string
	Skipped     bool
	Hidden      bool
	Unrated     string

	salary job.Salary // sort keys
	status string
}

type sourceLink struct{ Name, URL string }

type partView struct {
	Name   string
	Score  int
	Reason string
}

func buildRow(j store.JobRow, cfg *config.Config, now time.Time) rowView {
	rv := rowView{
		ID: j.ID, Title: j.Title, Company: j.Company, Location: j.Location,
		Salary: j.Salary.Display(), IsNew: j.Status == store.StatusNew,
		Applied: j.Status == store.StatusApplied, Skipped: j.State == store.StateSkipped, Hidden: j.Hidden,
		salary: j.Salary, status: j.Status,
	}
	rv.StatusLabel = strings.ToUpper(j.Status[:1]) + j.Status[1:]
	if rv.Applied {
		rv.StatusLabel = "Applied ✓"
		if j.RequestedAmount > 0 {
			rv.Asked = "Asked: " + job.Salary{Min: j.RequestedAmount, Currency: j.RequestedCurrency}.Display()
		}
	}
	rv.Sort = j.FirstSeenAt
	if j.PostedKnown {
		rv.Sort = j.PostedAt
		rv.Posted = ago(j.PostedAt, now)
	} else {
		rv.PostedGuess = true
		rv.Posted = "seen " + ago(j.FirstSeenAt, now)
	}
	for _, l := range j.Sources {
		rv.Sources = append(rv.Sources, sourceLink{Name: sources.DisplayName(l.Source), URL: l.URL})
	}
	switch j.State {
	case store.StateRated:
		rv.ScoreNum = rating.Overall(j.Tech.Score, j.Experience.Score, j.Domain.Score, j.EnglishC1,
			cfg.Rating.Weights, cfg.Rating.EnglishC1Penalty)
		rv.Score = strconv.Itoa(rv.ScoreNum)
		switch {
		case rv.ScoreNum >= 80:
			rv.ScoreClass = "s-hi"
		case rv.ScoreNum >= 60:
			rv.ScoreClass = "s-mid"
		default:
			rv.ScoreClass = "s-lo"
		}
		rv.Parts = []partView{
			{"Tech", j.Tech.Score, j.Tech.Reason},
			{"Experience", j.Experience.Score, j.Experience.Reason},
			{"Domain", j.Domain.Score, j.Domain.Reason},
		}
		rv.Notes = append(rv.Notes, j.Notes...)
		if j.EnglishC1 {
			rv.Notes = append(rv.Notes, rating.C1Note(cfg.Rating.EnglishC1Penalty))
		}
	case store.StateSkipped:
		rv.Rank, rv.Score, rv.ScoreClass = 2, "—", "s-lo"
		for _, s := range j.SkipReasons {
			rv.SkipReasons = append(rv.SkipReasons, s.Text)
		}
	case store.StateFailed:
		rv.Rank, rv.Score, rv.ScoreClass = 1, "Failed", "s-lo"
		rv.Unrated = "Rating failed after repeated attempts."
	default:
		rv.Rank, rv.Score, rv.ScoreClass = 1, "Pending", "s-lo"
		rv.Unrated = "Not rated yet."
	}
	return rv
}

// buildRows prepares, min-score filters and sorts rows. min_score hides rated jobs only.
func buildRows(jobs []store.JobRow, q query, cfg *config.Config, now time.Time) []rowView {
	minScore, _ := strconv.Atoi(q.MinScore)
	rows := make([]rowView, 0, len(jobs))
	for _, j := range jobs {
		rv := buildRow(j, cfg, now)
		if rv.Rank == 0 && rv.ScoreNum < minScore {
			continue
		}
		rows = append(rows, rv)
	}
	sortRows(rows, q)
	return rows
}

func dayStart(t time.Time) time.Time {
	t = t.In(time.Local)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.Local)
}

// ago renders a calendar-day age: today, 1d ago, Nd ago.
func ago(t, now time.Time) string {
	d := int(dayStart(now).Sub(dayStart(t)).Hours()/24 + 0.5)
	if d <= 0 {
		return "today"
	}
	return fmt.Sprintf("%dd ago", d)
}

// age renders an elapsed duration compactly for the footer.
func age(t, now time.Time) string {
	d := now.Sub(t)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	default:
		return fmt.Sprintf("%dd ago", int(d.Hours()/24))
	}
}

type failingView struct{ Name, Err, Age string }

// footerView is the status line under the table.
type footerView struct {
	LastScan, Next   string
	NewToday         int
	SourcesOK        int
	Failing          []failingView
	CompaniesFailing int
}

func buildFooter(runs []store.SourceRun, companies []store.Company, newToday int, now time.Time) footerView {
	f := footerView{NewToday: newToday}
	var last time.Time
	for _, r := range runs {
		if r.LastRunAt.After(last) {
			last = r.LastRunAt
		}
		if r.LastErrorAt.After(r.LastOKAt) {
			f.Failing = append(f.Failing, failingView{
				Name: sources.DisplayName(r.Source), Err: truncate(r.LastError, 80), Age: age(r.LastErrorAt, now),
			})
		} else {
			f.SourcesOK++
		}
	}
	f.LastScan = "never"
	if !last.IsZero() {
		f.LastScan = last.In(time.Local).Format("15:04")
	}
	n := now.In(time.Local)
	f.Next = time.Date(n.Year(), n.Month(), n.Day(), n.Hour()+1, 0, 0, 0, time.Local).Format("15:04")
	for _, c := range companies {
		if c.LastError != "" && !c.Ignored && !c.LastErrorAt.Before(c.LastPolledAt) {
			f.CompaniesFailing++
		}
	}
	return f
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

// pageData is the template input.
type pageData struct {
	Q            query
	Columns      []columnView
	Rows         []rowView
	Companies    []string
	SkippedCount int
	Footer       footerView
}

// sameOriginPath returns the request URI of ref when ref points at host, else "/".
func sameOriginPath(ref, host string) string {
	u, err := url.Parse(ref)
	if err != nil || u.Host != host {
		return "/"
	}
	return u.RequestURI()
}
