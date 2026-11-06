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

type ashby struct{ c *sources.Client }

func (a *ashby) ATS() string { return "ashby" }

type ashbyResponse struct {
	Jobs []struct {
		ID                 string `json:"id"`
		Title              string `json:"title"`
		Location           string `json:"location"`
		SecondaryLocations []struct {
			Location string `json:"location"`
		} `json:"secondaryLocations"`
		IsRemote         bool   `json:"isRemote"`
		IsListed         bool   `json:"isListed"`
		JobURL           string `json:"jobUrl"`
		ApplyURL         string `json:"applyUrl"`
		DescriptionPlain string `json:"descriptionPlain"`
		PublishedAt      string `json:"publishedAt"`
		Compensation     *struct {
			Summary string `json:"compensationTierSummary"`
		} `json:"compensation"`
	} `json:"jobs"`
}

func (a *ashby) FetchCompany(ctx context.Context, slug string) ([]job.Posting, error) {
	body, err := a.c.Get(ctx, "https://api.ashbyhq.com/posting-api/job-board/"+url.PathEscape(slug)+"?includeCompensation=true")
	if err != nil {
		return nil, err
	}
	var resp ashbyResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("ashby %s: %w", slug, err)
	}
	out := make([]job.Posting, 0, len(resp.Jobs))
	for _, j := range resp.Jobs {
		if !j.IsListed {
			continue
		}
		var locs []string
		if j.Location != "" {
			locs = append(locs, j.Location)
		}
		for _, s := range j.SecondaryLocations {
			if s.Location != "" {
				locs = append(locs, s.Location)
			}
		}
		loc := strings.Join(locs, ", ")
		if j.IsRemote {
			loc += " (remote)"
		}
		p := job.Posting{
			Source:      "ashby",
			SourceJobID: slug + "/" + j.ID,
			URL:         j.JobURL,
			ApplyURL:    j.ApplyURL,
			Title:       j.Title,
			Company:     slug,
			Location:    loc,
			Description: j.DescriptionPlain,
			PostedAt:    job.ParseTime(j.PublishedAt),
		}
		if j.Compensation != nil && j.Compensation.Summary != "" {
			p.Salary = job.Salary{Text: j.Compensation.Summary}
		}
		out = append(out, p)
	}
	return out, nil
}
