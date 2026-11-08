package web

import (
	"cmp"
	"net/url"
	"slices"
	"strings"

	"JobParser/internal/store"
)

// sortColumns are the sortable table columns in display order; dir is the
// direction of the first click on a column.
var sortColumns = []struct{ key, label, dir string }{
	{"score", "Score", "desc"}, {"title", "Job", "asc"}, {"company", "Company", "asc"},
	{"location", "Location", "asc"}, {"salary", "Salary", "desc"}, {"posted", "Posted", "desc"},
	{"source", "Found on", "asc"}, {"status", "Status", "asc"},
}

// defaultDir returns the first-click direction of column key, or "" if key is
// not a sortable column.
func defaultDir(key string) string {
	for _, c := range sortColumns {
		if c.key == key {
			return c.dir
		}
	}
	return ""
}

// columnView is one table header cell.
type columnView struct {
	Label, URL string
	Arrow      string // ▼ or ▲ on the sorted column, ⇅ on the others
	AriaSort   string // "ascending" or "descending" on the sorted column
	Active     bool
}

// columns returns the header cells. A header links to the current page sorted
// by its column: the other direction when it is already sorted, else its
// first-click direction. The filters are kept.
func (q query) columns() []columnView {
	out := make([]columnView, 0, len(sortColumns))
	for _, c := range sortColumns {
		cv := columnView{Label: c.label, Arrow: "⇅"}
		dir := c.dir
		if c.key == q.Sort {
			cv.Active = true
			cv.Arrow, cv.AriaSort = "▼", "descending"
			dir = "asc"
			if q.Dir == "asc" {
				cv.Arrow, cv.AriaSort = "▲", "ascending"
				dir = "desc"
			}
		}
		cv.URL = q.link(c.key, dir)
		out = append(out, cv)
	}
	return out
}

// link returns "/" with the current filters and the given sort.
func (q query) link(sortKey, dir string) string {
	v := url.Values{}
	set := func(k, val string) {
		if val != "" {
			v.Set(k, val)
		}
	}
	set("q", q.Q)
	set("company", q.Company)
	set("posted_from", q.PostedFrom)
	set("posted_to", q.PostedTo)
	set("min_score", q.MinScore)
	if q.Skipped {
		v.Set("skipped", "1")
	}
	v["status"] = slices.Clone(q.Statuses)
	v.Set("sort", sortKey)
	v.Set("dir", dir)
	return "/?" + v.Encode()
}

// sorter orders rows by one column. Rows in a lower group always come first,
// whichever the direction (this keeps empty and unrated cells last); fixed
// orders rows inside a group regardless of direction; cmp is the ascending
// order that the direction flips.
type sorter struct {
	group func(rowView) int
	fixed func(a, b rowView) int
	cmp   func(a, b rowView) int
}

var sorters = map[string]sorter{
	"score":    {group: func(r rowView) int { return r.Rank }, cmp: func(a, b rowView) int { return cmp.Compare(a.ScoreNum, b.ScoreNum) }},
	"title":    textSorter(func(r rowView) string { return r.Title }),
	"company":  textSorter(func(r rowView) string { return r.Company }),
	"location": textSorter(func(r rowView) string { return r.Location }),
	"source":   textSorter(firstSource),
	"posted":   {cmp: func(a, b rowView) int { return a.Sort.Compare(b.Sort) }},
	"status":   {cmp: func(a, b rowView) int { return cmp.Compare(statusRank(a.status), statusRank(b.status)) }},
	"salary":   {group: salaryGroup, fixed: salaryBucket, cmp: func(a, b rowView) int { return cmp.Compare(salaryTop(a), salaryTop(b)) }},
}

// textSorter orders case-insensitively and ignoring outer spaces, empty
// values last.
func textSorter(field func(rowView) string) sorter {
	key := func(r rowView) string { return strings.ToLower(strings.TrimSpace(field(r))) }
	return sorter{
		group: func(r rowView) int {
			if key(r) == "" {
				return 1
			}
			return 0
		},
		cmp: func(a, b rowView) int { return strings.Compare(key(a), key(b)) },
	}
}

func firstSource(r rowView) string {
	if len(r.Sources) == 0 {
		return ""
	}
	return r.Sources[0].Name
}

// statusRank orders statuses as a job moves through them.
func statusRank(status string) int {
	switch status {
	case store.StatusNew:
		return 0
	case store.StatusViewed:
		return 1
	default:
		return 2
	}
}

// salaryGroup puts stated amounts first, then free-text salaries (and amounts
// with no currency, which cannot be grouped), then none.
func salaryGroup(r rowView) int {
	switch {
	case r.salary.Currency != "" && salaryTop(r) > 0:
		return 0
	case !r.salary.IsZero():
		return 1
	default:
		return 2
	}
}

// salaryBucket groups stated amounts by currency, then by pay period. Amounts
// in different currencies or periods are never converted to compare them.
func salaryBucket(a, b rowView) int {
	if salaryGroup(a) != 0 {
		return 0
	}
	if c := strings.Compare(strings.ToUpper(a.salary.Currency), strings.ToUpper(b.salary.Currency)); c != 0 {
		return c
	}
	return cmp.Compare(periodRank(a.salary.Period), periodRank(b.salary.Period))
}

// periodRank orders pay periods from year down to hour; unknown ones last.
func periodRank(period string) int {
	p := strings.ToLower(period)
	for i, words := range [][]string{{"year", "annual"}, {"month"}, {"week"}, {"day", "daily"}, {"hour"}} {
		for _, w := range words {
			if strings.Contains(p, w) {
				return i
			}
		}
	}
	return 5
}

// salaryTop is the highest stated amount.
func salaryTop(r rowView) float64 {
	return max(r.salary.Max, r.salary.Min)
}

// sortRows orders rows by q.Sort in q.Dir; an unknown column sorts by score.
// Ties fall back to newest posted, then the higher ID.
func sortRows(rows []rowView, q query) {
	s, ok := sorters[q.Sort]
	if !ok {
		s, q.Dir = sorters["score"], defaultDir("score")
	}
	desc := q.Dir == "desc"
	slices.SortStableFunc(rows, func(a, b rowView) int {
		if s.group != nil {
			if c := cmp.Compare(s.group(a), s.group(b)); c != 0 {
				return c
			}
		}
		if s.fixed != nil {
			if c := s.fixed(a, b); c != 0 {
				return c
			}
		}
		c := s.cmp(a, b)
		if desc {
			c = -c
		}
		if c != 0 {
			return c
		}
		if c := b.Sort.Compare(a.Sort); c != 0 {
			return c
		}
		return cmp.Compare(b.ID, a.ID)
	})
}
