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
		ID              int64            `json:"id"`
		Title           string           `json:"title"`
		CompanyName     string           `json:"company_name"`
		CareersURL      string           `json:"careers_url"`
		CareersApplyURL string           `json:"careers_apply_url"`
		Location        string           `json:"location"`
		Remote          bool             `json:"remote"`
		Description     string           `json:"description"`
		Requirements    string           `json:"requirements"`
		PublishedAt     string           `json:"published_at"`
		Salary          *recruiteeSalary `json:"salary"`
	} `json:"offers"`
}

// recruiteeSalary tolerates min/max sent as numbers, numeric strings, "" or
// null; some companies send strings.
type recruiteeSalary struct {
	Min      sources.FlexNumber `json:"min"`
	Max      sources.FlexNumber `json:"max"`
	Currency string             `json:"currency"`
	Period   string             `json:"period"`
}

// salary maps the stated numbers; with none, it keeps any non-numeric value
// as Text rather than guessing a number.
func (s *recruiteeSalary) salary() job.Salary {
	if s == nil {
		return job.Salary{}
	}
	if s.Min.Value > 0 || s.Max.Value > 0 {
		return job.Salary{Min: s.Min.Value, Max: s.Max.Value, Currency: s.Currency, Period: s.Period}
	}
	var text []string
	for _, raw := range []string{s.Min.Raw, s.Max.Raw} {
		if raw != "" {
			text = append(text, raw)
		}
	}
	if len(text) == 0 {
		return job.Salary{}
	}
	return job.Salary{Currency: s.Currency, Period: s.Period, Text: strings.Join(text, "–")}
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
			Salary:      o.Salary.salary(),
		}
		out = append(out, p)
	}
	return out, nil
}
