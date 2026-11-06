package boards_test

import (
	"strings"
	"testing"
	"time"

	"JobParser/internal/job"
)

const (
	hnList = "hn.algolia.com/api/v1/search_by_date"
	hnComm = "hn.algolia.com/api/v1/search"
	hnTwo  = `{"hits":[
	  {"objectID":"111","title":"Ask HN: Who wants to be hired? (November 2026)"},
	  {"objectID":"222","title":"Ask HN: Who is hiring? (November 2026)"}]}`
)

func TestHackerNewsPicksHiringThread(t *testing.T) {
	_, rec, err := fetch(t, "hackernews", map[string]string{
		hnList: hnTwo, hnComm: `{"hits":[],"nbPages":0}`}, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	reqs := rec.Requests()
	if len(reqs) != 2 || !strings.Contains(reqs[1].URL, "tags=comment,story_222") {
		t.Errorf("requests = %+v", reqs)
	}
}

func TestHackerNewsComments(t *testing.T) {
	long := strings.Repeat("é", 130)
	comments := `{"nbPages":1,"hits":[
	  {"objectID":"901","parent_id":222,"story_id":222,"created_at_i":1793577613,
	   "comment_text":"Acme | Go Engineer | Remote<p>Build <a href=\"https://acme.example\">things</a> &amp; more"},
	  {"objectID":"902","parent_id":901,"story_id":222,"created_at_i":1793577700,"comment_text":"a reply"},
	  {"objectID":"903","parent_id":222,"story_id":222,"created_at_i":1793577800,"comment_text":""},
	  {"objectID":"904","parent_id":222,"story_id":222,"created_at_i":1793577900,"comment_text":"` + long + `"}]}`
	got, _, err := fetch(t, "hackernews", map[string]string{hnList: hnTwo, hnComm: comments}, time.Time{})
	want := []job.Posting{
		{Source: "hackernews", SourceJobID: "901", URL: "https://news.ycombinator.com/item?id=901",
			Title:       "Acme | Go Engineer | Remote",
			Description: "Acme | Go Engineer | Remote\nBuild things (https://acme.example) & more",
			PostedAt:    time.Unix(1793577613, 0).UTC(), FreeText: true},
		{Source: "hackernews", SourceJobID: "904", URL: "https://news.ycombinator.com/item?id=904",
			Title: strings.Repeat("é", 120), Description: long,
			PostedAt: time.Unix(1793577900, 0).UTC(), FreeText: true},
	}
	check(t, got, want, err)
}

func TestHackerNewsPaging(t *testing.T) {
	_, rec, err := fetch(t, "hackernews", map[string]string{
		hnList: hnTwo, hnComm: `{"hits":[],"nbPages":2}`}, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	reqs := rec.Requests()
	if len(reqs) != 3 || !strings.HasSuffix(reqs[1].URL, "page=0") || !strings.HasSuffix(reqs[2].URL, "page=1") {
		t.Errorf("requests = %+v", reqs)
	}
}

func TestHackerNewsNoThread(t *testing.T) {
	_, _, err := fetch(t, "hackernews", map[string]string{
		hnList: `{"hits":[{"objectID":"1","title":"Ask HN: Who wants to be hired?"}]}`}, time.Time{})
	if err == nil {
		t.Error("want error when no hiring thread")
	}
}

func TestHackerNewsMalformed(t *testing.T) {
	_, _, err := fetch(t, "hackernews", map[string]string{hnList: "<html>oops</html>"}, time.Time{})
	if err == nil {
		t.Error("want error for HTML body")
	}
	_, _, err = fetch(t, "hackernews", map[string]string{hnList: hnTwo, hnComm: "<html>oops</html>"}, time.Time{})
	if err == nil {
		t.Error("want error for HTML comments body")
	}
}
