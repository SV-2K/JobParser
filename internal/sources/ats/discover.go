// Package ats finds applicant-tracking-system company refs in job text.
package ats

import (
	"regexp"
	"slices"
	"strings"
)

// Ref identifies one company careers page on an ATS.
type Ref struct{ ATS, Slug string }

const slugRe = `[a-z0-9][a-z0-9_-]*`

// finder extracts a Ref from one regexp match; ok is false to reject it.
type finder struct {
	re    *regexp.Regexp
	build func(m []string) (Ref, bool)
}

func rx(s string) *regexp.Regexp { return regexp.MustCompile(`(?i)` + s) }

func reject(slug string, reserved ...string) bool {
	return slices.Contains(reserved, strings.ToLower(slug))
}

// subdomain builds a finder for https://<slug>.<suffix> hosts.
func subdomain(ats, suffix string) finder {
	return finder{rx(`(?:^|[^a-z0-9.-])(` + slugRe + `)\.` + suffix + `\b`), func(m []string) (Ref, bool) {
		if reject(m[1], "www", "app", "api") {
			return Ref{}, false
		}
		return Ref{ats, strings.ToLower(m[1])}, true
	}}
}

var finders = []finder{
	{rx(`(?:job-boards|boards)(?:\.[a-z]+)?\.greenhouse\.io/(?:embed/job_app\?(?:[^\s"'<>]*&)?for=(` + slugRe + `)|(` + slugRe + `))`),
		func(m []string) (Ref, bool) {
			slug := m[1]
			if slug == "" {
				slug = m[2]
			}
			if reject(slug, "embed") {
				return Ref{}, false
			}
			return Ref{"greenhouse", strings.ToLower(slug)}, true
		}},
	{rx(`jobs(\.eu)?\.lever\.co/(` + slugRe + `)`), func(m []string) (Ref, bool) {
		slug := strings.ToLower(m[2])
		if m[1] != "" {
			slug = "eu/" + slug
		}
		return Ref{"lever", slug}, true
	}},
	{rx(`jobs\.ashbyhq\.com/(` + slugRe + `)`), func(m []string) (Ref, bool) {
		return Ref{"ashby", strings.ToLower(m[1])}, true
	}},
	{rx(`apply\.workable\.com/(` + slugRe + `)`), func(m []string) (Ref, bool) {
		if reject(m[1], "j", "api") {
			return Ref{}, false
		}
		return Ref{"workable", strings.ToLower(m[1])}, true
	}},
	{rx(`(?:jobs|careers)\.smartrecruiters\.com/(` + slugRe + `)`), func(m []string) (Ref, bool) {
		return Ref{"smartrecruiters", m[1]}, true
	}},
	subdomain("recruitee", `recruitee\.com`),
	subdomain("personio", `jobs\.personio\.(?:de|com)`),
	subdomain("breezy", `breezy\.hr`),
	{rx(`([a-z0-9-]+\.wd\d+\.myworkdayjobs\.com)/(?:[a-z]{2}-[a-z]{2}/)?(` + slugRe + `)`), func(m []string) (Ref, bool) {
		if reject(m[2], "wday") {
			return Ref{}, false
		}
		return Ref{"workday", strings.ToLower(m[1]) + "/" + m[2]}, true
	}},
}

// Discover returns the ATS company refs found anywhere in text, deduplicated
// and in order of first appearance. Slugs are lowercased except SmartRecruiters
// slugs and Workday sites.
func Discover(text string) []Ref {
	type hit struct {
		pos int
		ref Ref
	}
	var hits []hit
	for _, f := range finders {
		for _, idx := range f.re.FindAllStringSubmatchIndex(text, -1) {
			m := make([]string, len(idx)/2)
			for i := range m {
				if idx[2*i] >= 0 {
					m[i] = text[idx[2*i]:idx[2*i+1]]
				}
			}
			if ref, ok := f.build(m); ok {
				hits = append(hits, hit{idx[0], ref})
			}
		}
	}
	slices.SortStableFunc(hits, func(a, b hit) int { return a.pos - b.pos })
	var out []Ref
	for _, h := range hits {
		if !slices.Contains(out, h.ref) {
			out = append(out, h.ref)
		}
	}
	return out
}
