package ats

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"

	"JobParser/internal/job"
	"JobParser/internal/sources"
)

type breezy struct{ c *sources.Client }

func (b *breezy) ATS() string { return "breezy" }

type breezyPosting struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	URL           string `json:"url"`
	PublishedDate string `json:"published_date"`
	Location      struct {
		Name     string `json:"name"`
		IsRemote bool   `json:"is_remote"`
	} `json:"location"`
	Company struct {
		Name string `json:"name"`
	} `json:"company"`
	Salary any `json:"salary"`
}

func (b *breezy) FetchCompany(ctx context.Context, slug string) ([]job.Posting, error) {
	body, err := b.c.Get(ctx, "https://"+url.PathEscape(slug)+".breezy.hr/json")
	if err != nil {
		return nil, err
	}
	var resp []breezyPosting
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("breezy %s: %w", slug, err)
	}
	out := make([]job.Posting, 0, len(resp))
	for _, j := range resp {
		loc := j.Location.Name
		if j.Location.IsRemote {
			loc += " (remote)"
		}
		p := job.Posting{
			Source:      "breezy",
			SourceJobID: slug + "/" + j.ID,
			URL:         j.URL,
			Title:       j.Name,
			Company:     j.Company.Name,
			Location:    loc,
			PostedAt:    job.ParseTime(j.PublishedDate),
		}
		if s, ok := j.Salary.(string); ok && s != "" {
			p.Salary = job.Salary{Text: s}
		}
		out = append(out, p)
	}
	return out, nil
}

// Detail fetches the posting page and uses its stripped text as Description.
func (b *breezy) Detail(ctx context.Context, p job.Posting) (job.Posting, error) {
	body, err := b.c.Get(ctx, p.URL)
	if err != nil {
		return p, err
	}
	p.Description = job.StripHTML(string(body))
	return p, nil
}
