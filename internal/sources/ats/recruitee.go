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

type recruitee struct{ c *sources.Client }

func (r *recruitee) ATS() string { return "recruitee" }

type recruiteeResponse struct {
	Offers []struct {
		ID              int64  `json:"id"`
		Title           string `json:"title"`
		CompanyName     string `json:"company_name"`
		CareersURL      string `json:"careers_url"`
		CareersApplyURL string `json:"careers_apply_url"`
		Location        string `json:"location"`
		Remote          bool   `json:"remote"`
		Description     string `json:"description"`
		Requirements    string `json:"requirements"`
		PublishedAt     string `json:"published_at"`
		Salary          *struct {
			Min      float64 `json:"min"`
			Max      float64 `json:"max"`
			Currency string  `json:"currency"`
			Period   string  `json:"period"`
		} `json:"salary"`
	} `json:"offers"`
}

func (r *recruitee) FetchCompany(ctx context.Context, slug string) ([]job.Posting, error) {
	body, err := r.c.Get(ctx, "https://"+url.PathEscape(slug)+".recruitee.com/api/offers/")
	if err != nil {
		return nil, err
	}
	var resp recruiteeResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("recruitee %s: %w", slug, err)
	}
	out := make([]job.Posting, 0, len(resp.Offers))
	for _, o := range resp.Offers {
		loc := o.Location
		if o.Remote {
			loc += " (remote)"
		}
		var desc []string
		for _, h := range []string{o.Description, o.Requirements} {
			if t := job.StripHTML(h); t != "" {
				desc = append(desc, t)
			}
		}
		p := job.Posting{
			Source:      "recruitee",
			SourceJobID: fmt.Sprintf("%s/%d", slug, o.ID),
			URL:         o.CareersURL,
			ApplyURL:    o.CareersApplyURL,
			Title:       o.Title,
			Company:     o.CompanyName,
			Location:    loc,
			Description: strings.Join(desc, "\n"),
			PostedAt:    job.ParseTime(o.PublishedAt),
		}
		if s := o.Salary; s != nil && (s.Min > 0 || s.Max > 0) {
			p.Salary = job.Salary{Min: s.Min, Max: s.Max, Currency: s.Currency, Period: s.Period}
		}
		out = append(out, p)
	}
	return out, nil
}
