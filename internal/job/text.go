package job

import (
	"html"
	"regexp"
	"strings"
	"time"
	"unicode"
)

var (
	genderTags = strings.NewReplacer(
		"(m/w/d)", " ", "(f/m/d)", " ", "(m/f/d)", " ", "(w/m/d)", " ", "(all genders)", " ",
	)
	legalSuffixes = map[string]bool{
		"gmbh": true, "inc": true, "ltd": true, "llc": true, "bv": true,
		"ag": true, "sa": true, "sro": true, "oy": true, "ab": true, "plc": true,
	}
	spzoo = []string{"sp", "z", "o", "o"}

	anchorRe = regexp.MustCompile(`(?is)<a\s[^>]*?href\s*=\s*(?:"([^"]*)"|'([^']*)')[^>]*>(.*?)</a\s*>`)
	blockRe  = regexp.MustCompile(`(?i)</?(?:p|br|li|div|h[1-6]|ul|ol|tr)\b[^>]*>`)
	tagRe    = regexp.MustCompile(`(?s)<[^>]*>`)
)

// Normalize lowercases s, drops gender tags and trailing legal-form suffixes,
// and reduces everything else to single-space separated letters and digits.
func Normalize(s string) string {
	s = genderTags.Replace(strings.ToLower(s))
	fields := strings.FieldsFunc(s, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	for len(fields) > 0 {
		n := len(fields)
		switch {
		case legalSuffixes[fields[n-1]]:
			fields = fields[:n-1]
		case n >= len(spzoo) && equalTail(fields, spzoo):
			fields = fields[:n-len(spzoo)]
		default:
			return strings.Join(fields, " ")
		}
	}
	return ""
}

func equalTail(fields, tail []string) bool {
	off := len(fields) - len(tail)
	for i, t := range tail {
		if fields[off+i] != t {
			return false
		}
	}
	return true
}

// StripHTML converts an HTML fragment (possibly entity-escaped) to plain text.
func StripHTML(s string) string {
	if strings.Contains(s, "&lt;") && !strings.Contains(s, "<") {
		s = html.UnescapeString(s)
	}
	s = anchorRe.ReplaceAllStringFunc(s, func(m string) string {
		sub := anchorRe.FindStringSubmatch(m)
		href := sub[1]
		if href == "" {
			href = sub[2]
		}
		text := strings.TrimSpace(tagRe.ReplaceAllString(sub[3], ""))
		if html.UnescapeString(text) == html.UnescapeString(href) || href == "" {
			return text
		}
		return text + " (" + href + ")"
	})
	s = blockRe.ReplaceAllString(s, "\n")
	s = tagRe.ReplaceAllString(s, "")
	s = strings.ReplaceAll(html.UnescapeString(s), " ", " ")
	var lines []string
	for _, l := range strings.Split(s, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			lines = append(lines, l)
		}
	}
	return strings.Join(lines, "\n")
}

var timeLayouts = []string{
	time.RFC3339Nano,
	"2006-01-02T15:04:05",
	"2006-01-02 15:04:05 UTC",
	"2006-01-02 15:04:05",
	"2006-01-02",
}

// ParseTime parses the timestamp shapes sources emit. The result is UTC;
// the zero time is returned when s is unparseable.
func ParseTime(s string) time.Time {
	s = strings.TrimSpace(s)
	for _, layout := range timeLayouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC()
		}
	}
	return time.Time{}
}

// Truncate cuts s to max runes, appending a marker when it cuts.
func Truncate(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max]) + "\n[truncated]"
}
