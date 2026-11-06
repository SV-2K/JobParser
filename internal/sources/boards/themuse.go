package boards

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"JobParser/internal/config"
	"JobParser/internal/job"
	"JobParser/internal/sources"
)

type theMuse struct{ base }

func newTheMuse(c *sources.Client, conf config.Board) sources.Source {
	return theMuse{newBase("themuse", "https://www.themuse.com/api/public/jobs?category=Software%20Engineering&page=1", c, conf)}
}

func (m theMuse) Fetch(ctx context.Context, _ time.Time) ([]job.Posting, error) {
	body, err := m.client.Get(ctx, m.url)
	if err != nil {
		return nil, err
	}
	var resp struct {
		Results []struct {
			ID      sources.FlexString `json:"id"`
			Name    string             `json:"name"`
			Company struct {
				Name string `json:"name"`
			} `json:"company"`
			Locations []struct {
				Name string `json:"name"`
			} `json:"locations"`
			Contents        string `json:"contents"`
			PublicationDate string `json:"publication_date"`
			Refs            struct {
				LandingPage string `json:"landing_page"`
			} `json:"refs"`
		} `json:"results"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("themuse: decode: %w", err)
	}
	var out []job.Posting
	for _, it := range resp.Results {
		var locs []string
		for _, l := range it.Locations {
			locs = append(locs, l.Name)
		}
		out = append(out, job.Posting{
			Source: m.name, SourceJobID: string(it.ID), URL: it.Refs.LandingPage,
			Title: it.Name, Company: it.Company.Name, Location: strings.Join(locs, ", "),
			Description: job.StripHTML(it.Contents),
			PostedAt:    job.ParseTime(it.PublicationDate),
		})
	}
	return out, nil
}
