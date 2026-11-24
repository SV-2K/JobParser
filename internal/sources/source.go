// Package sources defines the job source interfaces and shared HTTP plumbing.
package sources

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"JobParser/internal/job"
)

// Source is a job board or feed that is fetched as a whole.
type Source interface {
	Name() string
	// Fetch returns postings; since is the last OK run (zero on first run).
	Fetch(ctx context.Context, since time.Time) ([]job.Posting, error)
}

// CompanySource is a careers-page system queried per company slug.
type CompanySource interface {
	ATS() string
	FetchCompany(ctx context.Context, slug string) ([]job.Posting, error)
}

// Detailer is optionally implemented by a Source or CompanySource to fill
// Description (and possibly fix URL/PostedAt) for a single posting.
type Detailer interface {
	Detail(ctx context.Context, p job.Posting) (job.Posting, error)
}

// FlexString decodes a JSON string or number into a string.
type FlexString string

// UnmarshalJSON accepts a JSON string, number or null.
func (f *FlexString) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	if string(b) == "null" {
		*f = ""
		return nil
	}
	if len(b) > 0 && b[0] == '"' {
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		*f = FlexString(s)
		return nil
	}
	var n json.Number
	if err := json.Unmarshal(b, &n); err != nil {
		return fmt.Errorf("flex string: %w", err)
	}
	*f = FlexString(n.String())
	return nil
}

// FlexNumber decodes a JSON number that some sites send as a string. Value
// holds the number; Raw holds a non-numeric string as sent (trimmed), so the
// caller can show it as text instead of failing or inventing a number.
type FlexNumber struct {
	Value float64
	Raw   string
}

// UnmarshalJSON accepts a JSON number, a numeric string, "", null or any
// other string (kept in Raw). Other JSON types are an error.
func (f *FlexNumber) UnmarshalJSON(b []byte) error {
	*f = FlexNumber{}
	b = bytes.TrimSpace(b)
	if string(b) == "null" {
		return nil
	}
	if len(b) > 0 && b[0] == '"' {
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		s = strings.TrimSpace(s)
		if v, err := strconv.ParseFloat(s, 64); err == nil && !math.IsNaN(v) && !math.IsInf(v, 0) {
			f.Value = v
		} else {
			f.Raw = s
		}
		return nil
	}
	if err := json.Unmarshal(b, &f.Value); err != nil {
		return fmt.Errorf("flex number: %w", err)
	}
	return nil
}

var displayNames = map[string]string{
	"remoteok": "Remote OK", "remotive": "Remotive", "jobicy": "Jobicy", "himalayas": "Himalayas",
	"workingnomads": "Working Nomads", "arbeitnow": "Arbeitnow", "landingjobs": "Landing.jobs",
	"nofluffjobs": "No Fluff Jobs", "hackernews": "Hacker News", "themuse": "The Muse",
	"weworkremotely": "We Work Remotely", "jobspresso": "Jobspresso",
	"golangprojects": "Golangprojects", "jooble": "Jooble", "serpapi": "Google Jobs",
	"sobes":      "Sobes",
	"greenhouse": "Greenhouse", "lever": "Lever", "ashby": "Ashby", "workable": "Workable",
	"smartrecruiters": "SmartRecruiters", "recruitee": "Recruitee", "personio": "Personio",
	"breezy": "Breezy", "workday": "Workday",
	"claude": "Claude", "network": "Network",
}

// DisplayName returns the human-readable name of a source; unknown names are
// returned unchanged.
func DisplayName(source string) string {
	if n, ok := displayNames[source]; ok {
		return n
	}
	return source
}
