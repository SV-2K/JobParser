package boards_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"JobParser/internal/config"
	"JobParser/internal/job"
	"JobParser/internal/sources"
	"JobParser/internal/sources/boards"
	"JobParser/internal/sources/sourcetest"
)

const testKey = "k3y+secret"

func fetchKeyed(t *testing.T, name, key string, routes map[string]string, since time.Time) ([]job.Posting, *sourcetest.Recorder, error) {
	t.Helper()
	c, rec := sourcetest.Client(t, routes)
	src, err := boards.New(name, c, config.Board{Enabled: true, APIKey: key})
	if err != nil {
		t.Fatal(err)
	}
	got, err := src.Fetch(context.Background(), since)
	return got, rec, err
}

// statusTransport answers every request with one HTTP status.
type statusTransport int

func (s statusTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: int(s), Body: io.NopCloser(strings.NewReader("")), Header: http.Header{}, Request: req}, nil
}

// checkRedacted fails when a board's HTTP error shows its API key.
func checkRedacted(t *testing.T, name string) {
	t.Helper()
	c := sources.NewClient("test", time.Second, 1<<20, statusTransport(http.StatusForbidden))
	src, err := boards.New(name, c, config.Board{Enabled: true, APIKey: testKey})
	if err != nil {
		t.Fatal(err)
	}
	_, err = src.Fetch(context.Background(), time.Time{})
	var he *sources.HTTPError
	if !errors.As(err, &he) || he.Status != http.StatusForbidden {
		t.Fatalf("err = %v, want HTTP 403", err)
	}
	if msg := err.Error(); strings.Contains(msg, "k3y") || !strings.Contains(msg, "REDACTED") {
		t.Errorf("error text %q must hide the API key", msg)
	}
}

func checkNoKey(t *testing.T, name string) {
	t.Helper()
	_, rec, err := fetchKeyed(t, name, "", nil, time.Time{})
	if !errors.Is(err, sources.ErrNoAPIKey) {
		t.Errorf("err = %v, want ErrNoAPIKey", err)
	}
	if n := len(rec.Requests()); n != 0 {
		t.Errorf("%d requests sent without a key", n)
	}
}

func TestJoobleFetch(t *testing.T) {
	routes := map[string]string{"jooble.org/api/" + testKey: "jooble.json"}
	got, rec, err := fetchKeyed(t, "jooble", testKey, routes, time.Time{})
	want := []job.Posting{
		{Source: "jooble", SourceJobID: "5657009019300370646", URL: "https://jooble.org/jdp/5657009019300370646",
			Title: "Senior Golang Developer", Company: "Brightcart", Location: "Remote",
			Description: "Golang backend services & APIs",
			PostedAt:    time.Date(2026, 11, 13, 4, 58, 54, 717205000, time.UTC),
			Salary:      job.Salary{Text: "$50 - $120 per hour"}},
		{Source: "jooble", SourceJobID: "42", URL: "https://jooble.org/jdp/42",
			Title: "Go Engineer", Company: "Dune", Location: "Berlin", Description: "Build Go",
			PostedAt: time.Date(2026, 11, 11, 0, 0, 0, 0, time.UTC)},
	}
	check(t, got, want, err)
	reqs := rec.Requests()
	if len(reqs) != 1 {
		t.Fatalf("%d requests, want 1 (totalCount fits one page)", len(reqs))
	}
	var body map[string]string
	if err := json.Unmarshal([]byte(reqs[0].Body), &body); err != nil {
		t.Fatal(err)
	}
	if reqs[0].Method != http.MethodPost || body["keywords"] != "golang" || body["page"] != "1" ||
		body["ResultOnPage"] != "100" || body["datecreatedfrom"] != "" {
		t.Errorf("request = %s %s", reqs[0].Method, reqs[0].Body)
	}
}

func TestJoobleSince(t *testing.T) {
	routes := map[string]string{"jooble.org/api/" + testKey: `{"totalCount":0,"jobs":[]}`}
	since := time.Date(2026, 11, 14, 3, 0, 0, 0, time.UTC)
	_, rec, err := fetchKeyed(t, "jooble", testKey, routes, since)
	if err != nil {
		t.Fatal(err)
	}
	if b := rec.Requests()[0].Body; !strings.Contains(b, `"datecreatedfrom":"2026-11-13"`) {
		t.Errorf("body = %s, want datecreatedfrom a day before since", b)
	}
	// On jooble.org (the US site) "remote" means US-only jobs.
	if b := rec.Requests()[0].Body; !strings.Contains(b, `"location":"Europe"`) {
		t.Errorf("body = %s, want location Europe", b)
	}
}

