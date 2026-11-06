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

// The search answers with salaries converted to the requested
// salaryCurrency/salaryPeriod (the fixtures carry such EUR/month values), so
// the list must leave Salary empty; Detail fills in the original one.
func TestNoFluffList(t *testing.T) {
	got, rec, err := fetch(t, "nofluffjobs", nfRoutes(), time.Time{})
	want := []job.Posting{
		{Source: "nofluffjobs", SourceJobID: "go-dev-acme-wa", URL: "https://nofluffjobs.com/job/go-dev-acme-wa",
			Title: "Go Developer", Company: "Acme", Location: "Remote (Poland)",
			PostedAt: time.UnixMilli(1793577613000).UTC()},
		{Source: "nofluffjobs", SourceJobID: "go-dev-zed-kr", URL: "https://nofluffjobs.com/job/go-dev-zed-kr",
			Title: "Backend Engineer", Company: "Zed", Location: "Krakow, Gdansk",
			PostedAt: time.UnixMilli(1793577700000).UTC()},
		{Source: "nofluffjobs", SourceJobID: "go-dev-bar", URL: "https://nofluffjobs.com/job/go-dev-bar",
			Title: "Golang Dev", Company: "Bar", Location: "Wroclaw",
			PostedAt: time.UnixMilli(1793577800000).UTC()},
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

func nfDetailer(t *testing.T, body string) (sources.Detailer, *sourcetest.Recorder) {
	t.Helper()
	c, rec := sourcetest.Client(t, map[string]string{"nofluffjobs.com/api/posting/go-dev-acme-wa": body})
	src, err := boards.New("nofluffjobs", c, config.Board{Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	d, ok := src.(sources.Detailer)
	if !ok {
		t.Fatal("not a Detailer")
	}
	return d, rec
}

// convertedSalary is what the search returned for the live GFT posting whose
// detail record states 125–160 PLN per hour (B2B).
var convertedSalary = job.Salary{Min: 4704, Max: 6048, Currency: "EUR", Period: "month (b2b)"}

// TestNoFluffDetail: the detail record's originalSalary replaces any salary
// already on the posting, such as a converted EUR/month figure.
func TestNoFluffDetail(t *testing.T) {
	d, rec := nfDetailer(t, "nofluff_detail.json")
	in := job.Posting{Source: "nofluffjobs", SourceJobID: "go-dev-acme-wa", Title: "Go Developer", Salary: convertedSalary}
	got, err := d.Detail(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	want := in
	want.Description = job.StripHTML("<p>Build <b>Go</b> services</p>") + "\n" + job.StripHTML("<ul><li>3 years of Go</li></ul>")
	want.Salary = job.Salary{Min: 125, Max: 160, Currency: "PLN", Period: "hour (b2b)"}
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

func TestNoFluffDetailSalary(t *testing.T) {
	tests := []struct {
		name, essentials string
		want             job.Salary
	}{
		{"b2b preferred over permanent",
			`{"originalSalary":{"currency":"PLN","disclosedAt":"VISIBLE","types":{` +
				`"permanent":{"period":"Month","range":[16000,20000]},"b2b":{"period":"Month","range":[21000,27000]}}}}`,
			job.Salary{Min: 21000, Max: 27000, Currency: "PLN", Period: "month (b2b)"}},
		{"permanent only",
			`{"originalSalary":{"currency":"EUR","disclosedAt":"VISIBLE","types":{"permanent":{"period":"Year","range":[60000,75000]}}}}`,
			job.Salary{Min: 60000, Max: 75000, Currency: "EUR", Period: "year (permanent)"}},
		{"other types sorted by name",
			`{"originalSalary":{"currency":"PLN","types":{"zlecenie":{"period":"Hour","range":[90,110]},"uod":{"period":"Hour","range":[80,100]}}}}`,
			job.Salary{Min: 80, Max: 100, Currency: "PLN", Period: "hour (uod)"}},
		{"zero range skipped",
			`{"originalSalary":{"currency":"PLN","types":{"b2b":{"period":"Month","range":[0,0]},"permanent":{"period":"Month","range":[15000,18000]}}}}`,
			job.Salary{Min: 15000, Max: 18000, Currency: "PLN", Period: "month (permanent)"}},
		{"not disclosed",
			`{"originalSalary":{"currency":"PLN","disclosedAt":"HIDDEN","types":{"b2b":{"period":"Month","range":[20000,25000]}}}}`,
			job.Salary{}},
		{"no original salary", `{"contract":{"start":"ASAP"}}`, job.Salary{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d, _ := nfDetailer(t, `{"details":{"description":"d"},"requirements":{"description":"r"},"essentials":`+tt.essentials+`}`)
			in := job.Posting{Source: "nofluffjobs", SourceJobID: "go-dev-acme-wa", Salary: convertedSalary}
			got, err := d.Detail(context.Background(), in)
			if err != nil {
				t.Fatal(err)
			}
			if got.Salary != tt.want {
				t.Errorf("salary = %+v, want %+v", got.Salary, tt.want)
			}
		})
	}
}
