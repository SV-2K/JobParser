package boards

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"JobParser/internal/config"
	"JobParser/internal/job"
	"JobParser/internal/sources"
)

// sobesMaxPages bounds one run, the first one too: 5 pages of 100 reach back
// about a month for remote Go jobs.
const sobesMaxPages = 5

// sobesAPI is the backend that sobes.tech's own pages call. It has no
// published contract, so any field may be missing.
const sobesAPI = "https://backend.sobes.tech/api/vacancies"

// sobes reads the vacancies sobes.tech collects from Telegram job channels.
// The list omits the post text, so Detail fetches it per new job. Jobs it
// takes from other boards (no Telegram post) are skipped: those boards are
// read directly.
type sobes struct{ base }

func newSobes(c *sources.Client, conf config.Board) sources.Source {
	return sobes{newBase("sobes", sobesAPI+
		"?limit=100&skills=Go&workFormats=remote&excludeCountries=RU,UA,BY,US", c, conf)}
}

type sobesVacancy struct {
	ID             string   `json:"id"`
	URL            string   `json:"url"`
	Title          string   `json:"title"`
	Company        string   `json:"company"`
	Locations      []string `json:"locations"`
	Countries      []string `json:"countries"`
	RemoteRegions  []string `json:"remoteRegions"`
	SalaryFrom     float64  `json:"salaryFrom"`
	SalaryTo       float64  `json:"salaryTo"`
	SalaryCurrency string   `json:"salaryCurrency"`
	SalaryPeriod   string   `json:"salaryPeriod"`
	PostedAt       string   `json:"postedAt"`
	CreatedAt      string   `json:"createdAt"`
	RawPostText    string   `json:"rawPostText"`
}

type sobesPage struct {
	Vacancies  []sobesVacancy `json:"vacancies"`
	NextCursor string         `json:"nextCursor"`
}

// Fetch pages newest first. The cursor follows createdAt (when sobes.tech
// stored the post), so that is what stops the paging at since.
func (s sobes) Fetch(ctx context.Context, since time.Time) ([]job.Posting, error) {
	var out []job.Posting
	cursor := ""
	for range sobesMaxPages {
		u := s.url
		if cursor != "" {
			u += "&after=" + url.QueryEscape(cursor)
		}
		body, err := s.client.Get(ctx, u)
		if err != nil {
			return nil, err
		}
		var resp sobesPage
		if err := json.Unmarshal(body, &resp); err != nil {
			return nil, fmt.Errorf("sobes: decode: %w", err)
		}
		oldest := time.Time{}
		for _, v := range resp.Vacancies {
			if t := sobesTime(v.CreatedAt); !t.IsZero() && (oldest.IsZero() || t.Before(oldest)) {
				oldest = t
			}
			if v.ID == "" || v.URL == "" || v.Title == "" {
				continue
			}
			out = append(out, s.posting(v))
		}
		if resp.NextCursor == "" || oldest.IsZero() || !oldest.After(since) {
			break
		}
		cursor = resp.NextCursor
	}
	return out, nil
}

func (s sobes) posting(v sobesVacancy) job.Posting {
	p := job.Posting{
		Source: s.name, SourceJobID: v.ID, URL: v.URL,
		Title: strings.TrimSpace(v.Title), Company: strings.TrimSpace(v.Company),
		Location: sobesLocation(v), PostedAt: sobesTime(v.PostedAt),
	}
	if v.SalaryFrom > 0 || v.SalaryTo > 0 {
		p.Salary = job.Salary{Min: v.SalaryFrom, Max: v.SalaryTo, Currency: v.SalaryCurrency,
			Period: salaryPeriod(v.SalaryPeriod)}
	}
	return p
}

// Detail fills Description with the Telegram post's text.
func (s sobes) Detail(ctx context.Context, p job.Posting) (job.Posting, error) {
	body, err := s.client.Get(ctx, sobesAPI+"/"+url.PathEscape(p.SourceJobID))
	if err != nil {
		return p, err
	}
	var v sobesVacancy
	if err := json.Unmarshal(body, &v); err != nil {
		return p, fmt.Errorf("sobes: decode detail: %w", err)
	}
	text := strings.TrimSpace(v.RawPostText)
	if text == "" {
		return p, errors.New("sobes: detail has no post text")
	}
	p.Description = text
	return p, nil
}

var sobesRegions = map[string]string{
	"worldwide": "Worldwide", "europe": "Europe", "usa": "USA", "cis": "CIS",
	"russia": "Russia", "asia": "Asia", "latam": "LATAM", "emea": "EMEA",
}

// sobesLocation names where a remote job is open: the remote regions, else
// the countries, else the cities, as "Remote (Europe, EMEA)".
func sobesLocation(v sobesVacancy) string {
	places := make([]string, 0, len(v.RemoteRegions))
	for _, r := range v.RemoteRegions {
		if n, ok := sobesRegions[r]; ok {
			places = append(places, n)
		} else if r != "" {
			places = append(places, r)
		}
	}
	if len(places) == 0 {
		places = v.Countries
	}
	if len(places) == 0 {
		places = v.Locations
	}
	if len(places) == 0 {
		return "Remote"
	}
	return "Remote (" + strings.Join(places, ", ") + ")"
}

// sobesTime parses the backend's Postgres timestamps ("2026-11-24
// 17:44:01+00", with optional fractional seconds); zero when unparsable.
func sobesTime(s string) time.Time {
	t, err := time.Parse("2006-01-02 15:04:05.999999999-07", s)
	if err != nil {
		return time.Time{}
	}
	return t.UTC()
}
