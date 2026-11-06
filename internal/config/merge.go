package config

import (
	"time"

	"go.yaml.in/yaml/v3"
)

// Patch types use pointers so that only fields present in the user's YAML
// overwrite the defaults already in place.
type boardPatch struct {
	Enabled  *bool          `yaml:"enabled"`
	Interval *time.Duration `yaml:"interval"`
	URL      *string        `yaml:"url"`
}

type feedPatch struct {
	Name        string         `yaml:"name"`
	URL         *string        `yaml:"url"`
	Enabled     *bool          `yaml:"enabled"`
	Interval    *time.Duration `yaml:"interval"`
	TitleFormat *string        `yaml:"title_format"`
}

type atsPatch struct {
	Enabled    *bool          `yaml:"enabled"`
	Interval   *time.Duration `yaml:"interval"`
	SearchText *string        `yaml:"search_text"`
}

type sourcesPatch struct {
	Boards map[string]boardPatch `yaml:"boards"`
	RSS    []feedPatch           `yaml:"rss"`
	ATS    map[string]atsPatch   `yaml:"ats"`
}

// UnmarshalYAML overlays user entries onto the entries already in s (the
// defaults), field by field, instead of replacing whole entries.
func (s *Sources) UnmarshalYAML(n *yaml.Node) error {
	var p sourcesPatch
	if err := n.Decode(&p); err != nil {
		return err
	}
	if s.Boards == nil {
		s.Boards = map[string]Board{}
	}
	for name, bp := range p.Boards {
		b := s.Boards[name]
		setIf(&b.Enabled, bp.Enabled)
		setIf(&b.Interval, bp.Interval)
		setIf(&b.URL, bp.URL)
		s.Boards[name] = b
	}
	if s.ATS == nil {
		s.ATS = map[string]ATSConf{}
	}
	for name, ap := range p.ATS {
		a := s.ATS[name]
		setIf(&a.Enabled, ap.Enabled)
		setIf(&a.Interval, ap.Interval)
		setIf(&a.SearchText, ap.SearchText)
		s.ATS[name] = a
	}
	// Copy so appends never alias a slice shared with another Config.
	feeds := append([]Feed(nil), s.RSS...)
	for _, fp := range p.RSS {
		idx := -1
		for i := range feeds {
			if feeds[i].Name == fp.Name {
				idx = i
				break
			}
		}
		if idx < 0 {
			feeds = append(feeds, Feed{Name: fp.Name, Enabled: true, Interval: time.Hour})
			idx = len(feeds) - 1
		}
		f := &feeds[idx]
		setIf(&f.URL, fp.URL)
		setIf(&f.Enabled, fp.Enabled)
		setIf(&f.Interval, fp.Interval)
		setIf(&f.TitleFormat, fp.TitleFormat)
	}
	s.RSS = feeds
	return nil
}

func setIf[T any](dst *T, src *T) {
	if src != nil {
		*dst = *src
	}
}
