package ats

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"JobParser/internal/job"
	"JobParser/internal/sources"
)

const (
	srPageSize = 100
	srMaxPages = 5
)

type smartRecruiters struct{ c *sources.Client }

func (s *smartRecruiters) ATS() string { return "smartrecruiters" }

type srList struct {
	TotalFound int `json:"totalFound"`
	Content    []struct {
		ID      string `json:"id"`
		Name    string `json:"name"`
		Company struct {
			Name string `json:"name"`
		} `json:"company"`
		Location struct {
			City    string `json:"city"`
			Country string `json:"country"`
			Remote  bool   `json:"remote"`
		} `json:"location"`
		ReleasedDate string `json:"releasedDate"`
	} `json:"content"`
}

func (s *smartRecruiters) FetchCompany(ctx context.Context, slug string) ([]job.Posting, error) {
	var out []job.Posting
	for page := 0; page < srMaxPages; page++ {
		offset := page * srPageSize
		u := "https://api.smartrecruiters.com/v1/companies/" + url.PathEscape(slug) +
			"/postings?limit=" + strconv.Itoa(srPageSize) + "&offset=" + strconv.Itoa(offset)
		body, err := s.c.Get(ctx, u)
		if err != nil {
			return nil, err
		}
		var resp srList
		if err := json.Unmarshal(body, &resp); err != nil {
			return nil, fmt.Errorf("smartrecruiters %s: %w", slug, err)
		}
		for _, j := range resp.Content {
			var parts []string
			for _, v := range []string{j.Location.City, j.Location.Country} {
				if v != "" {
					parts = append(parts, v)
				}
			}
			loc := strings.Join(parts, ", ")
			if j.Location.Remote {
				loc += " (remote)"
			}
			out = append(out, job.Posting{
				Source:      "smartrecruiters",
				SourceJobID: slug + "/" + j.ID,
				URL:         "https://jobs.smartrecruiters.com/" + slug + "/" + j.ID,
				Title:       j.Name,
				Company:     j.Company.Name,
				Location:    loc,
				PostedAt:    job.ParseTime(j.ReleasedDate),
			})
		}
		if len(resp.Content) == 0 || offset+srPageSize >= resp.TotalFound {
			break
		}
	}
	return out, nil
}

type srSection struct {
	Text string `json:"text"`
}

type srDetail struct {
	PostingURL string `json:"postingUrl"`
	JobAd      struct {
		Sections struct {
			JobDescription        srSection `json:"jobDescription"`
			Qualifications        srSection `json:"qualifications"`
			AdditionalInformation srSection `json:"additionalInformation"`
		} `json:"sections"`
	} `json:"jobAd"`
}

// Detail fetches the full description of one posting.
func (s *smartRecruiters) Detail(ctx context.Context, p job.Posting) (job.Posting, error) {
	slug, id, ok := strings.Cut(p.SourceJobID, "/")
	if !ok {
		return p, fmt.Errorf("smartrecruiters: bad source job id %q", p.SourceJobID)
	}
	body, err := s.c.Get(ctx, "https://api.smartrecruiters.com/v1/companies/"+url.PathEscape(slug)+"/postings/"+url.PathEscape(id))
	if err != nil {
		return p, err
	}
	var d srDetail
	if err := json.Unmarshal(body, &d); err != nil {
		return p, fmt.Errorf("smartrecruiters %s: %w", p.SourceJobID, err)
	}
	var parts []string
	sec := d.JobAd.Sections
	for _, t := range []string{sec.JobDescription.Text, sec.Qualifications.Text, sec.AdditionalInformation.Text} {
		if t = job.StripHTML(t); t != "" {
			parts = append(parts, t)
		}
	}
	p.Description = strings.Join(parts, "\n")
	if d.PostingURL != "" {
		p.URL = d.PostingURL
	}
	return p, nil
}
