// Package boards holds the job-board adapters and their registry.
package boards

import (
	"fmt"
	"strings"

	"JobParser/internal/config"
	"JobParser/internal/sources"
)

type constructor func(c *sources.Client, conf config.Board) sources.Source

var registry = map[string]constructor{
	"remoteok":       newRemoteOK,
	"remotive":       newRemotive,
	"jobicy":         newJobicy,
	"himalayas":      newHimalayas,
	"hackernews":     newHackerNews,
	"nofluffjobs":    newNoFluff,
	"workingnomads":  newWorkingNomads,
	"arbeitnow":      newArbeitnow,
	"landingjobs":    newLandingJobs,
	"themuse":        newTheMuse,
	"golangprojects": newGolangProjects,
	"jooble":         newJooble,
	"serpapi":        newSerpAPI,
	"sobes":          newSobes,
}

// New builds the board adapter registered under name.
func New(name string, c *sources.Client, conf config.Board) (sources.Source, error) {
	ctor, ok := registry[name]
	if !ok {
		return nil, fmt.Errorf("unknown board %q", name)
	}
	return ctor(c, conf), nil
}

// base carries what every adapter shares.
type base struct {
	name   string
	url    string
	client *sources.Client
}

func newBase(name, defaultURL string, c *sources.Client, conf config.Board) base {
	u := defaultURL
	if conf.URL != "" {
		u = conf.URL
	}
	return base{name: name, url: u, client: c}
}

func (b base) Name() string { return b.name }

// salaryPeriod maps a stated pay period ("yearly", "annual", "Month") to
// year, month, week, day or hour; any other value is only lowercased.
func salaryPeriod(s string) string {
	switch p := strings.ToLower(strings.TrimSpace(s)); p {
	case "yearly", "annual", "annually":
		return "year"
	case "monthly":
		return "month"
	case "weekly":
		return "week"
	case "daily":
		return "day"
	case "hourly":
		return "hour"
	default:
		return p
	}
}
