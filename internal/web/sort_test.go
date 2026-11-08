package web

import (
	"context"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"JobParser/internal/job"
)

// addPosting ingests a pending job built from p, filling the required fields.
func (e *env) addPosting(p job.Posting) int64 {
	e.t.Helper()
	p.Source, p.SourceJobID = "remoteok", p.Title
	p.URL = "https://example.com/" + strings.ReplaceAll(p.Title, " ", "-")
	if p.PostedAt.IsZero() {
		p.PostedAt = now.AddDate(0, 0, -2)
	}
	id, _, err := e.st.Ingest(context.Background(), p, true, now)
	if err != nil {
		e.t.Fatal(err)
	}
	return id
}

// assertOrder fails unless titles appear in body in the given order.
func assertOrder(t *testing.T, body string, titles ...string) {
	t.Helper()
	last := -1
	for _, title := range titles {
		i := strings.Index(body, ">"+title+"<")
		if i < 0 {
			t.Fatalf("%q not in page", title)
		}
		if i < last {
			t.Fatalf("order wrong: want %v", titles)
		}
		last = i
	}
}

func TestSortByTextColumnKeepsEmptyLast(t *testing.T) {
	e := newEnv(t)
	// A case-sensitive compare would put "Beta" before "alpha".
	e.addPosting(job.Posting{Title: "Job B", Company: "Beta"})
	e.addPosting(job.Posting{Title: "Job A", Company: "alpha"})
	e.addPosting(job.Posting{Title: "Job None"})
	assertOrder(t, e.get("/?sort=company&dir=asc"), "Job A", "Job B", "Job None")
	assertOrder(t, e.get("/?sort=company&dir=desc"), "Job B", "Job A", "Job None")
}

func TestSortScoreKeepsUnratedLast(t *testing.T) {
	e := newEnv(t)
	e.add("Pending Job")
	low, high := e.add("Low Job"), e.add("High Job")
	e.rate(low, 61, 61, 61)
	e.rate(high, 92, 92, 92)
	assertOrder(t, e.get("/?sort=score&dir=asc"), "Low Job", "High Job", "Pending Job")
	assertOrder(t, e.get("/?sort=score&dir=desc"), "High Job", "Low Job", "Pending Job")
}

func TestSortByPosted(t *testing.T) {
	e := newEnv(t)
	e.addPosting(job.Posting{Title: "Old Job", PostedAt: now.AddDate(0, 0, -9)})
	e.addPosting(job.Posting{Title: "Fresh Job", PostedAt: now.AddDate(0, 0, -1)})
	assertOrder(t, e.get("/?sort=posted&dir=desc"), "Fresh Job", "Old Job")
	assertOrder(t, e.get("/?sort=posted&dir=asc"), "Old Job", "Fresh Job")
}

func TestSortStatusInWorkflowOrder(t *testing.T) {
	e := newEnv(t)
	applied, viewed := e.add("Applied Job"), e.add("Viewed Job")
	e.add("New Job")
	if _, err := e.st.MarkViewed(context.Background(), viewed); err != nil {
		t.Fatal(err)
	}
	if err := e.st.MarkApplied(context.Background(), applied, 0, ""); err != nil {
		t.Fatal(err)
	}
	all := "&status=new&status=viewed&status=applied"
	assertOrder(t, e.get("/?sort=status&dir=asc"+all), "New Job", "Viewed Job", "Applied Job")
	assertOrder(t, e.get("/?sort=status&dir=desc"+all), "Applied Job", "Viewed Job", "New Job")
}

// Salaries are grouped by currency, then period, and never converted; only
// the amount order flips. Free-text salaries come next, missing ones last.
func TestSortBySalaryGroupsCurrencyAndPeriod(t *testing.T) {
	e := newEnv(t)
	e.addPosting(job.Posting{Title: "USD Year", Salary: job.Salary{Min: 150000, Max: 150000, Currency: "USD", Period: "year"}})
	e.addPosting(job.Posting{Title: "EUR Year Low", Salary: job.Salary{Min: 50000, Max: 60000, Currency: "EUR", Period: "year"}})
	e.addPosting(job.Posting{Title: "EUR Month", Salary: job.Salary{Min: 5000, Currency: "EUR", Period: "month"}})
	e.addPosting(job.Posting{Title: "EUR Year High", Salary: job.Salary{Min: 80000, Max: 95000, Currency: "EUR", Period: "year"}})
	e.addPosting(job.Posting{Title: "Text Salary", Salary: job.Salary{Text: "$3.5k–$5k/month"}})
	e.addPosting(job.Posting{Title: "No Salary"})
	assertOrder(t, e.get("/?sort=salary&dir=desc"),
		"EUR Year High", "EUR Year Low", "EUR Month", "USD Year", "Text Salary", "No Salary")
	assertOrder(t, e.get("/?sort=salary&dir=asc"),
		"EUR Year Low", "EUR Year High", "EUR Month", "USD Year", "Text Salary", "No Salary")
}

