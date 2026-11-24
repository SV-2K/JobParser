// Package config loads and validates the JobParser YAML configuration.
package config

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

// Config is the full application configuration.
type Config struct {
	Dir         string              `yaml:"-"` // absolute dir of the loaded file
	DataDir     string              `yaml:"data_dir"`
	SecretsFile string              `yaml:"secrets_file"`
	Person      Person              `yaml:"person"`
	LLM         LLM                 `yaml:"llm"`
	Rating      Rating              `yaml:"rating"`
	Filter      Filter              `yaml:"filter"`
	Server      Server              `yaml:"server"`
	HTTP        HTTP                `yaml:"http"`
	Sources     Sources             `yaml:"sources"`
	Companies   map[string][]string `yaml:"companies"` // ats name -> slugs
	Discovery   Discovery           `yaml:"discovery"`
}

type Person struct {
	HomeCountry string `yaml:"home_country"`
	HomeCity    string `yaml:"home_city"`
	Role        string `yaml:"role"`
	Resume      string `yaml:"resume"`
	Profile     string `yaml:"profile"`
}

type LLM struct {
	Backend    string        `yaml:"backend"`
	Model      string        `yaml:"model"`
	ClaudePath string        `yaml:"claude_path"`
	Timeout    time.Duration `yaml:"timeout"`
}

type Weights struct {
	Tech       float64 `yaml:"tech"`
	Experience float64 `yaml:"experience"`
	Domain     float64 `yaml:"domain"`
}

type Rating struct {
	Weights          Weights `yaml:"weights"`
	EnglishC1Penalty int     `yaml:"english_c1_penalty"`
	MaxPerRun        int     `yaml:"max_per_run"`
	MaxPerDay        int     `yaml:"max_per_day"`
	RerateWindowDays int     `yaml:"rerate_window_days"`
}

type Filter struct {
	Include []string `yaml:"include"`
	Exclude []string `yaml:"exclude"`
	// ExcludeLocations hides jobs whose location names any of these places
	// (whole words, any case); such jobs are never rated.
	ExcludeLocations []string `yaml:"exclude_locations"`
	// ExcludeUSOnly hides jobs whose location names only US places
	// ("Remote, United States", "Boston, MA, USA"); default true.
	ExcludeUSOnly bool `yaml:"exclude_us_only"`
}

type Server struct {
	Addr string `yaml:"addr"`
}

// HTTP configures the shared HTTP client. Before fetching, a scan waits up to
// NetworkWait for any of ProbeHosts to accept a TCP connection on port 443
// (0 disables the wait).
type HTTP struct {
	UserAgent   string        `yaml:"user_agent"`
	Timeout     time.Duration `yaml:"timeout"`
	MaxBodyMB   int           `yaml:"max_body_mb"`
	NetworkWait time.Duration `yaml:"network_wait"`
	ProbeHosts  []string      `yaml:"probe_hosts"`
}

type Sources struct {
	Boards map[string]Board   `yaml:"boards"`
	RSS    []Feed             `yaml:"rss"`
	ATS    map[string]ATSConf `yaml:"ats"`
}

// Board configures a job-board adapter. An empty URL means the adapter default.
// APIKey comes from the secrets file, never from the config file.
type Board struct {
	Enabled  bool          `yaml:"enabled"`
	Interval time.Duration `yaml:"interval"`
	URL      string        `yaml:"url"`
	APIKey   string        `yaml:"-"`
}

// Feed configures an RSS source. TitleFormat is "company: title", "free_text" or "".
type Feed struct {
	Name        string        `yaml:"name"`
	URL         string        `yaml:"url"`
	Enabled     bool          `yaml:"enabled"`
	Interval    time.Duration `yaml:"interval"`
	TitleFormat string        `yaml:"title_format"`
}

// ATSConf configures a careers-page system. SearchText is used by workday only.
type ATSConf struct {
	Enabled    bool          `yaml:"enabled"`
	Interval   time.Duration `yaml:"interval"`
	SearchText string        `yaml:"search_text"`
}

type Discovery struct {
	Enabled        bool          `yaml:"enabled"`
	Interval       time.Duration `yaml:"interval"`
	QuietAfterDays int           `yaml:"quiet_after_days"`
	QuietInterval  time.Duration `yaml:"quiet_interval"`
}

// minRemotiveInterval is Remotive's documented rate limit.
const minRemotiveInterval = 6 * time.Hour

// minSerpAPIInterval keeps the serpapi board within SerpApi's free plan of
// 250 searches a month: two searches a run (one per query), three runs a day,
// is 180.
const minSerpAPIInterval = 8 * time.Hour

