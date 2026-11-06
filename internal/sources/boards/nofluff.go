package boards

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"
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

// nofluffPage is one page of search results. Its "salary" is deliberately not
// decoded: the search requires salaryCurrency (HTTP 400 without it) and
// converts every salary into that currency and salaryPeriod, so it is never
// the posting's own figure. Detail takes the original from the posting record.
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
	} `json:"postings"`
}

// Fetch lists matching postings without salaries (see nofluffPage).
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
			out = append(out, p)
		}
		if page >= resp.TotalPages {
			break
		}
	}
	return out, nil
}

// nofluffSalary is the posting record's essentials.originalSalary: the amounts
// in the currency and period the posting states, keyed by contract type.
type nofluffSalary struct {
	Currency    string `json:"currency"`
	DisclosedAt string `json:"disclosedAt"`
	Types       map[string]struct {
		Period string    `json:"period"`
		Range  []float64 `json:"range"`
	} `json:"types"`
}

// nofluffContractRank orders contract types: B2B, then permanent, then the
// rest by name, so the same record always yields the same salary.
func nofluffContractRank(t string) int {
	switch t {
	case "b2b":
		return 0
	case "permanent":
		return 1
	}
	return 2
}

// salary returns the first contract type with a non-zero range, unconverted.
func (s *nofluffSalary) salary() job.Salary {
	if s == nil || (s.DisclosedAt != "" && !strings.EqualFold(s.DisclosedAt, "VISIBLE")) {
		return job.Salary{}
	}
	types := make([]string, 0, len(s.Types))
	for t := range s.Types {
		types = append(types, t)
	}
	slices.SortFunc(types, func(a, b string) int {
		return cmp.Or(cmp.Compare(nofluffContractRank(a), nofluffContractRank(b)), strings.Compare(a, b))
	})
	for _, t := range types {
		r := s.Types[t].Range
		var from, to float64
		if len(r) > 0 {
			from = r[0]
		}
		if len(r) > 1 {
			to = r[1]
		}
		if from <= 0 && to <= 0 {
			continue
		}
		period := strings.TrimSpace(strings.ToLower(s.Types[t].Period) + " (" + t + ")")
		return job.Salary{Min: from, Max: to, Currency: s.Currency, Period: period}
	}
	return job.Salary{}
}

// Detail fetches the posting record and fills Description and Salary. Salary
// always comes from the record's original salary, replacing any on p.
func (n nofluff) Detail(ctx context.Context, p job.Posting) (job.Posting, error) {
	raw, err := n.client.Get(ctx, nofluffDetailURL+p.SourceJobID)
	if err != nil {
		return p, err
	}
	var resp struct {
		Details      struct{ Description string } `json:"details"`
		Requirements struct{ Description string } `json:"requirements"`
		Essentials   struct {
			OriginalSalary *nofluffSalary `json:"originalSalary"`
		} `json:"essentials"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return p, fmt.Errorf("nofluffjobs: decode detail: %w", err)
	}
	p.Description = job.StripHTML(resp.Details.Description) + "\n" + job.StripHTML(resp.Requirements.Description)
	p.Salary = resp.Essentials.OriginalSalary.salary()
	return p, nil
}