func TestSortInvalidFallsBackToScore(t *testing.T) {
	e := newEnv(t)
	e.add("Pending Job")
	low, high := e.add("Low Job"), e.add("High Job")
	e.rate(low, 61, 61, 61)
	e.rate(high, 92, 92, 92)
	assertOrder(t, e.get("/?sort=bogus&dir=sideways"), "High Job", "Low Job", "Pending Job")
}

func TestColumnHeaders(t *testing.T) {
	r := httptest.NewRequest("GET", "/?sort=company&dir=asc&q=go&status=applied", nil)
	cols := map[string]columnView{}
	for _, c := range parseQuery(r).columns() {
		cols[c.Label] = c
	}
	if len(cols) != 8 {
		t.Fatalf("columns = %v, want 8 sortable", cols)
	}
	company := cols["Company"]
	if !company.Active || company.Arrow != "▲" || company.AriaSort != "ascending" {
		t.Errorf("Company = %+v, want active ascending", company)
	}
	if v := linkQuery(t, company.URL); v.Get("sort") != "company" || v.Get("dir") != "desc" {
		t.Errorf("Company link %s must flip to desc", company.URL)
	}
	score := cols["Score"]
	if score.Active || score.Arrow != "⇅" || score.AriaSort != "" {
		t.Errorf("Score = %+v, want inactive", score)
	}
	v := linkQuery(t, score.URL)
	if v.Get("sort") != "score" || v.Get("dir") != "desc" || v.Get("q") != "go" || v.Get("status") != "applied" {
		t.Errorf("Score link %s must sort desc and keep the filters", score.URL)
	}
	if v := linkQuery(t, cols["Job"].URL); v.Get("dir") != "asc" {
		t.Errorf("Job link %s must start ascending", cols["Job"].URL)
	}
}

func linkQuery(t *testing.T, link string) url.Values {
	t.Helper()
	u, err := url.Parse(link)
	if err != nil || u.Path != "/" {
		t.Fatalf("link %q: %v", link, err)
	}
	return u.Query()
}

func TestHeaderRendersSortLinksAndKeepsSortInForm(t *testing.T) {
	e := newEnv(t)
	e.add("Some Job")
	body := e.get("/?sort=posted&dir=asc")
	if !strings.Contains(body, `aria-sort="ascending"`) || !strings.Contains(body, `<span class="arrow" aria-hidden="true">▲</span>`) ||
		!strings.Contains(body, `<span class="arrow faint" aria-hidden="true">⇅</span>`) {
		t.Error("header must mark the sorted column and show faint arrows on the rest")
	}
	if !strings.Contains(body, `href="/?dir=asc&amp;sort=title`) {
		t.Error("Job header link missing")
	}
	if !strings.Contains(body, `<input type="hidden" name="sort" value="posted">`) ||
		!strings.Contains(body, `<input type="hidden" name="dir" value="asc">`) {
		t.Error("filter form must keep the current sort")
	}
	if strings.Contains(body, "Sort: Rating") {
		t.Error("the old sort dropdown is still rendered")
	}
}

func ids(rows []rowView) []int64 {
	out := make([]int64, len(rows))
	for i, r := range rows {
		out[i] = r.ID
	}
	return out
}

// Equal keys fall back to newest posted, then the higher ID, in both directions.
func TestSortRowsTieBreak(t *testing.T) {
	older, newer := now.Add(-48*time.Hour), now.Add(-24*time.Hour)
	for _, dir := range []string{"asc", "desc"} {
		rows := []rowView{{ID: 1, Company: "Acme", Sort: older}, {ID: 3, Company: "Acme", Sort: newer}, {ID: 2, Company: "Acme", Sort: newer}}
		sortRows(rows, query{Sort: "company", Dir: dir})
		if got := ids(rows); got[0] != 3 || got[1] != 2 || got[2] != 1 {
			t.Errorf("dir %s: order = %v, want [3 2 1]", dir, got)
		}
	}
}

func TestSortRowsTrimsText(t *testing.T) {
	rows := []rowView{{ID: 1, Company: " zeta"}, {ID: 2, Company: "Alpha"}}
	sortRows(rows, query{Sort: "company", Dir: "asc"})
	if got := ids(rows); got[0] != 2 {
		t.Errorf("order = %v, want Alpha before \" zeta\"", got)
	}
}

// A query that skipped parseQuery must not panic; it sorts by score.
func TestSortRowsUnknownKeyFallsBackToScore(t *testing.T) {
	rows := []rowView{{ID: 1, ScoreNum: 50}, {ID: 2, ScoreNum: 90}}
	sortRows(rows, query{Sort: "bogus"})
	if got := ids(rows); got[0] != 2 {
		t.Errorf("order = %v, want the 90 first", got)
	}
}