// Default returns the built-in configuration.
func Default() Config {
	boards := map[string]Board{}
	for _, name := range []string{
		"remoteok", "remotive", "jobicy", "himalayas", "workingnomads",
		"arbeitnow", "landingjobs", "nofluffjobs", "hackernews", "themuse", "golangprojects", "sobes",
	} {
		boards[name] = Board{Enabled: true, Interval: time.Hour}
	}
	boards["remotive"] = Board{Enabled: true, Interval: 6 * time.Hour}
	boards["hackernews"] = Board{Enabled: true, Interval: 6 * time.Hour}
	boards["themuse"] = Board{Enabled: false, Interval: 6 * time.Hour}
	boards["jooble"] = Board{Enabled: true, Interval: 6 * time.Hour}
	boards["serpapi"] = Board{Enabled: true, Interval: minSerpAPIInterval}

	feed := func(name, url, format string) Feed {
		return Feed{Name: name, URL: url, Enabled: true, Interval: time.Hour, TitleFormat: format}
	}
	ats := map[string]ATSConf{}
	for _, name := range []string{
		"greenhouse", "lever", "ashby", "workable", "smartrecruiters",
		"recruitee", "personio", "breezy", "workday",
	} {
		ats[name] = ATSConf{Enabled: true, Interval: time.Hour}
	}
	ats["workday"] = ATSConf{Enabled: true, Interval: time.Hour, SearchText: "golang"}

	return Config{
		DataDir:     "data",
		SecretsFile: "secrets.yaml",
		Person:      Person{Role: "backend"},
		LLM:         LLM{Backend: "claude-cli", Model: "haiku", ClaudePath: "claude", Timeout: 2 * time.Minute},
		Rating: Rating{
			Weights:          Weights{Tech: 0.4, Experience: 0.3, Domain: 0.3},
			EnglishC1Penalty: 10,
			MaxPerRun:        30,
			MaxPerDay:        300,
			RerateWindowDays: 30,
		},
		Filter: Filter{
			Include: []string{
				"engineer", "developer", "programmer", "golang", "go", "backend", "back-end",
				"back end", "architect", "sre", "site reliability", "platform", "tech lead", "team lead",
			},
			Exclude: []string{
				"go-to-market", "sales", "marketing", "designer", "recruiter", "recruiting",
				"account executive", "account manager", "customer success", "support", "frontend",
				"front-end", "front end", "ios", "android", "mobile", "data scientist", "data analyst",
				"machine learning", "qa", "tester", "intern", "internship", "junior", "working student",
				"werkstudent", "hr", "finance", "legal",
			},
			ExcludeLocations: ukrainePlaces(),
			ExcludeUSOnly:    true,
		},
		Server: Server{Addr: "127.0.0.1:8742"},
		HTTP: HTTP{
			UserAgent: "JobParser/0.1 (personal job search tool)", Timeout: 30 * time.Second, MaxBodyMB: 25,
			NetworkWait: time.Minute, ProbeHosts: []string{"boards-api.greenhouse.io", "remoteok.com", "hn.algolia.com"},
		},
		Sources: Sources{
			Boards: boards,
			RSS: []Feed{
				feed("weworkremotely", "https://weworkremotely.com/categories/remote-back-end-programming-jobs.rss", "company: title"),
				feed("jobspresso", "https://jobspresso.co/feed/?post_type=job_listing", "free_text"),
			},
			ATS: ats,
		},
		Discovery: Discovery{Enabled: true, Interval: 6 * time.Hour, QuietAfterDays: 30, QuietInterval: 24 * time.Hour},
	}
}

// ukrainePlaces names Ukraine and its larger cities: English spellings, then
// Ukrainian and Russian ones, each also in the locative case that Cyrillic
// boards use ("в Україні", "у Києві", "в Украине"). It is the default
// filter.exclude_locations.
func ukrainePlaces() []string {
	return []string{
		"Ukraine", "Україна", "Україні", "Украина", "Украине",
		"Kyiv", "Kiev", "Київ", "Києві", "Киев", "Киеве",
		"Kharkiv", "Kharkov", "Харків", "Харкові", "Харьков", "Харькове",
		"Odesa", "Odessa", "Одеса", "Одесі", "Одесса", "Одессе",
		"Lviv", "Lvov", "Львів", "Львові", "Львов", "Львове",
		"Dnipro", "Dnipropetrovsk", "Дніпро", "Дніпрі", "Днепр", "Днепре",
		"Zaporizhzhia", "Zaporizhia", "Zaporozhye", "Запоріжжя", "Запоріжжі", "Запорожье",
		"Kryvyi Rih", "Krivoy Rog", "Кривий Ріг", "Кривой Рог",
		"Mariupol", "Маріуполь", "Мариуполь", "Donetsk", "Донецьк", "Донецк",
		"Luhansk", "Lugansk", "Луганськ", "Луганск",
		"Vinnytsia", "Vinnitsa", "Вінниця", "Вінниці", "Винница",
		"Ivano-Frankivsk", "Івано-Франківськ", "Ивано-Франковск",
		"Ternopil", "Тернопіль", "Тернополь", "Chernivtsi", "Чернівці", "Черновцы",
		"Uzhhorod", "Ужгород", "Lutsk", "Луцьк", "Луцк", "Rivne", "Рівне",
		"Poltava", "Полтава", "Cherkasy", "Черкаси", "Черкассы", "Chernihiv", "Чернігів", "Чернигов",
		"Sumy", "Суми", "Сумы", "Zhytomyr", "Житомир", "Mykolaiv", "Миколаїв", "Kherson", "Херсон",
		"Khmelnytskyi", "Хмельницький", "Хмельницкий", "Kropyvnytskyi", "Кропивницький", "Кропивницкий",
		"Kremenchuk", "Кременчук", "Bila Tserkva", "Біла Церква", "Белая Церковь",
		"Kramatorsk", "Краматорськ", "Краматорск",
	}
}

