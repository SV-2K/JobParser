package filter

import "regexp"

// Location is a case-insensitive whole-word filter over job locations. A
// location fails when it names any excluded place, even next to other
// countries ("Remote: Poland, Ukraine"), or, with ExcludeUSOnly, when it names
// only US places. A nil Location passes everything.
type Location struct {
	exclude *regexp.Regexp // nil means "no exclude list": exclude nothing
	usOnly  bool
}

// NewLocation builds a Location filter from the places to exclude. Blank
// terms are ignored.
func NewLocation(exclude []string) *Location {
	return &Location{exclude: buildMatcher(exclude)}
}

// ExcludeUSOnly makes l also fail locations that name only US places (see
// USOnly) and returns l.
func (l *Location) ExcludeUSOnly() *Location {
	l.usOnly = true
	return l
}

// Pass reports whether a job at location may be shown and rated.
func (l *Location) Pass(location string) bool {
	if l == nil {
		return true
	}
	if l.usOnly && USOnly(location) {
		return false
	}
	return l.PassTitle(location)
}

// PassTitle reports whether a job title names no excluded place. The US-only
// check does not apply: in a title, words like "Washington" or "US" are too
// often not the job's location.
func (l *Location) PassTitle(title string) bool {
	return l == nil || l.exclude == nil || !l.exclude.MatchString(title)
}
