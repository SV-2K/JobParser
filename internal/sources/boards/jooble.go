package boards

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"JobParser/internal/config"
	"JobParser/internal/job"
	"JobParser/internal/sources"
)

// Jooble search: 100 results a page, at most joobleMaxPages pages a run. After
// the first run only postings created since a day before the last OK run are
// asked for, which keeps the runs small.
//
// The API key works on jooble.org only, Jooble's US site (the country sites
// answer 403). There "remote" means remote in the US, while "Europe" returns
// jobs located in European countries ("United Kingdom", "Germany", "Europe").
const (
	joobleKeywords   = "golang"
	joobleLocation   = "Europe"
	joobleMaxPages   = 3
	joobleOnPage     = 100
	joobleSinceSlack = 24 * time.Hour
)

// jooble reads the Jooble REST API (https://jooble.org/api/about). The API key
// is part of the URL path, so every error is redacted.
type jooble struct {
	base
	key string
}

func newJooble(c *sources.Client, conf config.Board) sources.Source {
	return jooble{base: newBase("jooble", "https://jooble.org/api/", c, conf), key: conf.APIKey}
}

type joobleRequest struct {
	Keywords        string `json:"keywords"`
	Location        string `json:"location"`
	Page            string `json:"page"`
	ResultOnPage    string `json:"ResultOnPage"`
	DateCreatedFrom string `json:"datecreatedfrom,omitempty"`
}

type joobleJob struct {
	ID       sources.FlexString `json:"id"`
	Title    string             `json:"title"`
	Company  string             `json:"company"`
	Location string             `json:"location"`
	Snippet  string             `json:"snippet"`
	Salary   string             `json:"salary"`
	Link     string             `json:"link"`
	Updated  string             `json:"updated"`
}

type joobleResponse struct {
	TotalCount int         `json:"totalCount"`
	Jobs       []joobleJob `json:"jobs"`
}

func (j jooble) Fetch(ctx context.Context, since time.Time) ([]job.Posting, error) {
	if j.key == "" {
		return nil, fmt.Errorf("jooble: %w (jooble_api_key)", sources.ErrNoAPIKey)
	}
	req := joobleRequest{Keywords: joobleKeywords, Location: joobleLocation, ResultOnPage: strconv.Itoa(joobleOnPage)}
	if !since.IsZero() {
		req.DateCreatedFrom = since.Add(-joobleSinceSlack).UTC().Format("2006-01-02")
	}
	var out []job.Posting
	for page := 1; page <= joobleMaxPages; page++ {
		req.Page = strconv.Itoa(page)
		body, err := j.client.PostJSON(ctx, j.url+j.key, req)
		if err != nil {
			return nil, sources.Redact(err, j.key)
		}
		var resp joobleResponse
		if err := json.Unmarshal(body, &resp); err != nil {
			return nil, fmt.Errorf("jooble: decode: %w", err)
		}
		for _, it := range resp.Jobs {
			out = append(out, j.posting(it))
		}
		if len(resp.Jobs) < joobleOnPage || page*joobleOnPage >= resp.TotalCount {
			break
		}
	}
	return out, nil
}

func (j jooble) posting(it joobleJob) job.Posting {
	p := job.Posting{
		Source: j.name, SourceJobID: string(it.ID), URL: it.Link,
		Title: strings.TrimSpace(it.Title), Company: strings.TrimSpace(it.Company),
		Location: strings.TrimSpace(it.Location), Description: joobleSnippet(it.Snippet), PostedAt: joobleTime(it.Updated),
	}
	if s := strings.TrimSpace(it.Salary); s != "" {
		p.Salary = job.Salary{Text: s}
	}
	return p
}

// joobleSnippet turns Jooble's HTML snippet ("&nbsp;...<b>Go</b> dev...&nbsp;")
// into plain text without the leading and trailing ellipses.
func joobleSnippet(s string) string {
	s = strings.ReplaceAll(s, "&nbsp;", " ")
	s = job.StripHTML(s)
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "...")
	s = strings.TrimSuffix(s, "...")
	return strings.TrimSpace(s)
}

// joobleTime parses Jooble's "updated" time, which comes with or without a
// UTC offset ("2026-11-13T04:58:54.7172050+00:00", "2026-11-11T00:00:00.0000000").
// A time without an offset is taken as UTC; an unparsable one is zero.
func joobleTime(s string) time.Time {
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05.999999999"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC()
		}
	}
	return time.Time{}
}
