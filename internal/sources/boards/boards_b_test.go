package boards_test

import (
	"testing"
	"time"

	"JobParser/internal/job"
)

func TestWorkingNomadsFetch(t *testing.T) {
	got, _, err := fetch(t, "workingnomads", map[string]string{"www.workingnomads.com/api/exposed_jobs/": "workingnomads.json"}, time.Time{})
	want := []job.Posting{{Source: "workingnomads", SourceJobID: "https://www.workingnomads.com/jobs/go-dev-77",
		URL: "https://www.workingnomads.com/jobs/go-dev-77", Title: "Go Developer", Company: "Nomadly",
		Location: "Americas", Description: "Build pipelines", PostedAt: time.Date(2026, 10, 29, 13, 10, 11, 0, time.UTC)}}
	check(t, got, want, err)
}

func TestArbeitnowFetch(t *testing.T) {
	got, rec, err := fetch(t, "arbeitnow", map[string]string{"www.arbeitnow.com/api/job-board-api": "arbeitnow_p1.json"},
		time.Unix(1793576500, 0))
	want := []job.Posting{
		{Source: "arbeitnow", SourceJobID: "go-dev-berlin-1", URL: "https://www.arbeitnow.com/jobs/companies/acme/go-dev-berlin-1",
			Title: "Go Developer", Company: "Acme GmbH", Location: "Berlin (remote)", Description: "Write Go",
			PostedAt: time.Unix(1793577000, 0).UTC()},
		{Source: "arbeitnow", SourceJobID: "qa-munich-2", URL: "https://www.arbeitnow.com/jobs/companies/bolt/qa-munich-2",
			Title: "QA Engineer", Company: "Bolt", Location: "Munich", Description: "Test things",
			PostedAt: time.Unix(1793576000, 0).UTC()},
	}
	check(t, got, want, err)
	if n := len(rec.Requests()); n != 1 {
		t.Errorf("requests = %d, want 1 (oldest item predates since)", n)
	}
}

func TestArbeitnowPaging(t *testing.T) {
	got, rec, err := fetch(t, "arbeitnow", map[string]string{
		"www.arbeitnow.com/api/job-board-api":        "arbeitnow_p1.json",
		"www.arbeitnow.com/api/job-board-api?page=2": "arbeitnow_p2.json",
	}, time.Unix(1750000000, 0))
	if err != nil {
		t.Fatal(err)
	}
	if n := len(rec.Requests()); n != 2 {
		t.Fatalf("requests = %d, want 2 (stop at the item older than since)", n)
	}
	if len(got) != 3 || got[2].SourceJobID != "old-3" {
		t.Errorf("got %+v", got)
	}
}

func TestLandingJobsFetch(t *testing.T) {
	got, _, err := fetch(t, "landingjobs", map[string]string{"landing.jobs/api/v1/jobs": "landingjobs.json"}, time.Time{})
	want := []job.Posting{
		{Source: "landingjobs", SourceJobID: "4455", URL: "https://landing.jobs/at/acme-corp/senior-go-engineer-4455",
			Title: "Senior Go Engineer", Company: "Acme Corp", Location: "Lisbon, Porto (remote)",
			Description: "Lead backend\nGo\nKubernetes", PostedAt: time.Date(2026, 10, 28, 10, 0, 0, 0, time.UTC),
			Salary: job.Salary{Min: 50000, Max: 70000, Currency: "EUR", Period: "year"}},
		{Source: "landingjobs", SourceJobID: "4456", URL: "https://landing.jobs/jobs/4456",
			Title: "Remote Dev", Company: "", Location: "Remote", Description: "Role\nReq\nNice",
			PostedAt: time.Date(2026, 10, 27, 10, 0, 0, 0, time.UTC)},
	}
	check(t, got, want, err)
}

func TestTheMuseFetch(t *testing.T) {
	got, _, err := fetch(t, "themuse", map[string]string{"www.themuse.com/api/public/jobs": "themuse.json"}, time.Time{})
	want := []job.Posting{{Source: "themuse", SourceJobID: "9988", URL: "https://www.themuse.com/jobs/museco/backend-engineer",
		Title: "Backend Engineer", Company: "Muse Co", Location: "New York, NY, Flexible / Remote",
		Description: "Build APIs", PostedAt: time.Date(2026, 10, 26, 15, 30, 0, 0, time.UTC)}}
	check(t, got, want, err)
}

func TestMalformedBoardsB(t *testing.T) {
	for _, name := range []string{"workingnomads", "arbeitnow", "landingjobs", "themuse"} {
		_, _, err := fetch(t, name, map[string]string{
			"www.workingnomads.com/api/exposed_jobs/": "<html>oops</html>", "www.arbeitnow.com/api/job-board-api": "<html>oops</html>",
			"landing.jobs/api/v1/jobs": "<html>oops</html>", "www.themuse.com/api/public/jobs": "<html>oops</html>",
		}, time.Time{})
		if err == nil {
			t.Errorf("%s: want error for HTML body", name)
		}
	}
}
