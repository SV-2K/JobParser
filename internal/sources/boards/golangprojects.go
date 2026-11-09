package boards

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"regexp"
	"strings"
	"time"

	"github.com/mmcdole/gofeed"

	"JobParser/internal/config"
	"JobParser/internal/job"
	"JobParser/internal/sources"
)

// golangProjects reads the golangprojects.com feed. Its items carry only a
// short teaser and say "Remote" without the region a remote job is open to,
// so Detail reads the job page for the full description and location.
type golangProjects struct{ base }

func newGolangProjects(c *sources.Client, conf config.Board) sources.Source {
	return golangProjects{newBase("golangprojects", "https://www.golangprojects.com/rss.xml", c, conf)}
}

func (g golangProjects) Fetch(ctx context.Context, _ time.Time) ([]job.Posting, error) {
	body, err := g.client.Get(ctx, g.url)
	if err != nil {
		return nil, err
	}
	feed, err := gofeed.NewParser().ParseString(string(body))
	if err != nil {
		return nil, fmt.Errorf("golangprojects: parse feed: %w", err)
	}
	out := make([]job.Posting, 0, len(feed.Items))
	for _, it := range feed.Items {
		out = append(out, g.posting(it))
	}
	return out, nil
}

// maxLocationPrefix bounds the "Location - " prefix of a feed description, so
// a teaser that merely contains " - " is not read as a place.
const maxLocationPrefix = 60

func (g golangProjects) posting(it *gofeed.Item) job.Posting {
	// The live feed separates title and company with non-breaking spaces.
	title := strings.ReplaceAll(it.Title, " ", " ")
	p := job.Posting{Source: g.name, SourceJobID: it.GUID, URL: it.Link, Title: title}
	if p.SourceJobID == "" {
		p.SourceJobID = it.Link
	}
	if it.PublishedParsed != nil {
		p.PostedAt = it.PublishedParsed.UTC()
	}
	desc := job.StripHTML(it.Description)
	i := strings.LastIndex(title, " @ ")
	if i < 0 {
		p.FreeText, p.Description = true, desc
		return p
	}
	p.Title, p.Company = strings.TrimSpace(title[:i]), strings.TrimSpace(title[i+3:])
	if loc, rest, ok := strings.Cut(desc, " - "); ok && loc != "" && len(loc) <= maxLocationPrefix && !strings.Contains(loc, "\n") {
		p.Location, desc = strings.TrimSpace(loc), strings.TrimSpace(rest)
	}
	p.Description = desc
	return p
}

// Detail replaces the teaser with the page's full description and the feed's
// location with the page's breadcrumb, such as "Remote › 100% remote position
// (in the US)". A free-text posting also takes the page's title and company.
func (g golangProjects) Detail(ctx context.Context, p job.Posting) (job.Posting, error) {
	body, err := g.client.Get(ctx, p.URL)
	if err != nil {
		return p, err
	}
	page := string(body)
	jp := jobPostingLD(page)
	loc := breadcrumbLocation(page)
	desc := job.StripHTML(jp.Description)
	if desc == "" && loc == "" {
		return p, errors.New("golangprojects: no job details on the page")
	}
	if desc != "" {
		p.Description = desc
	}
	if loc != "" {
		p.Location = loc
	}
	if p.FreeText && jp.Title != "" && jp.HiringOrganization.Name != "" {
		p.Title, p.Company, p.FreeText = jp.Title, jp.HiringOrganization.Name, false
	}
	return p, nil
}

// ldJobPosting is the part of a schema.org JobPosting that Detail reads.
type ldJobPosting struct {
	Type               string `json:"@type"`
	Title              string `json:"title"`
	Description        string `json:"description"`
	HiringOrganization struct {
		Name string `json:"name"`
	} `json:"hiringOrganization"`
}

var ldScriptRe = regexp.MustCompile(`(?s)<script type="application/ld\+json">(.*?)</script>`)

// jobPostingLD returns the page's first JSON-LD JobPosting, or a zero value.
func jobPostingLD(page string) ldJobPosting {
	for _, m := range ldScriptRe.FindAllStringSubmatch(page, -1) {
		var jp ldJobPosting
		if json.Unmarshal([]byte(m[1]), &jp) == nil && jp.Type == "JobPosting" {
			return jp
		}
	}
	return ldJobPosting{}
}

var (
	pageTagRe = regexp.MustCompile(`<[^>]*>`)
	// flagRe matches regional-indicator letters, which pair into flag emoji.
	flagRe = regexp.MustCompile(`[\x{1F1E6}-\x{1F1FF}]`)
)

// maxLocationLen bounds a breadcrumb location; anything longer means the page
// layout changed and the text is not a location.
const maxLocationLen = 120

// breadcrumbLocation reads the place line under the job title: the breadcrumb
// after the title's </h2>, up to "(Posted …)" or, on pages without a date,
// the next line break. Flags are dropped and the parts joined with " › ". It
// returns "" when the page has no such line.
func breadcrumbLocation(page string) string {
	i := strings.Index(page, "schema.org/BreadcrumbList")
	if i < 0 {
		return ""
	}
	rest := page[i:]
	j := strings.Index(rest, "</h2>")
	if j < 0 {
		return ""
	}
	rest = rest[j+len("</h2>"):]
	end := -1
	for _, marker := range []string{"(Posted", "<br"} {
		if k := strings.Index(rest, marker); k >= 0 && (end < 0 || k < end) {
			end = k
		}
	}
	if end < 0 {
		return ""
	}
	text := html.UnescapeString(pageTagRe.ReplaceAllString(rest[:end], " "))
	text = flagRe.ReplaceAllString(strings.ReplaceAll(text, " ", " "), "")
	var parts []string
	for _, part := range strings.Split(text, "›") {
		if part = strings.Join(strings.Fields(part), " "); part != "" {
			parts = append(parts, part)
		}
	}
	loc := strings.Join(parts, " › ")
	if len(loc) > maxLocationLen {
		return ""
	}
	return loc
}
