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

type workingNomads struct{ base }

func newWorkingNomads(c *sources.Client, conf config.Board) sources.Source {
	return workingNomads{newBase("workingnomads", "https://www.workingnomads.com/api/exposed_jobs/", c, conf)}
}

func (w workingNomads) Fetch(ctx context.Context, _ time.Time) ([]job.Posting, error) {
	body, err := w.client.Get(ctx, w.url)
	if err != nil {
		return nil, err
	}
	var items []struct {
		URL         string `json:"url"`
		Title       string `json:"title"`
		CompanyName string `json:"company_name"`
		Location    string `json:"location"`
		Description string `json:"description"`
		PubDate     string `json:"pub_date"`
	}
	if err := json.Unmarshal(body, &items); err != nil {
		return nil, fmt.Errorf("workingnomads: decode: %w", err)
	}
	var out []job.Posting
	for _, it := range items {
		out = append(out, job.Posting{
			Source: w.name, SourceJobID: it.URL, URL: it.URL,
			Title: it.Title, Company: it.CompanyName, Location: it.Location,
			Description: job.StripHTML(it.Description),
			PostedAt:    job.ParseTime(it.PubDate),
		})
	}
	return out, nil
}
