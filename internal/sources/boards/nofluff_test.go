package boards_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"JobParser/internal/config"
	"JobParser/internal/job"
	"JobParser/internal/sources"
	"JobParser/internal/sources/boards"
	"JobParser/internal/sources/sourcetest"
)

const nfBase = "nofluffjobs.com/api/search/posting?page=%d&salaryCurrency=EUR&salaryPeriod=month&region=pl&language=en-GB"

func nfRoutes() map[string]string {
	return map[string]string{
		strings.Replace(nfBase, "%d", "1", 1): "nofluff_p1.json",
		strings.Replace(nfBase, "%d", "2", 1): "nofluff_p2.json",
	}
}

func TestNoFluffList(t *testing.T) {
	got, rec, err := fetch(t, "nofluffjobs", nfRoutes(), time.Time{})
	want := []job.Posting{
		{Source: "nofluffjobs", SourceJobID: "go-dev-acme-wa", URL: "https://nofluffjobs.com/job/go-dev-acme-wa",
			Title: "Go Developer", Company: "Acme", Location: "Remote (Poland)",
			PostedAt: time.UnixMilli(1793577613000).UTC(),
			Salary:   job.Salary{Min: 5000, Max: 7000, Currency: "EUR", Period: "month (b2b)"}},
		{Source: "nofluffjobs", SourceJobID: "go-dev-zed-kr", URL: "https://nofluffjobs.com/job/go-dev-zed-kr",
			Title: "Backend Engineer", Company: "Zed", Location: "Krakow, Gdansk",
			PostedAt: time.UnixMilli(1793577700000).UTC()},
		{Source: "nofluffjobs", SourceJobID: "go-dev-bar", URL: "https://nofluffjobs.com/job/go-dev-bar",
			Title: "Golang Dev", Company: "Bar", Location: "Wroclaw",
			PostedAt: time.UnixMilli(1793577800000).UTC(),
			Salary:   job.Salary{Min: 4000, Max: 5000, Currency: "PLN", Period: "month"}},
	}
	check(t, got, want, err)
	reqs := rec.Requests()
	if len(reqs) != 2 {
		t.Fatalf("requests = %d, want 2", len(reqs))
	}
	for i, r := range reqs {
		if r.Method != "POST" || !strings.Contains(r.Body, `"requirement":["Go"]`) {
			t.Errorf("request %d: %s %s", i, r.Method, r.Body)
		}
	}
	if !strings.Contains(reqs[1].Body, `"page":2`) {
		t.Errorf("page 2 body = %s", reqs[1].Body)
	}
}

func TestNoFluffMalformed(t *testing.T) {
	_, _, err := fetch(t, "nofluffjobs", map[string]string{"nofluffjobs.com/api/search/posting": "<html>oops</html>"}, time.Time{})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestNoFluffDetail(t *testing.T) {
	c, rec := sourcetest.Client(t, map[string]string{"nofluffjobs.com/api/posting/go-dev-acme-wa": "nofluff_detail.json"})
	src, err := boards.New("nofluffjobs", c, config.Board{Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	d, ok := src.(sources.Detailer)
	if !ok {
		t.Fatal("not a Detailer")
	}
	in := job.Posting{Source: "nofluffjobs", SourceJobID: "go-dev-acme-wa", Title: "Go Developer"}
	got, err := d.Detail(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	want := in
	want.Description = job.StripHTML("<p>Build <b>Go</b> services</p>") + "\n" + job.StripHTML("<ul><li>3 years of Go</li></ul>")
	if got != want {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
	if !strings.Contains(got.Description, "Build Go services") || !strings.Contains(got.Description, "3 years of Go") {
		t.Errorf("description = %q", got.Description)
	}
	if r := rec.Requests(); len(r) != 1 || r[0].Method != "GET" {
		t.Errorf("requests = %+v", r)
	}
}
