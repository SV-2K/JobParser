package boards

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"

	"JobParser/internal/config"
	"JobParser/internal/job"
	"JobParser/internal/sources"
)

const (
	hnThreadPrefix = "Ask HN: Who is hiring?"
	hnTitleMax     = 120
	hnMaxPages     = 20
)

type hackerNews struct{ base }

func newHackerNews(c *sources.Client, conf config.Board) sources.Source {
	return hackerNews{newBase("hackernews",
		"https://hn.algolia.com/api/v1/search_by_date?tags=story,author_whoishiring&hitsPerPage=10", c, conf)}
}

type hnStories struct {
	Hits []struct {
		ObjectID string `json:"objectID"`
		Title    string `json:"title"`
	} `json:"hits"`
}

type hnComments struct {
	Hits []struct {
		ObjectID    string `json:"objectID"`
		ParentID    int64  `json:"parent_id"`
		StoryID     int64  `json:"story_id"`
		CommentText string `json:"comment_text"`
		CreatedAtI  int64  `json:"created_at_i"`
	} `json:"hits"`
	NbPages int `json:"nbPages"`
}

func (h hackerNews) Fetch(ctx context.Context, _ time.Time) ([]job.Posting, error) {
	body, err := h.client.Get(ctx, h.url)
	if err != nil {
		return nil, err
	}
	var stories hnStories
	if err := json.Unmarshal(body, &stories); err != nil {
		return nil, fmt.Errorf("hackernews: decode: %w", err)
	}
	storyID := ""
	for _, s := range stories.Hits {
		if strings.HasPrefix(s.Title, hnThreadPrefix) {
			storyID = s.ObjectID
			break
		}
	}
	if storyID == "" {
		return nil, fmt.Errorf("hackernews: no %q thread found", hnThreadPrefix)
	}

	root, err := url.Parse(h.url)
	if err != nil {
		return nil, fmt.Errorf("hackernews: bad url: %w", err)
	}
	commentsURL := fmt.Sprintf("%s://%s/api/v1/search?tags=comment,story_%s&hitsPerPage=1000",
		root.Scheme, root.Host, storyID)

	var out []job.Posting
	for page := 0; page < hnMaxPages; page++ {
		body, err := h.client.Get(ctx, fmt.Sprintf("%s&page=%d", commentsURL, page))
		if err != nil {
			return nil, err
		}
		var resp hnComments
		if err := json.Unmarshal(body, &resp); err != nil {
			return nil, fmt.Errorf("hackernews: decode: %w", err)
		}
		for _, it := range resp.Hits {
			if it.ParentID != it.StoryID || it.CommentText == "" {
				continue
			}
			desc := job.StripHTML(it.CommentText)
			if desc == "" {
				continue
			}
			p := job.Posting{
				Source: h.name, SourceJobID: it.ObjectID,
				URL:         "https://news.ycombinator.com/item?id=" + it.ObjectID,
				Title:       hnTitle(desc),
				Description: desc,
				FreeText:    true,
			}
			if it.CreatedAtI > 0 {
				p.PostedAt = time.Unix(it.CreatedAtI, 0).UTC()
			}
			out = append(out, p)
		}
		if page+1 >= resp.NbPages {
			break
		}
	}
	return out, nil
}

// hnTitle is the first line of desc cut to hnTitleMax runes, without a marker.
func hnTitle(desc string) string {
	line, _, _ := strings.Cut(desc, "\n")
	if r := []rune(line); len(r) > hnTitleMax {
		return string(r[:hnTitleMax])
	}
	return line
}