// Load reads path over the defaults, resolves relative paths against the
// config file's directory, and validates the result.
func Load(path string) (*Config, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("resolve config path: %w", err)
	}
	raw, err := os.ReadFile(abs)
	if err != nil {
		return nil, fmt.Errorf("read config %s: %w", abs, err)
	}
	cfg := Default()
	if err := yaml.Unmarshal(raw, &cfg); err != nil {
		return nil, fmt.Errorf("parse config %s: %w", abs, err)
	}
	cfg.Dir = filepath.Dir(abs)
	cfg.DataDir = cfg.Path(cfg.DataDir)
	cfg.SecretsFile = cfg.Path(cfg.SecretsFile)
	cfg.Person.Resume = cfg.Path(cfg.Person.Resume)
	if cfg.Person.Profile == "" {
		cfg.Person.Profile = filepath.Join(cfg.DataDir, "profile.md")
	} else {
		cfg.Person.Profile = cfg.Path(cfg.Person.Profile)
	}
	if err := cfg.validate(); err != nil {
		return nil, fmt.Errorf("invalid config %s: %w", abs, err)
	}
	return &cfg, nil
}

// Path returns p if absolute, else p joined to the config directory.
// An empty p stays empty.
func (c *Config) Path(p string) string {
	if p == "" || filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(c.Dir, p)
}

func (c *Config) validate() error {
	switch c.LLM.Backend {
	case "claude-cli":
	case "anthropic-api":
		return fmt.Errorf("anthropic-api backend not implemented yet")
	default:
		return fmt.Errorf("unknown llm.backend %q", c.LLM.Backend)
	}
	w := c.Rating.Weights
	if w.Tech < 0 || w.Experience < 0 || w.Domain < 0 || w.Tech+w.Experience+w.Domain <= 0 {
		return fmt.Errorf("rating.weights must be non-negative and sum to more than 0")
	}
	host, _, err := net.SplitHostPort(c.Server.Addr)
	if err != nil {
		return fmt.Errorf("server.addr %q: %w", c.Server.Addr, err)
	}
	if host != "127.0.0.1" && host != "localhost" && host != "::1" {
		return fmt.Errorf("server.addr %q must be a loopback address (127.0.0.1, localhost or ::1)", c.Server.Addr)
	}
	if c.Rating.MaxPerRun < 0 {
		return fmt.Errorf("rating.max_per_run must be >= 0")
	}
	if c.Rating.MaxPerDay < 0 {
		return fmt.Errorf("rating.max_per_day must be >= 0")
	}
	if err := c.HTTP.validateNetworkWait(); err != nil {
		return err
	}
	for _, f := range c.Sources.RSS {
		if _, ok := c.Sources.Boards[f.Name]; ok {
			return fmt.Errorf("sources.rss: %q is a board; remove it from sources.rss and configure it under sources.boards", f.Name)
		}
	}
	if b, ok := c.Sources.Boards["remotive"]; ok && b.Interval < minRemotiveInterval {
		return fmt.Errorf("sources.boards.remotive.interval must be at least %s (remotive rate limit)", minRemotiveInterval)
	}
	if b, ok := c.Sources.Boards["serpapi"]; ok && b.Enabled && b.Interval < minSerpAPIInterval {
		return fmt.Errorf("sources.boards.serpapi.interval must be at least %s (SerpApi free plan: 250 searches a month)", minSerpAPIInterval)
	}
	return nil
}

// maxNetworkWait caps http.network_wait so a scan never holds the hourly slot.
const maxNetworkWait = 10 * time.Minute

// validateNetworkWait checks the pre-scan network wait. Every probe host must
// be a bare host name or IP: one that can never be reached (a URL, a port, an
// empty string) would skip every scan.
func (h HTTP) validateNetworkWait() error {
	if h.NetworkWait < 0 || h.NetworkWait > maxNetworkWait {
		return fmt.Errorf("http.network_wait must be between 0s and %s", maxNetworkWait)
	}
	if h.NetworkWait == 0 {
		return nil
	}
	if len(h.ProbeHosts) == 0 {
		return fmt.Errorf("http.probe_hosts must list at least one host while http.network_wait is set")
	}
	for _, host := range h.ProbeHosts {
		bad := host == "" || strings.ContainsAny(host, " \t\r\n/") ||
			(strings.Contains(host, ":") && net.ParseIP(host) == nil)
		if bad {
			return fmt.Errorf("http.probe_hosts: %q must be a bare host name or IP (no scheme, path or port)", host)
		}
	}
	return nil
}
