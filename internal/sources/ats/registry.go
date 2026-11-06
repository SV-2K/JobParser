package ats

import (
	"fmt"

	"JobParser/internal/config"
	"JobParser/internal/sources"
)

// constructor builds a CompanySource for one careers-page system.
type constructor func(c *sources.Client, conf config.ATSConf) sources.CompanySource

// registry maps an ATS name to its adapter constructor.
var registry = map[string]constructor{
	"greenhouse":      func(c *sources.Client, _ config.ATSConf) sources.CompanySource { return &greenhouse{c: c} },
	"lever":           func(c *sources.Client, _ config.ATSConf) sources.CompanySource { return &lever{c: c} },
	"ashby":           func(c *sources.Client, _ config.ATSConf) sources.CompanySource { return &ashby{c: c} },
	"workable":        func(c *sources.Client, _ config.ATSConf) sources.CompanySource { return &workable{c: c} },
	"smartrecruiters": func(c *sources.Client, _ config.ATSConf) sources.CompanySource { return &smartRecruiters{c: c} },
	"recruitee":       func(c *sources.Client, _ config.ATSConf) sources.CompanySource { return &recruitee{c: c} },
	"personio":        func(c *sources.Client, _ config.ATSConf) sources.CompanySource { return &personio{c: c} },
	"breezy":          func(c *sources.Client, _ config.ATSConf) sources.CompanySource { return &breezy{c: c} },
	"workday":         func(c *sources.Client, conf config.ATSConf) sources.CompanySource { return &workday{c: c, conf: conf} },
}

// New returns the careers-page adapter registered under name.
func New(name string, c *sources.Client, conf config.ATSConf) (sources.CompanySource, error) {
	ctor, ok := registry[name]
	if !ok {
		return nil, fmt.Errorf("unknown ats %q", name)
	}
	return ctor(c, conf), nil
}