func TestJooblePaging(t *testing.T) {
	var jobs []string
	for i := range 100 {
		jobs = append(jobs, `{"id":`+string(rune('0'+i%10))+`,"title":"Go"}`)
	}
	full := `{"totalCount":1000,"jobs":[` + strings.Join(jobs, ",") + `]}`
	got, rec, err := fetchKeyed(t, "jooble", testKey, map[string]string{"jooble.org/api/" + testKey: full}, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if n := len(rec.Requests()); n != 3 || len(got) != 300 {
		t.Errorf("requests = %d, postings = %d; want the 3-page cap", n, len(got))
	}
	if b := rec.Requests()[2].Body; !strings.Contains(b, `"page":"3"`) {
		t.Errorf("third body = %s", b)
	}
}

func TestJoobleNoKey(t *testing.T)    { checkNoKey(t, "jooble") }
func TestJoobleRedacts(t *testing.T)  { checkRedacted(t, "jooble") }
func TestSerpAPINoKey(t *testing.T)   { checkNoKey(t, "serpapi") }
func TestSerpAPIRedacts(t *testing.T) { checkRedacted(t, "serpapi") }

const (
	serpAPIFirst  = "serpapi.com/search.json?api_key=k3y%2Bsecret&engine=google_jobs&hl=en&ltype=1&q=golang+developer"
	serpAPISecond = "serpapi.com/search.json?api_key=k3y%2Bsecret&engine=google_jobs&hl=en&ltype=1&q=go+backend+engineer"
	serpAPIEmpty  = `{"error":"Google hasn't returned any results for this query."}`
)

func TestSerpAPIFetch(t *testing.T) {
	routes := map[string]string{
		serpAPIFirst:  "serpapi_p1.json",
		serpAPISecond: "serpapi_p2.json",
	}
	start := time.Now()
	got, rec, err := fetchKeyed(t, "serpapi", testKey, routes, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if n := len(rec.Requests()); n != 2 {
		t.Errorf("%d requests, want one per query", n)
	}
	// "5 days ago" and "30+ days ago" are relative to the fetch time.
	ages := []time.Duration{5 * 24 * time.Hour, 0, 30 * 24 * time.Hour}
	for i := range got {
		if i >= len(ages) {
			break
		}
		if ages[i] == 0 {
			if !got[i].PostedAt.IsZero() {
				t.Errorf("posting %d: PostedAt = %v, want zero", i, got[i].PostedAt)
			}
			continue
		}
		if d := start.Sub(got[i].PostedAt) - ages[i]; d < 0 || d > 2*time.Hour {
			t.Errorf("posting %d: PostedAt = %v, want about %v ago", i, got[i].PostedAt, ages[i])
		}
		got[i].PostedAt = time.Time{}
	}
	want := []job.Posting{
		{Source: "serpapi", SourceJobID: "DsIep==", URL: "https://www.dice.com/job-detail/1",
			ApplyURL: "https://www.dice.com/job-detail/1?utm_source=google",
			Title:    "Golang Developer", Company: "Magicforce", Location: "United States (remote)",
			Description: "Build Go services", Salary: job.Salary{Text: "100K–200K a year"}},
		{Source: "serpapi", SourceJobID: "not-base64!", URL: "https://cobalt.example/jobs/7",
			Title: "Go Engineer", Company: "Cobalt", Location: "Belgrade, Serbia (remote)", Description: "Ship Go"},
		{Source: "serpapi", SourceJobID: "Q9==", URL: "https://www.google.com/search?htidocid=Q9",
			Title: "SRE", Company: "Ember", Location: "Remote, EU", Description: "Keep it up"},
	}
	check(t, got, want, nil)
}

func TestSerpAPIErrors(t *testing.T) {
	got, _, err := fetchKeyed(t, "serpapi", testKey,
		map[string]string{serpAPIFirst: serpAPIEmpty, serpAPISecond: "serpapi_p2.json"}, time.Time{})
	if err != nil || len(got) != 1 {
		t.Errorf("first query empty: got %d postings, err %v; want the second query's one and no error", len(got), err)
	}
	_, _, err = fetchKeyed(t, "serpapi", testKey,
		map[string]string{serpAPIFirst: `{"error":"Your account has run out of searches."}`}, time.Time{})
	if err == nil || !strings.Contains(err.Error(), "run out of searches") {
		t.Errorf("err = %v, want the SerpApi error text", err)
	}
}
