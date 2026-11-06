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

const (
	nofluffMaxPages  = 5
	nofluffDetailURL = "https://nofluffjobs.com/api/posting/"
)

type nofluff struct{ base }

func newNoFluff(c *sources.Client, conf config.Board) sources.Source {
	return nofluff{newBase("nofluffjobs", "https://nofluffjobs.com/api/search/posting", c, conf)}
}

type nofluffPage struct {
	TotalPages int `json:"totalPages"`
	Postings   []struct {
		ID          string `json:"id"`
		URL         string `json:"url"`
		Title       string `json:"title"`
		Name        string `json:"name"`
		FullyRemote bool   `json:"fullyRemote"`
		Posted      int64  `json:"posted"`
		Location    struct {
			Places []struct {
				City string `json:"city"`
			} `json:"places"`
		} `json:"location"`
		Salary *struct {
			From     float64 `json:"from"`
			To       float64 `json:"to"`
			Currency string  `json:"currency"`
			Period   string  `json:"period"`
			Type     string  `json:"type"`
		} `json:"salary"`
	} `json:"postings"`
}

func (n nofluff) Fetch(ctx context.Context, since time.Time) ([]job.Posting, error) {
	var out []job.Posting
	for page := 1; page <= nofluffMaxPages; page++ {
		u := fmt.Sprintf("%s?page=%d&salaryCurrency=EUR&salaryPeriod=month&region=pl&language=en-GB", n.url, page)
		body := map[string]any{
			"criteriaSearch": map[string]any{"requirement": []string{"Go"}, "category": []string{"backend"}},
			"page":           page,
		}
		raw, err := n.client.PostJSON(ctx, u, body)
		if err != nil {
			return nil, err
		}
		var resp nofluffPage
		if err := json.Unmarshal(raw, &resp); err != nil {
			return nil, fmt.Errorf("nofluffjobs: decode: %w", err)
		}
		for _, it := range resp.Postings {
			p := job.Posting{
				Source: n.name, SourceJobID: it.ID, URL: "https://nofluffjobs.com/job/" + it.URL,
				Title: it.Title, Company: it.Name,
			}
			if it.FullyRemote {
				p.Location = "Remote (Poland)"
			} else {
				var cities []string
				for _, pl := range it.Location.Places {
					if pl.City != "" {
						cities = append(cities, pl.City)
					}
				}
				p.Location = strings.Join(cities, ", ")
			}
			if it.Posted > 0 {
				p.PostedAt = time.UnixMilli(it.Posted).UTC()
			}
			if s := it.Salary; s != nil && (s.From > 0 || s.To > 0) {
				period := strings.ToLower(s.Period)
				if s.Type != "" {
					period += " (" + s.Type + ")"
				}
				p.Salary = job.Salary{Min: s.From, Max: s.To, Currency: s.Currency, Period: period}
			}
			out = append(out, p)
		}
		if page >= resp.TotalPages {
			break
		}
	}
	return out, nil
}

// Detail fetches the posting body and fills Description.
func (n nofluff) Detail(ctx context.Context, p job.Posting) (job.Posting, error) {
	raw, err := n.client.Get(ctx, nofluffDetailURL+p.SourceJobID)
	if err != nil {
		return p, err
	}
	var resp struct {
		Details      struct{ Description string } `json:"details"`
		Requirements struct{ Description string } `json:"requirements"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return p, fmt.Errorf("nofluffjobs: decode detail: %w", err)
	}
	p.Description = job.StripHTML(resp.Details.Description) + "\n" + job.StripHTML(resp.Requirements.Description)
	return p, nil
}
