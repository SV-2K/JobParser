package web

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"JobParser/internal/config"
	"JobParser/internal/job"
	"JobParser/internal/rating"
	"JobParser/internal/store"
)

var now = time.Date(2026, 11, 6, 12, 0, 0, 0, time.Local)

type env struct {
	t   *testing.T
	st  *store.Store
	cfg *config.Config
	srv *httptest.Server
}

func newEnv(t *testing.T) *env {
	t.Helper()
	st, err := store.Open(t.TempDir() + "/web.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	cfg := config.Default()
	e := &env{t: t, st: st, cfg: &cfg}
	e.srv = httptest.NewServer(New(st, e.cfg, func() time.Time { return now }).Handler())
	t.Cleanup(e.srv.Close)
	return e
}

// add ingests a pending job posted two days ago and returns its id.
func (e *env) add(title string) int64 {
	e.t.Helper()
	p := job.Posting{
		Source: "remoteok", SourceJobID: title, URL: "https://example.com/" + strings.ReplaceAll(title, " ", "-"),
		Title: title, Company: "Acme", Location: "Remote", Description: "d", PostedAt: now.AddDate(0, 0, -2),
	}
	id, _, err := e.st.Ingest(context.Background(), p, true, now)
	if err != nil {
		e.t.Fatal(err)
	}
	return id
}

func (e *env) rate(id int64, tech, exp, dom int) {
	e.t.Helper()
	r := rating.Result{Tech: rating.Part{Score: tech, Reason: "tech why"}, Experience: rating.Part{Score: exp, Reason: "exp why"},
		Domain: rating.Part{Score: dom, Reason: "dom why"}}
	if err := e.st.SaveRating(context.Background(), id, r, now); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) get(path string) string {
	e.t.Helper()
	resp, err := http.Get(e.srv.URL + path)
	if err != nil {
		e.t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		e.t.Fatalf("GET %s = %d", path, resp.StatusCode)
	}
	return string(b)
}

func noRedirect() *http.Client {
	return &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func TestDefaultHidesApplied(t *testing.T) {
	e := newEnv(t)
	e.add("Alpha New")
	b := e.add("Bravo Viewed")
	c := e.add("Charlie Applied")
	if _, err := e.st.MarkViewed(context.Background(), b); err != nil {
		t.Fatal(err)
	}
	if err := e.st.MarkApplied(context.Background(), c, 0, ""); err != nil {
		t.Fatal(err)
	}
	body := e.get("/")
	if !strings.Contains(body, "Alpha New") || !strings.Contains(body, "Bravo Viewed") {
		t.Errorf("new and viewed rows missing")
	}
	if strings.Contains(body, "Charlie Applied") {
		t.Errorf("applied row shown by default")
	}
}

func TestSortScoreThenPending(t *testing.T) {
	e := newEnv(t)
	e.add("Pending Job")
	low := e.add("Low Job")
	high := e.add("High Job")
	e.rate(low, 61, 61, 61)
	e.rate(high, 92, 92, 92)
	body := e.get("/")
	h, l, p := strings.Index(body, "High Job"), strings.Index(body, "Low Job"), strings.Index(body, "Pending Job")
	if h < 0 || !(h < l && l < p) {
		t.Errorf("order wrong: high=%d low=%d pending=%d", h, l, p)
	}
	if !strings.Contains(body, "Pending</span>") {
		t.Errorf("pending label missing")
	}
}

func TestMinScoreKeepsPending(t *testing.T) {
	e := newEnv(t)
	e.add("Pending Job")
	low := e.add("Low Job")
	high := e.add("High Job")
	e.rate(low, 61, 61, 61)
	e.rate(high, 92, 92, 92)
	body := e.get("/?min_score=70")
	if strings.Contains(body, "Low Job") {
		t.Errorf("61 row should be hidden")
	}
	if !strings.Contains(body, "High Job") || !strings.Contains(body, "Pending Job") {
		t.Errorf("92 and pending rows must show")
	}
}

func TestShowSkipped(t *testing.T) {
	e := newEnv(t)
	id := e.add("German Job")
	r := rating.Result{Skip: true, SkipReasons: []rating.SkipReason{{Kind: "language", Text: "requires German"}}}
	if err := e.st.SaveRating(context.Background(), id, r, now); err != nil {
		t.Fatal(err)
	}
	body := e.get("/")
	if strings.Contains(body, "German Job") {
		t.Errorf("skipped row shown by default")
	}
	if !strings.Contains(body, "Show skipped (1)") {
		t.Errorf("skipped count missing")
	}
	body = e.get("/?skipped=1")
	if !strings.Contains(body, "German Job") || !strings.Contains(body, "requires German") {
		t.Errorf("skipped row or reason missing")
	}
}

func TestOpenMarksViewed(t *testing.T) {
	e := newEnv(t)
	id := e.add("Open Me")
	resp, err := noRedirect().Get(e.srv.URL + "/jobs/1/open")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 302 || resp.Header.Get("Location") != "https://example.com/Open-Me" {
		t.Fatalf("status=%d location=%q", resp.StatusCode, resp.Header.Get("Location"))
	}
	rows, _ := e.st.ListJobs(context.Background(), store.ListFilter{})
	if len(rows) != 1 || rows[0].ID != id || rows[0].Status != store.StatusViewed {
		t.Errorf("status not viewed: %+v", rows)
	}
}

func (e *env) postApplied(id string, form url.Values, hdr map[string]string) *http.Response {
	e.t.Helper()
	req, _ := http.NewRequest("POST", e.srv.URL+"/jobs/"+id+"/applied", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	resp, err := noRedirect().Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	resp.Body.Close()
	return resp
}

func TestAppliedWithSalary(t *testing.T) {
	e := newEnv(t)
	e.add("With Amount")
	e.add("No Amount")
	resp := e.postApplied("1", url.Values{"amount": {"6000"}, "currency": {"EUR"}}, map[string]string{"Referer": e.srv.URL + "/?q=x"})
	if resp.StatusCode != 303 || resp.Header.Get("Location") != "/?q=x" {
		t.Fatalf("status=%d location=%q", resp.StatusCode, resp.Header.Get("Location"))
	}
	resp = e.postApplied("2", url.Values{"amount": {""}, "currency": {"EUR"}}, map[string]string{"Referer": "https://evil.example/x"})
	if resp.StatusCode != 303 || resp.Header.Get("Location") != "/" {
		t.Fatalf("status=%d location=%q", resp.StatusCode, resp.Header.Get("Location"))
	}
	body := e.get("/?status=applied")
	if !strings.Contains(body, "Asked: 6,000 EUR") {
		t.Errorf("Asked text missing")
	}
	if !strings.Contains(body, "No Amount") || strings.Count(body, "Asked:") != 1 {
		t.Errorf("empty-amount row should apply without Asked")
	}
}

func TestAppliedRejectsCrossSite(t *testing.T) {
	e := newEnv(t)
	e.add("Job")
	resp := e.postApplied("1", url.Values{}, map[string]string{"Sec-Fetch-Site": "cross-site"})
	if resp.StatusCode != 403 {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	if body := e.get("/"); !strings.Contains(body, "Job") {
		t.Errorf("job should stay unapplied")
	}
}

// TestHostCheck: a DNS-rebinding page reaches the server with its own Host,
// so only loopback hosts may read the page or mark a job applied.
func TestHostCheck(t *testing.T) {
	e := newEnv(t)
	e.add("Job")
	h := New(e.st, e.cfg, func() time.Time { return now }).Handler()
	serve := func(method, target, host string) int {
		req := httptest.NewRequest(method, target, strings.NewReader(""))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Host = host
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	for _, host := range []string{"evil.example:8742", "evil.example", "127.0.0.1.evil.example:8742", "localhost.evil.example", "10.0.0.5:8742", ""} {
		for _, target := range []string{"/", "/jobs/1/applied", "/jobs/1/open", "/static/app.css"} {
			method := "GET"
			if strings.HasSuffix(target, "/applied") {
				method = "POST"
			}
			if code := serve(method, target, host); code != http.StatusForbidden {
				t.Errorf("%s %s Host %q = %d, want 403", method, target, host, code)
			}
		}
	}
	rows, err := e.st.ListJobs(context.Background(), store.ListFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].Status != store.StatusNew {
		t.Fatalf("job changed by a refused request: %+v", rows)
	}
	for _, host := range []string{"127.0.0.1:8742", "127.0.0.1", "localhost:8742", "LocalHost", "[::1]:8742", "[::1]", "::1"} {
		if code := serve("GET", "/", host); code != http.StatusOK {
			t.Errorf("GET / Host %q = %d, want 200", host, code)
		}
	}
	if code := serve("POST", "/jobs/1/applied", "localhost:8742"); code != http.StatusSeeOther {
		t.Errorf("POST applied from localhost = %d, want 303", code)
	}
}

func TestSalaryOriginalCurrency(t *testing.T) {
	e := newEnv(t)
	p := job.Posting{Source: "remoteok", SourceJobID: "s", URL: "https://example.com/s", Title: "Paid", Company: "Acme",
		Location: "Remote", PostedAt: now, Salary: job.Salary{Min: 4200, Max: 5040, Currency: "EUR", Period: "month"}}
	if _, _, err := e.st.Ingest(context.Background(), p, true, now); err != nil {
		t.Fatal(err)
	}
	if body := e.get("/"); !strings.Contains(body, "4,200–5,040 EUR / month") {
		t.Errorf("salary not rendered")
	}
}

func TestScoreUsesCurrentWeights(t *testing.T) {
	e := newEnv(t)
	id := e.add("Weighted")
	e.rate(id, 90, 50, 50)
	e.cfg.Rating.Weights = config.Weights{Tech: 1}
	if body := e.get("/"); !strings.Contains(body, ">90<") {
		t.Errorf("score 90 not shown with tech-only weights")
	}
}

func TestEscapesJobText(t *testing.T) {
	e := newEnv(t)
	e.add("<script>alert(1)</script>")
	body := e.get("/")
	if strings.Contains(body, "<script>alert(1)") || !strings.Contains(body, "&lt;script&gt;alert(1)") {
		t.Errorf("title not escaped")
	}
}

func TestFooterFailing(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(e.st.RecordSourceRun(ctx, "himalayas", now.Add(-3*time.Hour), 5, nil))
	must(e.st.RecordSourceRun(ctx, "himalayas", now.Add(-2*time.Hour), 0, errors.New("HTTP 500 from https://himalayas.app")))
	must(e.st.RecordSourceRun(ctx, "claude", now.Add(-time.Hour), 0, errors.New("not logged in")))
	must(e.st.RecordSourceRun(ctx, "lever", now.Add(-time.Hour), 3, nil))
	body := e.get("/")
	for _, want := range []string{"Himalayas", "HTTP 500", "Claude", "Sources: 1 OK", "Last scan 11:00", "next ~13:00"} {
		if !strings.Contains(body, want) {
			t.Errorf("footer missing %q", want)
		}
	}
}
