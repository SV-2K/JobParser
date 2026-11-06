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

type landingJobs struct{ base }

func newLandingJobs(c *sources.Client, conf config.Board) sources.Source {
	return landingJobs{newBase("landingjobs", "https://landing.jobs/api/v1/jobs?limit=100", c, conf)}
}

// landingCompany derives the company name from the "/at/<slug>/" URL segment.
func landingCompany(u string) string {
	_, rest, ok := strings.Cut(u, "/at/")
	if !ok {
		return ""
	}
	slug, _, _ := strings.Cut(rest, "/")
	words := strings.Split(slug, "-")
	for i, w := range words {
		if w != "" {
			words[i] = strings.ToUpper(w[:1]) + w[1:]
		}
	}
	return strings.TrimSpace(strings.Join(words, " "))
}

func (l landingJobs) Fetch(ctx context.Context, _ time.Time) ([]job.Posting, error) {
	body, err := l.client.Get(ctx, l.url)
	if err != nil {
		return nil, err
	}
	var items []struct {
		ID        sources.FlexString `json:"id"`
		URL       string             `json:"url"`
		Title     string             `json:"title"`
		Locations []struct {
			City string `json:"city"`
		} `json:"locations"`
		Remote          bool    `json:"remote"`
		RoleDescription string  `json:"role_description"`
		MainReqs        string  `json:"main_requirements"`
		NiceToHave      string  `json:"nice_to_have"`
		PublishedAt     string  `json:"published_at"`
		SalaryLow       float64 `json:"gross_salary_low"`
		SalaryHigh      float64 `json:"gross_salary_high"`
		CurrencyCode    string  `json:"currency_code"`
	}
	if err := json.Unmarshal(body, &items); err != nil {
		return nil, fmt.Errorf("landingjobs: decode: %w", err)
	}
	var out []job.Posting
	for _, it := range items {
		var cities []string
		for _, loc := range it.Locations {
			if loc.City != "" {
				cities = append(cities, loc.City)
			}
		}
		location := strings.Join(cities, ", ")
		if it.Remote {
			if location == "" {
				location = "Remote"
			} else {
				location += " (remote)"
			}
		}
		p := job.Posting{
			Source: l.name, SourceJobID: string(it.ID), URL: it.URL,
			Title: it.Title, Company: landingCompany(it.URL), Location: location,
			Description: strings.Join([]string{
				job.StripHTML(it.RoleDescription), job.StripHTML(it.MainReqs), job.StripHTML(it.NiceToHave),
			}, "\n"),
			PostedAt: job.ParseTime(it.PublishedAt),
		}
		if it.SalaryLow > 0 || it.SalaryHigh > 0 {
			p.Salary = job.Salary{Min: it.SalaryLow, Max: it.SalaryHigh, Currency: it.CurrencyCode, Period: "year"}
		}
		out = append(out, p)
	}
	return out, nil
}
