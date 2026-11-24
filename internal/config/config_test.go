package config

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLoadResolvesRelativePaths(t *testing.T) {
	tmp, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	abs := filepath.Join(tmp, "config", "config.yaml")
	writeFile(t, abs, "data_dir: ../data\nperson:\n  resume: ../docs/cv.pdf\n")
	t.Chdir("/")

	cfg, err := Load(abs)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(tmp, "data"); cfg.DataDir != want {
		t.Errorf("DataDir = %q, want %q", cfg.DataDir, want)
	}
	if want := filepath.Join(tmp, "docs", "cv.pdf"); cfg.Person.Resume != want {
		t.Errorf("Resume = %q, want %q", cfg.Person.Resume, want)
	}
	if want := filepath.Join(tmp, "data", "profile.md"); cfg.Person.Profile != want {
		t.Errorf("Profile = %q, want %q", cfg.Person.Profile, want)
	}
	if want := filepath.Join(tmp, "config", "secrets.yaml"); cfg.SecretsFile != want {
		t.Errorf("SecretsFile = %q, want %q", cfg.SecretsFile, want)
	}
	if cfg.Path("") != "" {
		t.Errorf("Path(\"\") = %q, want empty", cfg.Path(""))
	}
}

func TestLoadOverlaysDefaults(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.yaml")
	writeFile(t, p, "rating:\n  max_per_run: 5\nllm:\n  timeout: 90m\n")
	cfg, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Rating.MaxPerRun != 5 || cfg.Rating.MaxPerDay != 300 {
		t.Errorf("rating = %+v", cfg.Rating)
	}
	if cfg.Rating.Weights != (Weights{0.4, 0.3, 0.3}) {
		t.Errorf("weights = %+v", cfg.Rating.Weights)
	}
	if cfg.Sources.Boards["remotive"].Interval != 6*time.Hour {
		t.Errorf("remotive interval = %v", cfg.Sources.Boards["remotive"].Interval)
	}
	if cfg.Sources.Boards["themuse"].Enabled {
		t.Error("themuse should be disabled by default")
	}
	if cfg.LLM.Model != "haiku" || cfg.LLM.Timeout != 90*time.Minute {
		t.Errorf("llm = %+v", cfg.LLM)
	}
}

func TestDefaultExcludesUkraine(t *testing.T) {
	d := Default()
	for _, f := range d.Sources.RSS {
		if f.Name == "dou" || f.Name == "djinni" {
			t.Errorf("default feed %q is a Ukrainian site", f.Name)
		}
	}
	p := filepath.Join(t.TempDir(), "config.yaml")
	writeFile(t, p, "filter:\n  include: [go]\n")
	cfg, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	// Cyrillic boards inflect place names ("в Україні", "у Києві", "в Украине").
	for _, want := range []string{"Ukraine", "Україна", "Україні", "Украине", "Kyiv", "Київ", "Києві", "Киеве",
		"Lviv", "Odesa", "Mariupol", "Kryvyi Rih", "Запорожье"} {
		if !slices.Contains(cfg.Filter.ExcludeLocations, want) {
			t.Errorf("filter.exclude_locations = %v, missing %q", cfg.Filter.ExcludeLocations, want)
		}
	}
	if !cfg.Filter.ExcludeUSOnly {
		t.Error("filter.exclude_us_only must default to true")
	}
}

func TestLoadNetworkWait(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.yaml")
	writeFile(t, p, "http:\n  timeout: 10s\n")
	cfg, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.HTTP.NetworkWait != time.Minute || len(cfg.HTTP.ProbeHosts) == 0 {
		t.Errorf("http = %+v, want 1m network wait and default probe hosts", cfg.HTTP)
	}
	writeFile(t, p, "http: {network_wait: 0s, probe_hosts: []}\n")
	if cfg, err = Load(p); err != nil || cfg.HTTP.NetworkWait != 0 {
		t.Errorf("disabled wait: cfg.HTTP = %+v, err = %v", cfg.HTTP, err)
	}
}

