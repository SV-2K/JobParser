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

type remotive struct{ base }

func newRemotive(c *sources.Client, conf config.Board) sources.Source {
	return remotive{newBase("remotive", "https://remotive.com/api/remote-jobs?category=software-dev", c, conf)}
}

func (r remotive) Fetch(ctx context.Context, _ time.Time) ([]job.Posting, error) {
	body, err := r.client.Get(ctx, r.url)
	if err != nil {
		return nil, err
	}
	var resp struct {
		Jobs []struct {
			ID              sources.FlexString `json:"id"`
			URL             string             `json:"url"`
			Title           string             `json:"title"`
			CompanyName     string             `json:"company_name"`
			Location        string             `json:"candidate_required_location"`
			Description     string             `json:"description"`
			PublicationDate string             `json:"publication_date"`
			Salary          string             `json:"salary"`
		} `json:"jobs"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("remotive: decode: %w", err)
	}
	var out []job.Posting
	for _, it := range resp.Jobs {
		out = append(out, job.Posting{
			Source: r.name, SourceJobID: string(it.ID), URL: it.URL,
			Title: it.Title, Company: it.CompanyName, Location: it.Location,
			Description: job.StripHTML(it.Description),
			PostedAt:    job.ParseTime(it.PublicationDate),
			Salary:      job.Salary{Text: it.Salary},
		})
	}
	return out, nil
}
