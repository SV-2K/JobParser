package ats

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"JobParser/internal/config"
	"JobParser/internal/job"
	"JobParser/internal/sources/sourcetest"
)

func fetch(t *testing.T, name, slug string, routes map[string]string) ([]job.Posting, *sourcetest.Recorder, error) {
	t.Helper()
	c, rec := sourcetest.Client(t, routes)
	src, err := New(name, c, config.ATSConf{})
	if err != nil {
		t.Fatal(err)
	}
	if src.ATS() != name {
		t.Fatalf("ATS() = %q", src.ATS())
	}
	got, err := src.FetchCompany(context.Background(), slug)
	return got, rec, err
}

func TestGreenhouseFetch(t *testing.T) {
	got, rec, err := fetch(t, "greenhouse", "acme", map[string]string{
		"boards-api.greenhouse.io/v1/boards/acme/jobs?content=true": "greenhouse_acme.json",
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []job.Posting{
		{
			Source: "greenhouse", SourceJobID: "acme/4001",
			URL: "https://boards.greenhouse.io/acme/jobs/4001", Title: "Senior Go Engineer",
			Company: "Acme Corp", Location: "Berlin, Germany",
			Description: job.StripHTML("<p>Build <b>services</b> in Go.</p><ul><li>Kubernetes</li></ul>"),
			PostedAt:    time.Date(2026, 10, 1, 13, 30, 0, 0, time.UTC),
		},
		{
			Source: "greenhouse", SourceJobID: "acme/4002",
			URL: "https://boards.greenhouse.io/acme/jobs/4002", Title: "Backend Developer",
			Company: "acme", Location: "Remote", Description: "Second role",
			PostedAt: time.Date(2026, 9, 20, 12, 0, 0, 0, time.UTC),
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
	if strings.Contains(got[0].Description, "<") || !strings.Contains(got[0].Description, "Build services in Go.") {
		t.Errorf("description not stripped: %q", got[0].Description)
	}
	if n := len(rec.Requests()); n != 1 {
		t.Errorf("requests = %d", n)
	}
}

func TestLeverFetch(t *testing.T) {
	got, _, err := fetch(t, "lever", "acme", map[string]string{
		"api.lever.co/v0/postings/acme?mode=json": "lever_acme.json",
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []job.Posting{
		{
			Source: "lever", SourceJobID: "acme/aaa-111",
			URL: "https://jobs.lever.co/acme/aaa-111", ApplyURL: "https://jobs.lever.co/acme/aaa-111/apply",
			Title: "Platform Engineer", Company: "acme", Location: "Lisbon (remote)",
			Description: "We build platforms.\nRequirements\nGo\nSQL\nPerks\nCoffee\nApply today.",
			PostedAt:    time.UnixMilli(1760000000000).UTC(),
			Salary:      job.Salary{Min: 90000, Max: 120000, Currency: "EUR", Period: "per-year-salary"},
		},
		{
			Source: "lever", SourceJobID: "acme/bbb-222",
			URL: "https://jobs.lever.co/acme/bbb-222", ApplyURL: "https://jobs.lever.co/acme/bbb-222/apply",
			Title: "Designer", Company: "acme", Location: "Madrid",
			Description: "Design things.",
			PostedAt:    time.UnixMilli(1750000000000).UTC(),
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
}

func TestLeverEUSlug(t *testing.T) {
	got, rec, err := fetch(t, "lever", "eu/acme", map[string]string{
		"api.eu.lever.co/v0/postings/acme?mode=json": "lever_acme.json",
	})
	if err != nil {
		t.Fatal(err)
	}
	reqs := rec.Requests()
	if len(reqs) != 1 || reqs[0].URL != "https://api.eu.lever.co/v0/postings/acme?mode=json" {
		t.Errorf("requests = %+v", reqs)
	}
	if got[0].Company != "acme" || got[0].SourceJobID != "eu/acme/aaa-111" {
		t.Errorf("company/id = %q / %q", got[0].Company, got[0].SourceJobID)
	}
}

func TestAshbyFetch(t *testing.T) {
	got, _, err := fetch(t, "ashby", "acme", map[string]string{
		"api.ashbyhq.com/posting-api/job-board/acme?includeCompensation=true": "ashby_acme.json",
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []job.Posting{
		{
			Source: "ashby", SourceJobID: "acme/j-1",
			URL: "https://jobs.ashbyhq.com/acme/j-1", ApplyURL: "https://jobs.ashbyhq.com/acme/j-1/application",
			Title: "Staff Engineer", Company: "acme", Location: "London, Paris, Dublin (remote)",
			Description: "Lead the team.",
			PostedAt:    time.Date(2026, 10, 10, 8, 0, 0, 0, time.UTC),
			Salary:      job.Salary{Text: "$150K - $200K"},
		},
		{
			Source: "ashby", SourceJobID: "acme/j-3",
			URL: "https://jobs.ashbyhq.com/acme/j-3", ApplyURL: "https://jobs.ashbyhq.com/acme/j-3/application",
			Title: "Analyst", Company: "acme", Location: "Rome", Description: "Analyze.",
			PostedAt: time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC),
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
}

func TestMalformedResponses(t *testing.T) {
	routes := map[string]map[string]string{
		"greenhouse": {"boards-api.greenhouse.io/v1/boards/acme/jobs?content=true": "<html>oops</html>"},
		"lever":      {"api.lever.co/v0/postings/acme?mode=json": "[{broken"},
		"ashby":      {"api.ashbyhq.com/posting-api/job-board/acme?includeCompensation=true": "<html>oops</html>"},
	}
	for name, r := range routes {
		if _, _, err := fetch(t, name, "acme", r); err == nil {
			t.Errorf("%s: expected error on malformed response", name)
		}
	}
}

func TestNewUnknownATS(t *testing.T) {
	_, err := New("nope", nil, config.ATSConf{})
	if err == nil || err.Error() != `unknown ats "nope"` {
		t.Errorf("err = %v", err)
	}
}
