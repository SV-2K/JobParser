package boards

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"

	"JobParser/internal/config"
	"JobParser/internal/job"
	"JobParser/internal/sources"
)

const himalayasMaxPages = 10

type himalayas struct{ base }

func newHimalayas(c *sources.Client, conf config.Board) sources.Source {
	return himalayas{newBase("himalayas", "https://himalayas.app/jobs/api?limit=100", c, conf)}
}

type himalayasPage struct {
	Jobs []struct {
		GUID                 string   `json:"guid"`
		ApplicationLink      string   `json:"applicationLink"`
		Title                string   `json:"title"`
		CompanyName          string   `json:"companyName"`
		LocationRestrictions []string `json:"locationRestrictions"`
		Description          string   `json:"description"`
		PubDate              int64    `json:"pubDate"`
		MinSalary            float64  `json:"minSalary"`
		MaxSalary            float64  `json:"maxSalary"`
		Currency             string   `json:"currency"`
		SalaryPeriod         string   `json:"salaryPeriod"`
	} `json:"jobs"`
	NextCursor string `json:"nextCursor"`
}

func (h himalayas) Fetch(ctx context.Context, since time.Time) ([]job.Posting, error) {
	var out []job.Posting
	cursor := ""
	for page := 0; page < himalayasMaxPages; page++ {
		u := h.url
		if cursor != "" {
			sep := "?"
			if strings.Contains(u, "?") {
				sep = "&"
			}
			u += sep + "cursor=" + url.QueryEscape(cursor)
		}
		body, err := h.client.Get(ctx, u)
		if err != nil {
			return nil, err
		}
		var resp himalayasPage
		if err := json.Unmarshal(body, &resp); err != nil {
			return nil, fmt.Errorf("himalayas: decode: %w", err)
		}
		oldest := time.Time{}
		for _, it := range resp.Jobs {
			p := job.Posting{
				Source: h.name, SourceJobID: it.GUID, URL: it.GUID, ApplyURL: it.ApplicationLink,
				Title: it.Title, Company: it.CompanyName,
				Location:    "Worldwide",
				Description: job.StripHTML(it.Description),
			}
			if len(it.LocationRestrictions) > 0 {
				p.Location = strings.Join(it.LocationRestrictions, ", ")
			}
			if it.PubDate > 0 {
				p.PostedAt = time.Unix(it.PubDate, 0).UTC()
				if oldest.IsZero() || p.PostedAt.Before(oldest) {
					oldest = p.PostedAt
				}
			}
			if it.MinSalary > 0 || it.MaxSalary > 0 {
				p.Salary = job.Salary{Min: it.MinSalary, Max: it.MaxSalary, Currency: it.Currency,
					Period: strings.ToLower(it.SalaryPeriod)}
			}
			out = append(out, p)
		}
		if resp.NextCursor == "" || oldest.IsZero() || !oldest.After(since) {
			break
		}
		cursor = resp.NextCursor
	}
	return out, nil
}
