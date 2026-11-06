package boards

import (
	"context"
	"reflect"
	"testing"
	"time"

	"JobParser/internal/config"
	"JobParser/internal/job"
	"JobParser/internal/sources/sourcetest"
)

const (
	testFeedURL = "https://jobspresso.co/feed/?post_type=job_listing"
	testRoute   = "jobspresso.co/feed/?post_type=job_listing"
)

func fetchFeed(t *testing.T, format string, routes map[string]string) ([]job.Posting, error) {
	t.Helper()
	c, _ := sourcetest.Client(t, routes)
	src := NewRSS(config.Feed{Name: "jobspresso", URL: testFeedURL, TitleFormat: format}, c)
	if src.Name() != "jobspresso" {
		t.Fatalf("Name() = %q", src.Name())
	}
	return src.Fetch(context.Background(), time.Time{})
}

func TestRSSCompanyTitle(t *testing.T) {
	got, err := fetchFeed(t, "company: title", map[string]string{testRoute: "feed.xml"})
	if err != nil {
		t.Fatal(err)
	}
	want := []job.Posting{
		{
			Source:      "jobspresso",
			SourceJobID: "guid-111",
			URL:         "https://jobspresso.co/job/senior-go-engineer/",
			Title:       "Senior Go Engineer",
			Company:     "Brightcart",
			Description: "Build payments in Go.",
			PostedAt:    time.Date(2026, 11, 2, 10, 0, 0, 0, time.UTC),
		},
		{
			Source:      "jobspresso",
			SourceJobID: "https://jobspresso.co/job/platform-lead/",
			URL:         "https://jobspresso.co/job/platform-lead/",
			Title:       "Remote Platform Lead",
			Description: "Lead the platform team.",
			PostedAt:    time.Date(2026, 11, 3, 8, 30, 0, 0, time.UTC),
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

func TestRSSFreeText(t *testing.T) {
	got, err := fetchFeed(t, "free_text", map[string]string{testRoute: "feed.xml"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d postings", len(got))
	}
	for _, p := range got {
		if !p.FreeText || p.Company != "" {
			t.Errorf("FreeText/Company wrong: %+v", p)
		}
	}
	if got[0].Title != "Brightcart: Senior Go Engineer" {
		t.Errorf("Title = %q", got[0].Title)
	}
}

func TestRSSPlainTitle(t *testing.T) {
	got, err := fetchFeed(t, "", map[string]string{testRoute: "feed.xml"})
	if err != nil {
		t.Fatal(err)
	}
	if got[0].Title != "Brightcart: Senior Go Engineer" || got[0].FreeText || got[0].Company != "" {
		t.Errorf("unexpected: %+v", got[0])
	}
}

func TestRSSBadXML(t *testing.T) {
	_, err := fetchFeed(t, "", map[string]string{testRoute: "<html><body>502 Bad Gateway</body></html>"})
	if err == nil {
		t.Fatal("expected error for HTML body")
	}
}
