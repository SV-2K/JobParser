package scan

import (
	"slices"
	"testing"

	"JobParser/internal/filter"
	"JobParser/internal/job"
)

func locatedPosting(id, title, location string) job.Posting {
	p := posting("remoteok", id, title)
	p.Location = location
	return p
}

func TestRunFiltersExcludedLocations(t *testing.T) {
	s := newStore(t)
	r := &fakeRater{}
	det := &fakeDetailer{}
	b := detailSource{&fakeSource{name: "remoteok", postings: []job.Posting{
		locatedPosting("1", "Go Engineer", "Kyiv, Ukraine"), locatedPosting("2", "Go Developer", "Berlin")}}, det}
	d := newDeps(s, r, b)
	d.Location = filter.NewLocation([]string{"Ukraine", "Kyiv"})
	if sum := run(t, d); sum != (Summary{Fetched: 2, New: 2, Filtered: 1, Rated: 1}) {
		t.Errorf("summary = %+v", sum)
	}
	if got := r.Titles(); !slices.Equal(got, []string{"Go Developer"}) {
		t.Errorf("rated = %v, want only the Berlin job", got)
	}
	if got := det.IDs(); !slices.Equal(got, []string{"2"}) {
		t.Errorf("detailed = %v, want only the Berlin job", got)
	}
	if _, ok := jobs(t, s)["Go Engineer"]; ok {
		t.Error("Kyiv job is listed")
	}
}

// A board that reveals the location only in a posting's detail is still filtered.
func TestRunFiltersLocationFromDetail(t *testing.T) {
	s := newStore(t)
	r := &fakeRater{}
	b := detailSource{&fakeSource{name: "remoteok", postings: []job.Posting{locatedPosting("1", "Go Engineer", "")}},
		&fakeDetailer{location: "Lviv, Ukraine"}}
	d := newDeps(s, r, b)
	d.Location = filter.NewLocation([]string{"Ukraine"})
	if sum := run(t, d); sum != (Summary{Fetched: 1, New: 1, Filtered: 1}) {
		t.Errorf("summary = %+v", sum)
	}
	if len(r.Titles()) != 0 || len(jobs(t, s)) != 0 {
		t.Errorf("rated = %v, listed = %v; want none", r.Titles(), jobs(t, s))
	}
}

// Free-text sources (Hacker News, RSS) carry no location field: the place is
// in the title, so the title is checked instead.
func TestRunFiltersLocationInTitleWhenNoLocation(t *testing.T) {
	s := newStore(t)
	r := &fakeRater{}
	hn := locatedPosting("1", "Acme | Kyiv, Ukraine | REMOTE | Golang engineer", "")
	hn.FreeText = true
	rss := locatedPosting("2", "Senior Go Developer (Lviv)", "")
	keep := locatedPosting("3", "Acme | Remote (EU) | Golang engineer", "")
	keep.FreeText = true
	b := &fakeSource{name: "remoteok", postings: []job.Posting{hn, rss, keep}}
	d := newDeps(s, r, b)
	d.Location = filter.NewLocation([]string{"Ukraine", "Kyiv", "Lviv"})
	if sum := run(t, d); sum.Filtered != 2 || sum.Rated != 1 {
		t.Errorf("summary = %+v, want 2 filtered and 1 rated", sum)
	}
	if got := r.Titles(); !slices.Equal(got, []string{keep.Title}) {
		t.Errorf("rated = %v, want only the EU job", got)
	}
}

// A posting with a location is judged by it, not by its title.
func TestRunLocationWinsOverTitle(t *testing.T) {
	s := newStore(t)
	r := &fakeRater{}
	b := &fakeSource{name: "remoteok", postings: []job.Posting{locatedPosting("1", "Go Engineer, Kyiv team", "Berlin")}}
	d := newDeps(s, r, b)
	d.Location = filter.NewLocation([]string{"Kyiv"})
	if sum := run(t, d); sum.Filtered != 0 || sum.Rated != 1 {
		t.Errorf("summary = %+v, want the Berlin job rated", sum)
	}
}
