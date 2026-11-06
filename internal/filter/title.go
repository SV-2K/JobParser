// Package filter provides cheap, local checks that decide whether a job is
// worth rating. They run before any Claude call.
package filter

import (
	"regexp"
	"strings"
)

// Title is a case-insensitive whole-word keyword filter over job titles.
// A title passes when it matches no exclude term and, if include terms are
// configured, matches at least one include term. Exclude always wins.
type Title struct {
	include *regexp.Regexp // nil means "no include list": pass everything not excluded
	exclude *regexp.Regexp // nil means "no exclude list": exclude nothing
}

// NewTitle builds a Title filter from include and exclude term lists.
// Blank terms are ignored. An empty list yields no matcher for that list.
func NewTitle(include, exclude []string) *Title {
	return &Title{
		include: buildMatcher(include),
		exclude: buildMatcher(exclude),
	}
}

// Pass reports whether the title should proceed to rating.
func (t *Title) Pass(title string) bool {
	if t.exclude != nil && t.exclude.MatchString(title) {
		return false
	}
	if t.include == nil {
		return true
	}
	return t.include.MatchString(title)
}

// buildMatcher compiles terms into one whole-word, case-insensitive regexp.
// It returns nil when no non-blank term remains, so an empty list never
// matches everything.
func buildMatcher(terms []string) *regexp.Regexp {
	quoted := make([]string, 0, len(terms))
	for _, term := range terms {
		term = strings.TrimSpace(term)
		if term == "" {
			continue
		}
		quoted = append(quoted, regexp.QuoteMeta(term))
	}
	if len(quoted) == 0 {
		return nil
	}
	pattern := `(?i)(?:^|[^\p{L}\p{N}])(?:` + strings.Join(quoted, "|") + `)(?:$|[^\p{L}\p{N}])`
	return regexp.MustCompile(pattern)
}
