package boards

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"JobParser/internal/config"
	"JobParser/internal/job"
	"JobParser/internal/sources"
)

// SerpApi's Google Jobs engine returns 10 results a search, and each search
// is one off the free plan's 250 a month. A run makes one search per query,
// first page only: for these queries Google has no second page, and asking
// for it still costs a search. ltype=1 keeps work-from-home jobs only.
const serpAPINoResult = "Google hasn't returned any results"

var serpAPIQueries = []string{"golang developer", "go backend engineer"}

// serpAPI reads Google Jobs through SerpApi (https://serpapi.com/google-jobs-api).
// The API key is a query parameter, so every error is redacted.
type serpAPI struct {
	base
	key string
	now func() time.Time
}

func newSerpAPI(c *sources.Client, conf config.Board) sources.Source {
	return serpAPI{base: newBase("serpapi", "https://serpapi.com/search.json", c, conf), key: conf.APIKey, now: time.Now}
}

type serpAPIJob struct {
	JobID       string `json:"job_id"`
	Title       string `json:"title"`
	CompanyName string `json:"company_name"`
	Location    string `json:"location"`
	Description string `json:"description"`
	ShareLink   string `json:"share_link"`
	SourceLink  string `json:"source_link"`
	Detected    struct {
		PostedAt     string `json:"posted_at"`
		WorkFromHome bool   `json:"work_from_home"`
		Salary       string `json:"salary"`
	} `json:"detected_extensions"`
	ApplyOptions []struct {
		Link string `json:"link"`
	} `json:"apply_options"`
}

type serpAPIResponse struct {
	Error string       `json:"error"`
	Jobs  []serpAPIJob `json:"jobs_results"`
}

func (s serpAPI) Fetch(ctx context.Context, _ time.Time) ([]job.Posting, error) {
	if s.key == "" {
		return nil, fmt.Errorf("serpapi: %w (serpapi_api_key)", sources.ErrNoAPIKey)
	}
	now := s.now()
	var out []job.Posting
	for _, query := range serpAPIQueries {
		q := url.Values{"engine": {"google_jobs"}, "q": {query}, "ltype": {"1"}, "hl": {"en"}, "api_key": {s.key}}
		body, err := s.client.Get(ctx, s.url+"?"+q.Encode())
		if err != nil {
			return nil, sources.Redact(err, s.key)
		}
		var resp serpAPIResponse
		if err := json.Unmarshal(body, &resp); err != nil {
			return nil, fmt.Errorf("serpapi: decode: %w", err)
		}
		if resp.Error != "" && !strings.HasPrefix(resp.Error, serpAPINoResult) {
			return nil, sources.Redact(fmt.Errorf("serpapi: %s", resp.Error), s.key)
		}
		for _, it := range resp.Jobs {
			out = append(out, s.posting(it, now))
		}
	}
	return out, nil
}

func (s serpAPI) posting(it serpAPIJob, now time.Time) job.Posting {
	p := job.Posting{
		Source: s.name, SourceJobID: serpAPIJobID(it.JobID),
		Title: strings.TrimSpace(it.Title), Company: strings.TrimSpace(it.CompanyName),
		Location: strings.TrimSpace(it.Location), Description: strings.TrimSpace(it.Description),
		PostedAt: relativeTime(it.Detected.PostedAt, now),
	}
	// Google Jobs' "Anywhere" means anywhere in the country the search runs
	// from, and SerpApi searches from the US (Google Jobs returns nothing
	// for a search from the user's country). So "Anywhere" is US-wide remote.
	if strings.HasPrefix(strings.ToLower(p.Location), "anywhere") {
		p.Location = "United States"
	}
	if it.Detected.WorkFromHome && !strings.Contains(strings.ToLower(p.Location), "remote") {
		p.Location = strings.TrimSpace(p.Location + " (remote)")
	}
	var apply string
	if len(it.ApplyOptions) > 0 {
		apply = it.ApplyOptions[0].Link
	}
	switch {
	case it.SourceLink != "":
		p.URL = it.SourceLink
	case apply != "":
		p.URL = apply
	default:
		p.URL = it.ShareLink
	}
	if apply != p.URL {
		p.ApplyURL = apply
	}
	if sal := strings.TrimSpace(it.Detected.Salary); sal != "" {
		p.Salary = job.Salary{Text: sal}
	}
	return p
}

// serpAPIJobID returns Google's document id for a job. SerpApi's job_id is
// base64 JSON whose "fc" field changes from search to search, while its
// "htidocid" stays the same; an id that does not decode is kept as sent.
func serpAPIJobID(id string) string {
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(id, "="))
	if err != nil {
		raw, err = base64.RawStdEncoding.DecodeString(strings.TrimRight(id, "="))
	}
	if err != nil {
		return id
	}
	var doc struct {
		DocID string `json:"htidocid"`
	}
	if json.Unmarshal(raw, &doc) != nil || doc.DocID == "" {
		return id
	}
	return doc.DocID
}

var relativeRe = regexp.MustCompile(`^(\d+)\+?\s+(minute|hour|day|week|month)s?\s+ago$`)

// relativeTime turns Google's "5 days ago" or "30+ days ago" into a time
// before now; any other text is zero (unknown).
func relativeTime(s string, now time.Time) time.Time {
	m := relativeRe.FindStringSubmatch(strings.ToLower(strings.TrimSpace(s)))
	if m == nil {
		return time.Time{}
	}
	n, err := strconv.Atoi(m[1])
	if err != nil {
		return time.Time{}
	}
	unit := map[string]time.Duration{
		"minute": time.Minute, "hour": time.Hour, "day": 24 * time.Hour,
		"week": 7 * 24 * time.Hour, "month": 30 * 24 * time.Hour,
	}[m[2]]
	return now.Add(-time.Duration(n) * unit).UTC().Truncate(time.Hour)
}
