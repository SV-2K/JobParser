package boards

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"JobParser/internal/config"
	"JobParser/internal/job"
	"JobParser/internal/sources"
)

const arbeitnowMaxPages = 5

type arbeitnow struct{ base }

func newArbeitnow(c *sources.Client, conf config.Board) sources.Source {
	return arbeitnow{newBase("arbeitnow", "https://www.arbeitnow.com/api/job-board-api", c, conf)}
}

type arbeitnowPage struct {
	Data []struct {
		Slug        string `json:"slug"`
		URL         string `json:"url"`
		Title       string `json:"title"`
		CompanyName string `json:"company_name"`
		Location    string `json:"location"`
		Remote      bool   `json:"remote"`
		Description string `json:"description"`
		CreatedAt   int64  `json:"created_at"`
	} `json:"data"`
	Links struct {
		Next string `json:"next"`
	} `json:"links"`
}

func (a arbeitnow) Fetch(ctx context.Context, since time.Time) ([]job.Posting, error) {
	var out []job.Posting
	next := a.url
	for page := 0; page < arbeitnowMaxPages && next != ""; page++ {
		body, err := a.client.Get(ctx, next)
		if err != nil {
			return nil, err
		}
		var resp arbeitnowPage
		if err := json.Unmarshal(body, &resp); err != nil {
			return nil, fmt.Errorf("arbeitnow: decode: %w", err)
		}
		oldest := time.Time{}
		for _, it := range resp.Data {
			p := job.Posting{
				Source: a.name, SourceJobID: it.Slug, URL: it.URL,
				Title: it.Title, Company: it.CompanyName, Location: it.Location,
				Description: job.StripHTML(it.Description),
			}
			if it.Remote {
				p.Location += " (remote)"
			}
			if it.CreatedAt > 0 {
				p.PostedAt = time.Unix(it.CreatedAt, 0).UTC()
				if oldest.IsZero() || p.PostedAt.Before(oldest) {
					oldest = p.PostedAt
				}
			}
			out = append(out, p)
		}
		if oldest.IsZero() || !oldest.After(since) {
			break
		}
		next = resp.Links.Next
	}
	return out, nil
}
