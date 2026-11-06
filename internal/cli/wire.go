package cli

import (
	"fmt"
	"path/filepath"
	"time"

	"JobParser/internal/config"
	"JobParser/internal/filter"
	"JobParser/internal/rating"
	"JobParser/internal/rating/claudecli"
	"JobParser/internal/scan"
	"JobParser/internal/sources"
	"JobParser/internal/sources/ats"
	"JobParser/internal/sources/boards"
	"JobParser/internal/store"
)

// newClient builds the shared HTTP client from config.
func newClient(cfg *config.Config) *sources.Client {
	return sources.NewClient(cfg.HTTP.UserAgent, cfg.HTTP.Timeout, int64(cfg.HTTP.MaxBodyMB)<<20, nil)
}

// buildBoards builds the enabled job boards and RSS feeds.
func buildBoards(cfg *config.Config, c *sources.Client) ([]scan.Board, error) {
	var out []scan.Board
	for name, conf := range cfg.Sources.Boards {
		if !conf.Enabled {
			continue
		}
		src, err := boards.New(name, c, conf)
		if err != nil {
			return nil, fmt.Errorf("board %s: %w", name, err)
		}
		out = append(out, scan.Board{Source: src, Interval: conf.Interval})
	}
	for _, feed := range cfg.Sources.RSS {
		if !feed.Enabled {
			continue
		}
		out = append(out, scan.Board{Source: boards.NewRSS(feed, c), Interval: feed.Interval})
	}
	return out, nil
}

// buildATS builds the enabled careers-page systems.
func buildATS(cfg *config.Config, c *sources.Client) (map[string]scan.ATS, error) {
	out := map[string]scan.ATS{}
	for name, conf := range cfg.Sources.ATS {
		if !conf.Enabled {
			continue
		}
		src, err := ats.New(name, c, conf)
		if err != nil {
			return nil, fmt.Errorf("ats %s: %w", name, err)
		}
		out[name] = scan.ATS{Source: src, Interval: conf.Interval}
	}
	return out, nil
}

// buildDeps assembles everything one scan needs.
func buildDeps(cfg *config.Config, sec config.Secrets, st *store.Store, profile string) (scan.Deps, error) {
	client := newClient(cfg)
	bs, err := buildBoards(cfg, client)
	if err != nil {
		return scan.Deps{}, err
	}
	as, err := buildATS(cfg, client)
	if err != nil {
		return scan.Deps{}, err
	}
	return scan.Deps{
		Store:        st,
		Boards:       bs,
		ATS:          as,
		CompanySeeds: cfg.Companies,
		Discovery:    cfg.Discovery,
		Filter:       filter.NewTitle(cfg.Filter.Include, cfg.Filter.Exclude),
		Rater:        claudecli.New(cfg.LLM, filepath.Join(cfg.DataDir, "claude-work"), sec),
		Profile:      profile,
		Prefs:        rating.Prefs{HomeCountry: cfg.Person.HomeCountry, HomeCity: cfg.Person.HomeCity, Role: cfg.Person.Role},
		MaxPerRun:    cfg.Rating.MaxPerRun,
		MaxPerDay:    cfg.Rating.MaxPerDay,
		Now:          time.Now,
	}, nil
}
