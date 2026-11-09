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

const (
	gpArango = "https://www.golangprojects.com/golang-go-job-gkg-Remote-Golang-Kubernetes-Engineer-Arango-remotework.html"
	gpLunar  = "https://www.golangprojects.com/golang-go-job-gkb-Data-Platform-Engineer-Copenhagen-Lunar.html"
	gpWizard = "https://www.golangprojects.com/golang-go-job-zzz-Go-wizard.html"
)

// The feed titles read "Title @ Company" and each description starts with
// "Location - ". An item in any other shape stays free text, whole.
func TestGolangProjectsFetch(t *testing.T) {
	got, _, err := fetch(t, "golangprojects", map[string]string{"www.golangprojects.com/rss.xml": "golangprojects_feed.xml"}, time.Time{})
	want := []job.Posting{
		{Source: "golangprojects", SourceJobID: gpArango, URL: gpArango, Title: "Golang/Kubernetes Engineer", Company: "Arango",
			Location:    "Remote",
			Description: "Arango delivers a unified, natively multimodel contextual data platform.\nThe Arango Contextual Data Platform connects..."},
		{Source: "golangprojects", SourceJobID: gpLunar, URL: gpLunar, Title: "Data Platform Engineer", Company: "Lunar",
			Location: "Copenhagen, Denmark", Description: "Banking hasn't changed much in decades."},
		{Source: "golangprojects", SourceJobID: gpWizard, URL: gpWizard, Title: "Go wizard wanted",
			Description: "We build things - fast.", FreeText: true},
	}
	check(t, got, want, err)
}

func gpDetailer(t *testing.T, page string) (sources.Detailer, *sourcetest.Recorder) {
	t.Helper()
	c, rec := sourcetest.Client(t, map[string]string{strings.TrimPrefix(gpArango, "https://"): page})
	src, err := boards.New("golangprojects", c, config.Board{Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	d, ok := src.(sources.Detailer)
	if !ok {
		t.Fatal("not a Detailer")
	}
	return d, rec
}

func arangoPosting() job.Posting {
	return job.Posting{Source: "golangprojects", SourceJobID: gpArango, URL: gpArango,
		Title: "Golang/Kubernetes Engineer", Company: "Arango", Location: "Remote", Description: "Arango delivers..."}
}

// TestGolangProjectsDetailRemote: the feed only says "Remote"; the page says
// where a remote job may be done and carries the full description.
func TestGolangProjectsDetailRemote(t *testing.T) {
	d, rec := gpDetailer(t, "golangprojects_remote_us.html")
	got, err := d.Detail(context.Background(), arangoPosting())
	if err != nil {
		t.Fatal(err)
	}
	if got.Location != "Remote › 100% remote position (in the US)" {
		t.Errorf("Location = %q", got.Location)
	}
	for _, s := range []string{"Only candidates in the USA will be considered", "U.S. citizenship is required", "Key Qualifications"} {
		if !strings.Contains(got.Description, s) {
			t.Errorf("description lacks %q:\n%s", s, got.Description)
		}
	}
	if strings.Contains(got.Description, "<br>") || strings.Contains(got.Description, "&lt;") {
		t.Errorf("description keeps markup:\n%s", got.Description)
	}
	if got.Title != "Golang/Kubernetes Engineer" || got.Company != "Arango" || got.URL != gpArango || got.FreeText {
		t.Errorf("identity changed: %+v", got)
	}
	if r := rec.Requests(); len(r) != 1 || r[0].Method != "GET" || r[0].URL != gpArango {
		t.Errorf("requests = %+v", r)
	}
}

func TestGolangProjectsDetailCity(t *testing.T) {
	d, _ := gpDetailer(t, "golangprojects_city.html")
	got, err := d.Detail(context.Background(), arangoPosting())
	if err != nil {
		t.Fatal(err)
	}
	if got.Location != "United Kingdom › London" {
		t.Errorf("Location = %q", got.Location)
	}
}

// gpUndatedPage is a live page layout without a "(Posted …)" date: the
// breadcrumb ends at the next line break.
const gpUndatedPage = `<html><body><span itemscope itemtype="https://schema.org/BreadcrumbList">
<h2><span itemprop="itemListElement" itemscope itemtype="https://schema.org/ListItem">
<span itemprop="name">Senior Backend Engineer - Build AI Agents</span><meta itemprop="position" content="2" /></span>&nbsp;at Salesforge</h2>
<span itemprop="itemListElement" itemscope itemtype="https://schema.org/ListItem">
<a itemprop="item" href="/golang-remote-jobs.html"><span itemprop="name">Remote</span></a><meta itemprop="position" content="1" /></span>&nbsp;› 🇪🇺 100% remote position (in European timezone)</span>

<br><br>
Please mention that you found the job at Golangprojects.com
<br><br><b>Job description</b><br>Most sales tools (Posted to many boards).
</body></html>`

func TestGolangProjectsDetailUndated(t *testing.T) {
	d, _ := gpDetailer(t, gpUndatedPage)
	got, err := d.Detail(context.Background(), arangoPosting())
	if err != nil {
		t.Fatal(err)
	}
	if got.Location != "Remote › 100% remote position (in European timezone)" {
		t.Errorf("Location = %q", got.Location)
	}
}

// A free-text item takes its title and company from the page.
func TestGolangProjectsDetailFreeText(t *testing.T) {
	d, _ := gpDetailer(t, "golangprojects_remote_us.html")
	in := job.Posting{Source: "golangprojects", SourceJobID: gpArango, URL: gpArango, Title: "Go wizard wanted", FreeText: true}
	got, err := d.Detail(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != "Golang/Kubernetes Engineer" || got.Company != "Arango" || got.FreeText {
		t.Errorf("got title %q company %q free_text %v", got.Title, got.Company, got.FreeText)
	}
}

func TestGolangProjectsDetailWithoutJobData(t *testing.T) {
	d, _ := gpDetailer(t, "<html><body>This job has been removed.</body></html>")
	in := arangoPosting()
	got, err := d.Detail(context.Background(), in)
	if err == nil {
		t.Fatal("want an error for a page without job data")
	}
	if got != in {
		t.Errorf("posting changed on error: %+v", got)
	}
}
