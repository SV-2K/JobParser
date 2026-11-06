package ats

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"JobParser/internal/config"
	"JobParser/internal/job"
	"JobParser/internal/sources"
	"JobParser/internal/sources/sourcetest"
)

func TestPersonioFetch(t *testing.T) {
	got, _, err := fetch(t, "personio", "acme", map[string]string{
		"acme.jobs.personio.de/xml": "personio_acme.xml",
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []job.Posting{
		{
			Source: "personio", SourceJobID: "acme/7001",
			URL: "https://acme.jobs.personio.de/job/7001", Title: "Go Developer",
			Company: "acme", Location: "Munich",
			Description: "Your tasks\n" + job.StripHTML("<p>Write <b>Go</b> code.</p>") +
				"\nYour profile\n" + job.StripHTML("<ul><li>5 years</li></ul>"),
			PostedAt: time.Date(2026, 10, 5, 9, 15, 0, 0, time.UTC),
		},
		{
			Source: "personio", SourceJobID: "acme/7002",
			URL: "https://acme.jobs.personio.de/job/7002", Title: "QA Engineer",
			Company: "acme", Location: "Berlin",
			PostedAt: time.Date(2026, 9, 1, 10, 0, 0, 0, time.UTC),
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
	if strings.Contains(got[0].Description, "<") {
		t.Errorf("description not stripped: %q", got[0].Description)
	}
}

func TestPersonioMalformed(t *testing.T) {
	_, _, err := fetch(t, "personio", "acme", map[string]string{"acme.jobs.personio.de/xml": "<workzag-jobs><position>"})
	if err == nil {
		t.Fatal("want error")
	}
}

func TestBreezyFetchAndDetail(t *testing.T) {
	c, rec := sourcetest.Client(t, map[string]string{
		"acme.breezy.hr/json":               "breezy_acme.json",
		"acme.breezy.hr/p/b1-data-engineer": "breezy_detail.html",
	})
	src, err := New("breezy", c, config.ATSConf{})
	if err != nil {
		t.Fatal(err)
	}
	got, err := src.FetchCompany(context.Background(), "acme")
	if err != nil {
		t.Fatal(err)
	}
	want := []job.Posting{
		{
			Source: "breezy", SourceJobID: "acme/b1",
			URL: "https://acme.breezy.hr/p/b1-data-engineer", Title: "Data Engineer",
			Company: "Acme GmbH", Location: "Vienna, Austria (remote)",
			PostedAt: time.Date(2026, 10, 3, 8, 0, 0, 0, time.UTC),
			Salary:   job.Salary{Text: "EUR 70k - 90k"},
		},
		{
			Source: "breezy", SourceJobID: "acme/b2",
			URL: "https://acme.breezy.hr/p/b2-office-manager", Title: "Office Manager",
			Company: "Acme GmbH", Location: "Graz, Austria",
			PostedAt: time.Date(2026, 9, 2, 8, 0, 0, 0, time.UTC),
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}

	d, ok := src.(sources.Detailer)
	if !ok {
		t.Fatal("breezy is not a Detailer")
	}
	detailed, err := d.Detail(context.Background(), got[0])
	if err != nil {
		t.Fatal(err)
	}
	wantDetail := got[0]
	wantDetail.Description = job.StripHTML("<html><body><h1>Data Engineer</h1><div class=\"description\"><p>Build <b>pipelines</b>.</p></div></body></html>")
	if !reflect.DeepEqual(detailed, wantDetail) {
		t.Errorf("detail got %+v\nwant %+v", detailed, wantDetail)
	}
	if !strings.Contains(detailed.Description, "Build pipelines.") || strings.Contains(detailed.Description, "<") {
		t.Errorf("description = %q", detailed.Description)
	}
	if n := len(rec.Requests()); n != 2 {
		t.Errorf("requests = %d", n)
	}
}

func TestBreezyMalformed(t *testing.T) {
	_, _, err := fetch(t, "breezy", "acme", map[string]string{"acme.breezy.hr/json": "[oops"})
	if err == nil {
		t.Fatal("want error")
	}
}

const workdayHost = "acme.wd3.myworkdayjobs.com"

func TestWorkdayListPaging(t *testing.T) {
	c, rec := sourcetest.Client(t, map[string]string{
		workdayHost + "/wday/cxs/acme/Careers/jobs": "workday_list.json",
	})
	src, err := New("workday", c, config.ATSConf{SearchText: "golang"})
	if err != nil {
		t.Fatal(err)
	}
	got, err := src.FetchCompany(context.Background(), workdayHost+"/Careers")
	if err != nil {
		t.Fatal(err)
	}
	one := job.Posting{
		Source: "workday", SourceJobID: workdayHost + "/Careers/job/Berlin/Software-Engineer_R1",
		URL:   "https://" + workdayHost + "/Careers/job/Berlin/Software-Engineer_R1",
		Title: "Software Engineer", Company: "acme", Location: "Berlin, Germany",
	}
	// The fixture serves the same page for every offset, so it appears once per page.
	if want := []job.Posting{one, one}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
	reqs := rec.Requests()
	if len(reqs) != 2 {
		t.Fatalf("requests = %d, want 2", len(reqs))
	}
	for i, r := range reqs {
		if r.Method != "POST" || r.URL != "https://"+workdayHost+"/wday/cxs/acme/Careers/jobs" {
			t.Errorf("request %d = %+v", i, r)
		}
	}
	if want := `{"appliedFacets":{},"limit":20,"offset":0,"searchText":"golang"}`; reqs[0].Body != want {
		t.Errorf("first body = %s", reqs[0].Body)
	}
	if !strings.Contains(reqs[1].Body, `"offset":20`) {
		t.Errorf("second body = %s", reqs[1].Body)
	}
}

func TestWorkdayDetail(t *testing.T) {
	c, rec := sourcetest.Client(t, map[string]string{
		workdayHost + "/wday/cxs/acme/Careers/job/Berlin/Software-Engineer_R1": "workday_detail.json",
	})
	src, err := New("workday", c, config.ATSConf{})
	if err != nil {
		t.Fatal(err)
	}
	d, ok := src.(sources.Detailer)
	if !ok {
		t.Fatal("workday is not a Detailer")
	}
	in := job.Posting{
		Source: "workday", SourceJobID: workdayHost + "/Careers/job/Berlin/Software-Engineer_R1",
		URL: "https://" + workdayHost + "/Careers/job/Berlin/Software-Engineer_R1", Title: "Software Engineer",
		Location: "3 Locations", // the list endpoint only counts multiple locations
	}
	got, err := d.Detail(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	want := in
	want.Location = "Germany, Berlin; Germany, Remote; Poland, Warsaw"
	want.Description = job.StripHTML("<p>Ship <b>code</b>.</p>")
	want.PostedAt = time.Date(2026, 10, 8, 0, 0, 0, 0, time.UTC)
	want.URL = "https://acme.wd3.myworkdayjobs.com/en-US/Careers/job/Berlin/Software-Engineer_R1"
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
	if reqs := rec.Requests(); len(reqs) != 1 || reqs[0].Method != "GET" {
		t.Errorf("requests = %+v", reqs)
	}
}

func TestWorkdayDetailKeepsListLocation(t *testing.T) {
	c, _ := sourcetest.Client(t, map[string]string{
		workdayHost + "/wday/cxs/acme/Careers/job/Berlin/Software-Engineer_R1": `{"jobPostingInfo":{"jobDescription":"x"}}`,
	})
	src, err := New("workday", c, config.ATSConf{})
	if err != nil {
		t.Fatal(err)
	}
	got, err := src.(sources.Detailer).Detail(context.Background(), job.Posting{
		SourceJobID: workdayHost + "/Careers/job/Berlin/Software-Engineer_R1", Location: "Berlin, Germany",
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.Location != "Berlin, Germany" {
		t.Errorf("Location = %q, want the list location kept", got.Location)
	}
}

func TestWorkdayBadSlug(t *testing.T) {
	_, rec, err := fetch(t, "workday", "acme", map[string]string{})
	if err == nil {
		t.Fatal("want error")
	}
	if len(rec.Requests()) != 0 {
		t.Errorf("unexpected requests: %+v", rec.Requests())
	}
}
