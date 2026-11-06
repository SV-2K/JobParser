package ats

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"

	"JobParser/internal/job"
	"JobParser/internal/sources"
)

type greenhouse struct{ c *sources.Client }

func (g *greenhouse) ATS() string { return "greenhouse" }

type ghResponse struct {
	Jobs []struct {
		ID          sources.FlexString `json:"id"`
		AbsoluteURL string             `json:"absolute_url"`
		Title       string             `json:"title"`
		CompanyName string             `json:"company_name"`
		Location    struct {
			Name string `json:"name"`
		} `json:"location"`
		Content        string `json:"content"`
		FirstPublished string `json:"first_published"`
		UpdatedAt      string `json:"updated_at"`
	} `json:"jobs"`
}

func (g *greenhouse) FetchCompany(ctx context.Context, slug string) ([]job.Posting, error) {
	body, err := g.c.Get(ctx, "https://boards-api.greenhouse.io/v1/boards/"+url.PathEscape(slug)+"/jobs?content=true")
	if err != nil {
		return nil, err
	}
	var resp ghResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("greenhouse %s: %w", slug, err)
	}
	out := make([]job.Posting, 0, len(resp.Jobs))
	for _, j := range resp.Jobs {
		company := j.CompanyName
		if company == "" {
			company = slug
		}
		posted := j.FirstPublished
		if posted == "" {
			posted = j.UpdatedAt
		}
		out = append(out, job.Posting{
			Source:      "greenhouse",
			SourceJobID: slug + "/" + string(j.ID),
			URL:         j.AbsoluteURL,
			Title:       j.Title,
			Company:     company,
			Location:    j.Location.Name,
			Description: job.StripHTML(j.Content),
			PostedAt:    job.ParseTime(posted),
		})
	}
	return out, nil
}
