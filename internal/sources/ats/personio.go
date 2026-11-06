package ats

import (
	"context"
	"encoding/xml"
	"fmt"
	"net/url"
	"strings"

	"JobParser/internal/job"
	"JobParser/internal/sources"
)

type personio struct{ c *sources.Client }

func (p *personio) ATS() string { return "personio" }

type personioFeed struct {
	Positions []struct {
		ID           string `xml:"id"`
		Office       string `xml:"office"`
		Name         string `xml:"name"`
		Descriptions []struct {
			Name  string `xml:"name"`
			Value string `xml:"value"`
		} `xml:"jobDescriptions>jobDescription"`
		CreatedAt string `xml:"createdAt"`
	} `xml:"position"`
}

func (p *personio) FetchCompany(ctx context.Context, slug string) ([]job.Posting, error) {
	base := "https://" + url.PathEscape(slug) + ".jobs.personio.de"
	body, err := p.c.Get(ctx, base+"/xml")
	if err != nil {
		return nil, err
	}
	var feed personioFeed
	if err := xml.Unmarshal(body, &feed); err != nil {
		return nil, fmt.Errorf("personio %s: %w", slug, err)
	}
	out := make([]job.Posting, 0, len(feed.Positions))
	for _, x := range feed.Positions {
		parts := make([]string, 0, len(x.Descriptions))
		for _, d := range x.Descriptions {
			parts = append(parts, d.Name+"\n"+job.StripHTML(d.Value))
		}
		out = append(out, job.Posting{
			Source:      "personio",
			SourceJobID: slug + "/" + x.ID,
			URL:         base + "/job/" + x.ID,
			Title:       x.Name,
			Company:     slug,
			Location:    x.Office,
			Description: strings.Join(parts, "\n"),
			PostedAt:    job.ParseTime(x.CreatedAt),
		})
	}
	return out, nil
}
