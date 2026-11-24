package boards_test

import (
	"context"
	"testing"
	"time"

	"JobParser/internal/config"
	"JobParser/internal/job"
	"JobParser/internal/sources/boards"
	"JobParser/internal/sources/sourcetest"
)

const sobesList = "backend.sobes.tech/api/vacancies?limit=100&skills=Go&workFormats=remote&excludeCountries=RU,UA,BY,US"

func TestSobesFetch(t *testing.T) {
	routes := map[string]string{
		sobesList:                 "sobes_page1.json",
		sobesList + "&after=CUR1": "sobes_page2.json",
	}
	got, rec, err := fetch(t, "sobes", routes, time.Time{})
	want := []job.Posting{
		{Source: "sobes", SourceJobID: "v1", URL: "https://t.me/godevjob/101", Title: "Senior Go Developer",
			Company: "Acme", Location: "Remote (Europe, EMEA)", PostedAt: time.Date(2026, 11, 24, 17, 44, 1, 0, time.UTC),
			Salary: job.Salary{Min: 6000, Max: 8000, Currency: "EUR", Period: "month"}},
		{Source: "sobes", SourceJobID: "v3", URL: "https://t.me/forgoandrust/7", Title: "Go Engineer",
			Location: "Remote (PL)", PostedAt: time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC)},
	}
	check(t, got, want, err)
	if n := len(rec.Requests()); n != 2 {
		t.Fatalf("requests = %d, want 2 (paging ends without a next cursor)", n)
	}
}

func TestSobesFetchStopsAtSince(t *testing.T) {
	routes := map[string]string{sobesList: "sobes_page1.json"}
	since := time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC) // after page 1's oldest createdAt
	got, rec, err := fetch(t, "sobes", routes, since)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || len(rec.Requests()) != 1 {
		t.Fatalf("got %d postings in %d requests, want 1 in 1", len(got), len(rec.Requests()))
	}
}

func TestSobesDetail(t *testing.T) {
	c, _ := sourcetest.Client(t, map[string]string{
		"backend.sobes.tech/api/vacancies/v1": `{"id":"v1","rawPostText":"  Senior Go Developer\nRemote, EU  "}`,
		"backend.sobes.tech/api/vacancies/v2": `{"id":"v2","rawPostText":null}`,
	})
	src, err := boards.New("sobes", c, config.Board{Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	det := src.(interface {
		Detail(context.Context, job.Posting) (job.Posting, error)
	})
	p, err := det.Detail(context.Background(), job.Posting{SourceJobID: "v1"})
	if err != nil || p.Description != "Senior Go Developer\nRemote, EU" {
		t.Fatalf("Detail = %q, %v", p.Description, err)
	}
	if _, err := det.Detail(context.Background(), job.Posting{SourceJobID: "v2"}); err == nil {
		t.Error("empty post text should be an error")
	}
}