func TestLoadMergesPartialSourceEntries(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.yaml")
	writeFile(t, p, `sources:
  boards:
    themuse: {enabled: true}
    custom: {enabled: true, interval: 2h}
  rss:
    - name: jobspresso
      enabled: false
    - name: mine
      url: https://example.com/feed
      enabled: true
      interval: 3h
  ats:
    workday: {search_text: rust}
`)
	cfg, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	b := cfg.Sources.Boards["themuse"]
	if !b.Enabled || b.Interval != 6*time.Hour {
		t.Errorf("themuse = %+v, want enabled with 6h kept", b)
	}
	if c := cfg.Sources.Boards["custom"]; !c.Enabled || c.Interval != 2*time.Hour {
		t.Errorf("custom = %+v", c)
	}
	if cfg.Sources.Boards["remoteok"].Interval != time.Hour {
		t.Error("untouched board lost its default")
	}
	var jobspresso, mine *Feed
	for i := range cfg.Sources.RSS {
		switch cfg.Sources.RSS[i].Name {
		case "jobspresso":
			jobspresso = &cfg.Sources.RSS[i]
		case "mine":
			mine = &cfg.Sources.RSS[i]
		}
	}
	if jobspresso == nil || jobspresso.Enabled || jobspresso.URL == "" || jobspresso.TitleFormat != "free_text" || jobspresso.Interval != time.Hour {
		t.Errorf("jobspresso = %+v", jobspresso)
	}
	if mine == nil || mine.Interval != 3*time.Hour {
		t.Errorf("mine = %+v", mine)
	}
	if len(cfg.Sources.RSS) != 3 {
		t.Errorf("rss len = %d, want 3", len(cfg.Sources.RSS))
	}
	w := cfg.Sources.ATS["workday"]
	if w.SearchText != "rust" || !w.Enabled || w.Interval != time.Hour {
		t.Errorf("workday = %+v", w)
	}
}

func TestLoadRejects(t *testing.T) {
	cases := []struct{ name, yaml, want string }{
		{"non-loopback", "server: {addr: \"0.0.0.0:8742\"}", "loopback"},
		{"anthropic-api", "llm: {backend: anthropic-api}", "not implemented"},
		{"unknown backend", "llm: {backend: foo}", "unknown llm.backend"},
		{"zero weights", "rating: {weights: {tech: 0, experience: 0, domain: 0}}", "weights"},
		{"negative weight", "rating: {weights: {tech: -1, experience: 1, domain: 1}}", "weights"},
		{"negative max_per_run", "rating: {max_per_run: -1}", "max_per_run"},
		{"negative max_per_day", "rating: {max_per_day: -1}", "max_per_day"},
		{"remotive too fast", "sources: {boards: {remotive: {interval: 1h}}}", "remotive"},
		{"serpapi too fast", "sources: {boards: {serpapi: {interval: 6h}}}", "serpapi"},
		{"negative network_wait", "http: {network_wait: -1s}", "network_wait"},
		{"wait without probe hosts", "http: {probe_hosts: []}", "probe_hosts"},
		{"probe host with scheme", "http: {probe_hosts: [\"https://remoteok.com\"]}", "probe_hosts"},
		{"empty probe host", "http: {probe_hosts: [\"\"]}", "probe_hosts"},
		{"probe host with port", "http: {probe_hosts: [\"remoteok.com:443\"]}", "probe_hosts"},
		{"network_wait too long", "http: {network_wait: 1h}", "network_wait"},
		{"name both board and feed", "sources: {rss: [{name: golangprojects, url: \"https://www.golangprojects.com/rss.xml\", enabled: true}]}",
			`"golangprojects" is a board`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := filepath.Join(t.TempDir(), "config.yaml")
			writeFile(t, p, tc.yaml)
			_, err := Load(p)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want containing %q", err, tc.want)
			}
		})
	}
}

func TestLoadSecrets(t *testing.T) {
	dir := t.TempDir()
	s, err := LoadSecrets(filepath.Join(dir, "missing.yaml"))
	if err != nil || s != (Secrets{}) {
		t.Fatalf("missing: %+v, %v", s, err)
	}
	p := filepath.Join(dir, "secrets.yaml")
	writeFile(t, p, "claude_oauth_token: tok\njooble_api_key: jk\nserpapi_api_key: sk\n")
	s, err = LoadSecrets(p)
	if err != nil || s.ClaudeOAuthToken != "tok" {
		t.Fatalf("got %+v, %v", s, err)
	}
	for board, want := range map[string]string{"jooble": "jk", "serpapi": "sk", "remoteok": ""} {
		if got := s.BoardKey(board); got != want {
			t.Errorf("BoardKey(%q) = %q, want %q", board, got, want)
		}
	}
}

// A board's API key is read from the secrets file only.
func TestBoardAPIKeyNotFromConfig(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.yaml")
	writeFile(t, p, "sources: {boards: {jooble: {api_key: leaked}}}")
	cfg, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if k := cfg.Sources.Boards["jooble"].APIKey; k != "" {
		t.Errorf("APIKey = %q from config.yaml", k)
	}
}

func TestExampleConfigLoads(t *testing.T) {
	if _, err := Load("../../config/config.example.yaml"); err != nil {
		t.Fatal(err)
	}
}

// golangprojects reads its job pages, so it is a board, not a plain feed.
func TestDefaultGolangProjectsIsABoard(t *testing.T) {
	d := Default()
	if b, ok := d.Sources.Boards["golangprojects"]; !ok || !b.Enabled || b.Interval != time.Hour {
		t.Errorf("golangprojects board = %+v, %v", b, ok)
	}
	for _, f := range d.Sources.RSS {
		if f.Name == "golangprojects" {
			t.Errorf("golangprojects is still a default feed")
		}
	}
}
