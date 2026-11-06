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

type remoteOK struct{ base }

func newRemoteOK(c *sources.Client, conf config.Board) sources.Source {
	return remoteOK{newBase("remoteok", "https://remoteok.com/api", c, conf)}
}

func (r remoteOK) Fetch(ctx context.Context, _ time.Time) ([]job.Posting, error) {
	body, err := r.client.Get(ctx, r.url)
	if err != nil {
		return nil, err
	}
	var items []struct {
		ID          sources.FlexString `json:"id"`
		Epoch       int64              `json:"epoch"`
		Company     string             `json:"company"`
		Position    string             `json:"position"`
		Location    string             `json:"location"`
		Description string             `json:"description"`
		URL         string             `json:"url"`
		ApplyURL    string             `json:"apply_url"`
		SalaryMin   float64            `json:"salary_min"`
		SalaryMax   float64            `json:"salary_max"`
	}
	if err := json.Unmarshal(body, &items); err != nil {
		return nil, fmt.Errorf("remoteok: decode: %w", err)
	}
	var out []job.Posting
	for _, it := range items {
		if it.ID == "" { // element 0 is the legal notice
			continue
		}
		p := job.Posting{
			Source: r.name, SourceJobID: string(it.ID), URL: it.URL, ApplyURL: it.ApplyURL,
			Title: it.Position, Company: it.Company, Location: it.Location,
			Description: job.StripHTML(it.Description),
		}
		if it.Epoch > 0 {
			p.PostedAt = time.Unix(it.Epoch, 0).UTC()
		}
		if it.SalaryMin > 0 || it.SalaryMax > 0 {
			p.Salary = job.Salary{Min: it.SalaryMin, Max: it.SalaryMax, Currency: "USD", Period: "year"}
		}
		out = append(out, p)
	}
	return out, nil
}
