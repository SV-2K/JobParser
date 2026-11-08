package filter

import "regexp"

// Location is a case-insensitive whole-word filter over job locations. A
// location fails when it names any excluded place, even next to other
// countries ("Remote: Poland, Ukraine"). A nil Location passes everything.
type Location struct {
	exclude *regexp.Regexp // nil means "no exclude list": exclude nothing
}

// NewLocation builds a Location filter from the places to exclude. Blank
// terms are ignored.
func NewLocation(exclude []string) *Location {
	return &Location{exclude: buildMatcher(exclude)}
}

// Pass reports whether a job at location may be shown and rated.
func (l *Location) Pass(location string) bool {
	return l == nil || l.exclude == nil || !l.exclude.MatchString(location)
}
