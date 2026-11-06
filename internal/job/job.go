// Package job defines the common posting shape every source adapter produces.
package job

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// Salary is a salary as stated by the posting, in its original currency.
type Salary struct {
	Min, Max               float64
	Currency, Period, Text string
}

// IsZero reports whether no salary information is present.
func (s Salary) IsZero() bool {
	return s.Min == 0 && s.Max == 0 && s.Text == ""
}

// Display renders the salary for the UI. Numbers win over Text.
func (s Salary) Display() string {
	if s.Min == 0 && s.Max == 0 {
		return s.Text
	}
	var out string
	switch {
	case s.Min != 0 && s.Max != 0:
		out = formatNum(s.Min) + "–" + formatNum(s.Max)
	case s.Min != 0:
		out = formatNum(s.Min)
	default:
		out = formatNum(s.Max)
	}
	if s.Currency != "" {
		out += " " + s.Currency
	}
	if s.Period != "" {
		out += " / " + s.Period
	}
	return out
}

func formatNum(f float64) string {
	var digits string
	if f == math.Trunc(f) {
		digits = strconv.FormatInt(int64(f), 10)
	} else {
		digits = strconv.FormatFloat(f, 'f', 2, 64)
	}
	intPart, frac, _ := strings.Cut(digits, ".")
	neg := strings.HasPrefix(intPart, "-")
	intPart = strings.TrimPrefix(intPart, "-")
	var b strings.Builder
	for i, r := range intPart {
		if i > 0 && (len(intPart)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	res := b.String()
	if neg {
		res = "-" + res
	}
	if frac != "" {
		res += "." + frac
	}
	return res
}

// Posting is one job posting as produced by a source adapter.
type Posting struct {
	Source, SourceJobID, URL, ApplyURL    string
	Title, Company, Location, Description string    // Description is plain text
	PostedAt                              time.Time // zero = unknown
	Salary                                Salary    // as stated by structured source fields
	FreeText                              bool      // Claude extracts title/company/location
}

// MergeKey identifies the same role across sources for duplicate merging.
func MergeKey(company, title, location string) string {
	return fmt.Sprintf("%s|%s|%s", Normalize(company), Normalize(title), Normalize(location))
}
