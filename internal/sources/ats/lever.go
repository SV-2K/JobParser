package ats

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"

	"JobParser/internal/job"
	"JobParser/internal/sources"
)

type lever struct{ c *sources.Client }

func (l *lever) ATS() string { return "lever" }

type leverPosting struct {
	ID         string `json:"id"`
	Text       string `json:"text"`
	HostedURL  string `json:"hostedUrl"`
	ApplyURL   string `json:"applyUrl"`
	Categories struct {
		Location string `json:"location"`
	} `json:"categories"`
	WorkplaceType    string `json:"workplaceType"`
	DescriptionPlain string `json:"descriptionPlain"`
	Lists            []struct {
		Text    string `json:"text"`
		Content string `json:"content"`
	} `json:"lists"`
	AdditionalPlain string `json:"additionalPlain"`
	CreatedAt       int64  `json:"createdAt"`
	SalaryRange     *struct {
		Min      float64 `json:"min"`
		Max      float64 `json:"max"`
		Currency string  `json:"currency"`
		Interval string  `json:"interval"`
	} `json:"salaryRange"`
}

func (l *lever) FetchCompany(ctx context.Context, slug string) ([]job.Posting, error) {
	host, name := "api.lever.co", slug
	if rest, ok := strings.CutPrefix(slug, "eu/"); ok {
		host, name = "api.eu.lever.co", rest
	}
	body, err := l.c.Get(ctx, "https://"+host+"/v0/postings/"+url.PathEscape(name)+"?mode=json")
	if err != nil {
		return nil, err
	}
	var resp []leverPosting
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("lever %s: %w", slug, err)
	}
	out := make([]job.Posting, 0, len(resp))
	for _, j := range resp {
		loc := j.Categories.Location
		if j.WorkplaceType == "remote" {
			loc += " (remote)"
		}
		p := job.Posting{
			Source:      "lever",
			SourceJobID: slug + "/" + j.ID,
			URL:         j.HostedURL,
			ApplyURL:    j.ApplyURL,
			Title:       j.Text,
			Company:     name,
			Location:    loc,
			Description: leverDescription(j),
		}
		if j.CreatedAt != 0 {
			p.PostedAt = time.UnixMilli(j.CreatedAt).UTC()
		}
		if s := j.SalaryRange; s != nil {
			p.Salary = job.Salary{Min: s.Min, Max: s.Max, Currency: s.Currency, Period: s.Interval}
		}
		out = append(out, p)
	}
	return out, nil
}

func leverDescription(j leverPosting) string {
	parts := []string{j.DescriptionPlain}
	for _, li := range j.Lists {
		parts = append(parts, li.Text, job.StripHTML(li.Content))
	}
	parts = append(parts, j.AdditionalPlain)
	kept := parts[:0]
	for _, p := range parts {
		if p != "" {
			kept = append(kept, p)
		}
	}
	return strings.Join(kept, "\n")
}
