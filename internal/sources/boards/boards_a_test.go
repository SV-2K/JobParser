package boards_test

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"JobParser/internal/config"
	"JobParser/internal/job"
	"JobParser/internal/sources/boards"
	"JobParser/internal/sources/sourcetest"
)

func fetch(t *testing.T, name string, routes map[string]string, since time.Time) ([]job.Posting, *sourcetest.Recorder, error) {
	t.Helper()
	c, rec := sourcetest.Client(t, routes)
	src, err := boards.New(name, c, config.Board{Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	if src.Name() != name {
		t.Errorf("Name() = %q", src.Name())
	}
	got, err := src.Fetch(context.Background(), since)
	return got, rec, err
}

func check(t *testing.T, got, want []job.Posting, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

func TestRemoteOKFetch(t *testing.T) {
	got, _, err := fetch(t, "remoteok", map[string]string{"remoteok.com/api": "remoteok.json"}, time.Time{})
	want := []job.Posting{{Source: "remoteok", SourceJobID: "1130001", URL: "https://remoteok.com/remote-jobs/1130001",
		ApplyURL: "https://boards.greenhouse.io/brightcart/jobs/42", Title: "Senior Go Engineer", Company: "Brightcart",
		Location: "Europe", Description: "Build Go services", PostedAt: time.Unix(1793577613, 0).UTC(),
		Salary: job.Salary{Min: 90000, Max: 120000, Currency: "USD", Period: "year"}}}
	check(t, got, want, err)
}

func TestRemotiveFetch(t *testing.T) {
	got, rec, err := fetch(t, "remotive", map[string]string{"remotive.com/api/remote-jobs": "remotive.json"}, time.Time{})
	want := []job.Posting{{Source: "remotive", SourceJobID: "2001", URL: "https://remotive.com/remote-jobs/software-dev/backend-dev-2001",
		Title: "Backend Developer", Company: "Northwind", Location: "USA Only", Description: "Write APIs",
		PostedAt: time.Date(2026, 10, 30, 8, 15, 0, 0, time.UTC), Salary: job.Salary{Text: "$80k - $100k"}}}
	check(t, got, want, err)
	if u := rec.Requests()[0].URL; u != "https://remotive.com/api/remote-jobs?category=software-dev" {
		t.Errorf("url = %s", u)
	}
}

func TestJobicyFetch(t *testing.T) {
	got, _, err := fetch(t, "jobicy", map[string]string{"jobicy.com/api/v2/remote-jobs": "jobicy.json"}, time.Time{})
	want := []job.Posting{
		{Source: "jobicy", SourceJobID: "3001", URL: "https://jobicy.com/jobs/3001-go-dev",
			Title: "Golang Developer", Company: "Cobalt", Location: "Anywhere", Description: "Ship Go",
			PostedAt: time.Date(2026, 10, 31, 12, 30, 0, 0, time.UTC),
			Salary:   job.Salary{Min: 70000, Max: 95000, Currency: "EUR", Period: "year"}},
		{Source: "jobicy", SourceJobID: "3002", URL: "https://jobicy.com/jobs/3002-sre",
			Title: "SRE", Company: "Dune", Location: "USA", Description: "Keep it up",
			PostedAt: time.Date(2026, 10, 30, 8, 0, 0, 0, time.UTC),
			Salary:   job.Salary{Min: 150000, Currency: "USD", Period: "year"}},
		{Source: "jobicy", SourceJobID: "3003", URL: "https://jobicy.com/jobs/3003-dev",
			Title: "Developer", Company: "Ember", Location: "Europe", Description: "Code",
			PostedAt: time.Date(2026, 10, 29, 8, 0, 0, 0, time.UTC)},
	}
	check(t, got, want, err)
}

func TestHimalayasFetch(t *testing.T) {
	got, _, err := fetch(t, "himalayas", map[string]string{"himalayas.app/jobs/api": "himalayas.json"}, time.Time{})
	want := []job.Posting{
		{Source: "himalayas", SourceJobID: "https://himalayas.app/companies/acme/jobs/platform-engineer",
			URL: "https://himalayas.app/companies/acme/jobs/platform-engineer", ApplyURL: "https://acme.example/apply/7",
			Title: "Platform Engineer", Company: "Acme", Location: "Germany, France", Description: "Run infra",
			PostedAt: time.Unix(1793577700, 0).UTC(),
			Salary:   job.Salary{Min: 60000, Max: 80000, Currency: "GBP", Period: "year"}},
		{Source: "himalayas", SourceJobID: "https://himalayas.app/companies/zed/jobs/sre",
			URL: "https://himalayas.app/companies/zed/jobs/sre", ApplyURL: "https://zed.example/apply",
			Title: "SRE", Company: "Zed", Location: "Worldwide", Description: "On call",
			PostedAt: time.Unix(1793577800, 0).UTC()},
		{Source: "himalayas", SourceJobID: "https://himalayas.app/companies/yew/jobs/support-dev",
			URL: "https://himalayas.app/companies/yew/jobs/support-dev", ApplyURL: "https://yew.example/apply",
			Title: "Support Developer", Company: "Yew", Location: "Philippines", Description: "Fix bugs",
			PostedAt: time.Unix(1793577900, 0).UTC(),
			Salary:   job.Salary{Min: 22, Max: 27, Currency: "USD", Period: "hour"}},
	}
	check(t, got, want, err)
}

func TestHimalayasPaging(t *testing.T) {
	since := time.Unix(1750000000, 0)
	got, rec, err := fetch(t, "himalayas", map[string]string{
		"himalayas.app/jobs/api?limit=100":           "himalayas_p1.json",
		"himalayas.app/jobs/api?limit=100&cursor=c2": "himalayas_p2.json",
	}, since)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(rec.Requests()); n != 2 {
		t.Fatalf("requests = %d, want 2", n)
	}
	if len(got) != 2 || got[0].Title != "One" || got[1].Title != "Two" || got[1].Location != "Spain" {
		t.Errorf("got %+v", got)
	}
}

func TestMalformedResponses(t *testing.T) {
	for _, name := range []string{"remoteok", "remotive", "jobicy", "himalayas"} {
		_, _, err := fetch(t, name, map[string]string{
			"remoteok.com/api": "<html>oops</html>", "remotive.com/api/remote-jobs": "<html>oops</html>",
			"jobicy.com/api/v2/remote-jobs": "<html>oops</html>", "himalayas.app/jobs/api": "<html>oops</html>",
		}, time.Time{})
		if err == nil {
			t.Errorf("%s: want error for HTML body", name)
		}
	}
}

func TestCustomURL(t *testing.T) {
	c, rec := sourcetest.Client(t, map[string]string{"example.test/feed": `[]`})
	src, _ := boards.New("remoteok", c, config.Board{URL: "https://example.test/feed"})
	if _, err := src.Fetch(context.Background(), time.Time{}); err != nil {
		t.Fatal(err)
	}
	if rec.Requests()[0].URL != "https://example.test/feed" {
		t.Errorf("url = %s", rec.Requests()[0].URL)
	}
}

func TestNewUnknownBoard(t *testing.T) {
	_, err := boards.New("nope", nil, config.Board{})
	if err == nil || !strings.Contains(err.Error(), `unknown board "nope"`) {
		t.Errorf("err = %v", err)
	}
}
