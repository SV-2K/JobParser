package ats

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"JobParser/internal/config"
	"JobParser/internal/job"
	"JobParser/internal/sources"
)

const (
	workdayPageSize = 20
	workdayMaxPages = 5
)

type workday struct {
	c    *sources.Client
	conf config.ATSConf
}

func (w *workday) ATS() string { return "workday" }

// workdayRef is parsed from "<host>/<site>[/<externalPath>]".
type workdayRef struct{ host, site, tenant, path string }

func parseWorkdayRef(s string) (workdayRef, error) {
	host, rest, _ := strings.Cut(s, "/")
	site, path, _ := strings.Cut(rest, "/")
	if host == "" || site == "" {
		return workdayRef{}, fmt.Errorf("workday: %q is not <host>/<site>", s)
	}
	if path != "" {
		path = "/" + path
	}
	tenant, _, _ := strings.Cut(host, ".")
	return workdayRef{host: host, site: site, tenant: tenant, path: path}, nil
}

type workdayRequest struct {
	AppliedFacets map[string]any `json:"appliedFacets"`
	Limit         int            `json:"limit"`
	Offset        int            `json:"offset"`
	SearchText    string         `json:"searchText"`
}

type workdayList struct {
	Total       int `json:"total"`
	JobPostings []struct {
		Title         string `json:"title"`
		ExternalPath  string `json:"externalPath"`
		LocationsText string `json:"locationsText"`
	} `json:"jobPostings"`
}

func (w *workday) FetchCompany(ctx context.Context, slug string) ([]job.Posting, error) {
	ref, err := parseWorkdayRef(slug)
	if err != nil {
		return nil, err
	}
	endpoint := "https://" + ref.host + "/wday/cxs/" + ref.tenant + "/" + ref.site + "/jobs"
	var out []job.Posting
	for page := 0; page < workdayMaxPages; page++ {
		offset := page * workdayPageSize
		body, err := w.c.PostJSON(ctx, endpoint, workdayRequest{
			AppliedFacets: map[string]any{}, Limit: workdayPageSize, Offset: offset, SearchText: w.conf.SearchText,
		})
		if err != nil {
			return nil, err
		}
		var resp workdayList
		if err := json.Unmarshal(body, &resp); err != nil {
			return nil, fmt.Errorf("workday %s: %w", slug, err)
		}
		for _, j := range resp.JobPostings {
			out = append(out, job.Posting{
				Source:      "workday",
				SourceJobID: slug + j.ExternalPath,
				URL:         "https://" + ref.host + "/" + ref.site + j.ExternalPath,
				Title:       j.Title,
				Company:     ref.tenant,
				Location:    j.LocationsText,
			})
		}
		if len(resp.JobPostings) == 0 || offset+workdayPageSize >= resp.Total {
			break
		}
	}
	return out, nil
}

// Detail loads the posting's CXS record for Description, PostedAt and URL.
func (w *workday) Detail(ctx context.Context, p job.Posting) (job.Posting, error) {
	ref, err := parseWorkdayRef(p.SourceJobID)
	if err != nil {
		return p, err
	}
	body, err := w.c.Get(ctx, "https://"+ref.host+"/wday/cxs/"+ref.tenant+"/"+ref.site+ref.path)
	if err != nil {
		return p, err
	}
	var resp struct {
		JobPostingInfo struct {
			JobDescription      string   `json:"jobDescription"`
			StartDate           string   `json:"startDate"`
			ExternalURL         string   `json:"externalUrl"`
			Location            string   `json:"location"`
			AdditionalLocations []string `json:"additionalLocations"`
		} `json:"jobPostingInfo"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return p, fmt.Errorf("workday %s: %w", p.SourceJobID, err)
	}
	info := resp.JobPostingInfo
	p.Description = job.StripHTML(info.JobDescription)
	p.PostedAt = job.ParseTime(info.StartDate)
	if info.ExternalURL != "" {
		p.URL = info.ExternalURL
	}
	// The list says only "3 Locations" for a multi-location posting.
	if info.Location != "" {
		p.Location = strings.Join(append([]string{info.Location}, info.AdditionalLocations...), "; ")
	}
	return p, nil
}
