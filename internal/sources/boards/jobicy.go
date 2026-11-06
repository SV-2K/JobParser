package boards

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"JobParser/internal/config"
	"JobParser/internal/job"
	"JobParser/internal/sources"
)

type jobicy struct{ base }

func newJobicy(c *sources.Client, conf config.Board) sources.Source {
	return jobicy{newBase("jobicy", "https://jobicy.com/api/v2/remote-jobs?count=100&tag=golang", c, conf)}
}

func (j jobicy) Fetch(ctx context.Context, _ time.Time) ([]job.Posting, error) {
	body, err := j.client.Get(ctx, j.url)
	if err != nil {
		return nil, err
	}
	var resp struct {
		Jobs []struct {
			ID             sources.FlexString `json:"id"`
			URL            string             `json:"url"`
			JobTitle       string             `json:"jobTitle"`
			CompanyName    string             `json:"companyName"`
			JobGeo         string             `json:"jobGeo"`
			JobDescription string             `json:"jobDescription"`
			PubDate        string             `json:"pubDate"`
			SalaryMin      float64            `json:"salaryMin"`
			SalaryMax      float64            `json:"salaryMax"`
			SalaryCurrency string             `json:"salaryCurrency"`
			SalaryPeriod   string             `json:"salaryPeriod"`
		} `json:"jobs"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("jobicy: decode: %w", err)
	}
	var out []job.Posting
	for _, it := range resp.Jobs {
		p := job.Posting{
			Source: j.name, SourceJobID: string(it.ID), URL: it.URL,
			Title: it.JobTitle, Company: it.CompanyName, Location: it.JobGeo,
			Description: job.StripHTML(it.JobDescription),
			PostedAt:    job.ParseTime(it.PubDate),
		}
		if it.SalaryMin > 0 || it.SalaryMax > 0 {
			p.Salary = job.Salary{Min: it.SalaryMin, Max: it.SalaryMax, Currency: it.SalaryCurrency,
				Period: salaryPeriod(it.SalaryPeriod)}
		}
		out = append(out, p)
	}
	return out, nil
}
