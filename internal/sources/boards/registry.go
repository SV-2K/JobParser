// Package boards holds the job-board adapters and their registry.
package boards

import (
	"fmt"

	"JobParser/internal/config"
	"JobParser/internal/sources"
)

type constructor func(c *sources.Client, conf config.Board) sources.Source

var registry = map[string]constructor{
	"remoteok":      newRemoteOK,
	"remotive":      newRemotive,
	"jobicy":        newJobicy,
	"himalayas":     newHimalayas,
	"hackernews":    newHackerNews,
	"nofluffjobs":   newNoFluff,
	"workingnomads": newWorkingNomads,
	"arbeitnow":     newArbeitnow,
	"landingjobs":   newLandingJobs,
	"themuse":       newTheMuse,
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
