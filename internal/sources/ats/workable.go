package ats

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	"JobParser/internal/job"
	"JobParser/internal/sources"
)

type workable struct{ c *sources.Client }

func (w *workable) ATS() string { return "workable" }

type workableResponse struct {
	Name string `json:"name"`
	Jobs []struct {
		Shortcode     string `json:"shortcode"`
		URL           string `json:"url"`
		Title         string `json:"title"`
		City          string `json:"city"`
		Country       string `json:"country"`
		Telecommuting bool   `json:"telecommuting"`
		Description   string `json:"description"`
		PublishedOn   string `json:"published_on"`
	} `json:"jobs"`
}

func (w *workable) FetchCompany(ctx context.Context, slug string) ([]job.Posting, error) {
	body, err := w.c.Get(ctx, "https://apply.workable.com/api/v1/widget/accounts/"+url.PathEscape(slug)+"?details=true")
	if err != nil {
		return nil, err
	}
	var resp workableResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("workable %s: %w", slug, err)
	}
	out := make([]job.Posting, 0, len(resp.Jobs))
	for _, j := range resp.Jobs {
		var parts []string
		for _, s := range []string{j.City, j.Country} {
			if s != "" {
				parts = append(parts, s)
			}
		}
		loc := strings.Join(parts, ", ")
		if j.Telecommuting {
			loc += " (remote)"
		}
		out = append(out, job.Posting{
			Source:      "workable",
			SourceJobID: slug + "/" + j.Shortcode,
			URL:         j.URL,
			Title:       j.Title,
			Company:     resp.Name,
			Location:    loc,
			Description: job.StripHTML(j.Description),
			PostedAt:    job.ParseTime(j.PublishedOn),
		})
	}
	return out, nil
}
