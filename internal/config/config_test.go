package config

import (
	"os"
	"path/filepath"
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

func TestLoadMergesPartialSourceEntries(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.yaml")
	writeFile(t, p, `sources:
  boards:
    themuse: {enabled: true}
    custom: {enabled: true, interval: 2h}
  rss:
    - name: dou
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
	var dou, mine *Feed
	for i := range cfg.Sources.RSS {
		switch cfg.Sources.RSS[i].Name {
		case "dou":
			dou = &cfg.Sources.RSS[i]
		case "mine":
			mine = &cfg.Sources.RSS[i]
		}
	}
	if dou == nil || dou.Enabled || dou.URL == "" || dou.TitleFormat != "free_text" || dou.Interval != time.Hour {
		t.Errorf("dou = %+v", dou)
	}
	if mine == nil || mine.Interval != 3*time.Hour {
		t.Errorf("mine = %+v", mine)
	}
	if len(cfg.Sources.RSS) != 6 {
		t.Errorf("rss len = %d, want 6", len(cfg.Sources.RSS))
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
	writeFile(t, p, "claude_oauth_token: tok\n")
	s, err = LoadSecrets(p)
	if err != nil || s.ClaudeOAuthToken != "tok" {
		t.Fatalf("got %+v, %v", s, err)
	}
}

func TestExampleConfigLoads(t *testing.T) {
	if _, err := Load("../../config/config.example.yaml"); err != nil {
		t.Fatal(err)
	}
}
