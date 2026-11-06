// Package boards holds the job-board source adapters.
package boards

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/mmcdole/gofeed"

	"JobParser/internal/config"
	"JobParser/internal/job"
	"JobParser/internal/sources"
)

type rssSource struct {
	feed config.Feed
	c    *sources.Client
}

// NewRSS returns a generic RSS/Atom source for the given feed.
func NewRSS(feed config.Feed, c *sources.Client) sources.Source {
	return &rssSource{feed: feed, c: c}
}

func (s *rssSource) Name() string { return s.feed.Name }

func (s *rssSource) Fetch(ctx context.Context, _ time.Time) ([]job.Posting, error) {
	body, err := s.c.Get(ctx, s.feed.URL)
	if err != nil {
		return nil, err
	}
	parsed, err := gofeed.NewParser().ParseString(string(body))
	if err != nil {
		return nil, fmt.Errorf("%s: parse feed: %w", s.feed.Name, err)
	}
	out := make([]job.Posting, 0, len(parsed.Items))
	for _, it := range parsed.Items {
		out = append(out, s.posting(it))
	}
	return out, nil
}

func (s *rssSource) posting(it *gofeed.Item) job.Posting {
	p := job.Posting{
		Source:      s.feed.Name,
		SourceJobID: it.GUID,
		URL:         it.Link,
		Title:       it.Title,
	}
	if p.SourceJobID == "" {
		p.SourceJobID = it.Link
	}
	desc := it.Content
	if desc == "" {
		desc = it.Description
	}
	p.Description = job.StripHTML(desc)
	switch {
	case it.PublishedParsed != nil:
		p.PostedAt = it.PublishedParsed.UTC()
	case it.UpdatedParsed != nil:
		p.PostedAt = it.UpdatedParsed.UTC()
	}
	switch s.feed.TitleFormat {
	case "company: title":
		if company, title, ok := strings.Cut(it.Title, ": "); ok {
			p.Company, p.Title = company, title
		}
	case "free_text":
		p.FreeText = true
	}
	return p
}
