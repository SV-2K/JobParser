package ats

import (
	"context"
	"reflect"
	"testing"
	"time"

	"JobParser/internal/config"
	"JobParser/internal/job"
	"JobParser/internal/sources"
	"JobParser/internal/sources/sourcetest"
)

func TestWorkableFetch(t *testing.T) {
	got, _, err := fetch(t, "workable", "acme", map[string]string{
		"apply.workable.com/api/v1/widget/accounts/acme?details=true": "workable_acme.json",
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []job.Posting{
		{
			Source: "workable", SourceJobID: "acme/AB12CD",
			URL: "https://apply.workable.com/acme/j/AB12CD/", Title: "Go Developer",
			Company: "Acme Workable Inc", Location: "Warsaw, Poland (remote)",
			Description: job.StripHTML("<p>Write <b>Go</b> code.</p>"),
			PostedAt:    time.Date(2026, 10, 5, 0, 0, 0, 0, time.UTC),
		},
		{
			Source: "workable", SourceJobID: "acme/EF34GH",
			URL: "https://apply.workable.com/acme/j/EF34GH/", Title: "Support Agent",
			Company: "Acme Workable Inc", Location: "Spain", Description: "Help users",
			PostedAt: time.Date(2026, 9, 15, 0, 0, 0, 0, time.UTC),
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
}

func TestSmartRecruitersListPaging(t *testing.T) {
	got, rec, err := fetch(t, "smartrecruiters", "BoschGroup", map[string]string{
		"api.smartrecruiters.com/v1/companies/BoschGroup/postings?limit=100&offset=0":   "smartrecruiters_p1.json",
		"api.smartrecruiters.com/v1/companies/BoschGroup/postings?limit=100&offset=100": "smartrecruiters_p2.json",
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []job.Posting{
		{
			Source: "smartrecruiters", SourceJobID: "BoschGroup/743999-one",
			URL: "https://jobs.smartrecruiters.com/BoschGroup/743999-one", Title: "Software Engineer",
			Company: "Bosch Group", Location: "Stuttgart, de (remote)",
			PostedAt: time.Date(2026, 10, 11, 9, 30, 0, 0, time.UTC),
		},
		{
			Source: "smartrecruiters", SourceJobID: "BoschGroup/743998-two",
			URL: "https://jobs.smartrecruiters.com/BoschGroup/743998-two", Title: "Data Analyst",
			Company: "Bosch Group", Location: "fr",
			PostedAt: time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC),
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
	if n := len(rec.Requests()); n != 2 {
		t.Errorf("requests = %d, want 2", n)
	}
}

func TestSmartRecruitersDetail(t *testing.T) {
	c, rec := sourcetest.Client(t, map[string]string{
		"api.smartrecruiters.com/v1/companies/BoschGroup/postings/743999-one": "smartrecruiters_detail.json",
	})
	src, err := New("smartrecruiters", c, config.ATSConf{})
	if err != nil {
		t.Fatal(err)
	}
	d, ok := src.(sources.Detailer)
	if !ok {
		t.Fatal("smartrecruiters is not a Detailer")
	}
	in := job.Posting{Source: "smartrecruiters", SourceJobID: "BoschGroup/743999-one", URL: "https://jobs.smartrecruiters.com/BoschGroup/743999-one", Title: "Software Engineer"}
	got, err := d.Detail(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	want := in
	want.Description = "Build things.\nGo"
	want.URL = "https://jobs.smartrecruiters.com/BoschGroup/743999-one-software-engineer"
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
	if n := len(rec.Requests()); n != 1 {
		t.Errorf("requests = %d", n)
	}
}

func TestRecruiteeFetch(t *testing.T) {
	got, _, err := fetch(t, "recruitee", "acme", map[string]string{
		"acme.recruitee.com/api/offers/": "recruitee_acme.json",
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []job.Posting{
		{
			Source: "recruitee", SourceJobID: "acme/555",
			URL: "https://acme.recruitee.com/o/backend-engineer", ApplyURL: "https://acme.recruitee.com/o/backend-engineer/c/new",
			Title: "Backend Engineer", Company: "Acme BV", Location: "Amsterdam, Netherlands (remote)",
			Description: job.StripHTML("<p>Do <i>backend</i>.</p>") + "\n" + job.StripHTML("<p>Know Go.</p>"),
			PostedAt:    time.Date(2026, 10, 2, 14, 15, 16, 0, time.UTC),
			Salary:      job.Salary{Min: 60000, Max: 80000, Currency: "EUR", Period: "year"},
		},
		{
			Source: "recruitee", SourceJobID: "acme/556",
			URL: "https://acme.recruitee.com/o/office-manager", ApplyURL: "https://acme.recruitee.com/o/office-manager/c/new",
			Title: "Office Manager", Company: "Acme BV", Location: "Utrecht", Description: "Run office",
			PostedAt: time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC),
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
}

// TestRecruiteeStringSalaries: string, null and empty salary values must not
// fail the company; a non-numeric string is kept as Text, never a number.
func TestRecruiteeStringSalaries(t *testing.T) {
	got, _, err := fetch(t, "recruitee", "makers", map[string]string{
		"makers.recruitee.com/api/offers/": "recruitee_strings.json",
	})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]job.Salary{
		"makers/701": {Min: 55000, Max: 75000, Currency: "EUR", Period: "year"},
		"makers/702": {},
		"makers/703": {},
		"makers/704": {Currency: "EUR", Period: "year", Text: "Competitive"},
		"makers/705": {},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d postings, want %d", len(got), len(want))
	}
	for _, p := range got {
		if w, ok := want[p.SourceJobID]; !ok || p.Salary != w {
			t.Errorf("%s: salary = %+v, want %+v", p.SourceJobID, p.Salary, w)
		}
	}
}

func TestMalformedResponsesB(t *testing.T) {
	routes := map[string]map[string]string{
		"workable":        {"apply.workable.com/api/v1/widget/accounts/acme?details=true": "<html>oops</html>"},
		"smartrecruiters": {"api.smartrecruiters.com/v1/companies/acme/postings?limit=100&offset=0": "<html>oops</html>"},
		"recruitee":       {"acme.recruitee.com/api/offers/": "<html>oops</html>"},
	}
	for name, r := range routes {
		if _, _, err := fetch(t, name, "acme", r); err == nil {
			t.Errorf("%s: expected error on malformed response", name)
		}
	}
}
