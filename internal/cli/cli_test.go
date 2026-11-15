package cli

import (
	"bytes"
	"context"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"JobParser/internal/config"
	"JobParser/internal/job"
	"JobParser/internal/rating"
	"JobParser/internal/scan"
	"JobParser/internal/store"
)

// writeConfig writes a config with every source disabled and returns its path.
func writeConfig(t *testing.T, extra string) string {
	t.Helper()
	dir := t.TempDir()
	def := config.Default()
	var sb strings.Builder
	sb.WriteString("data_dir: data\n" + extra + "\nsources:\n  boards:\n")
	for name := range def.Sources.Boards {
		sb.WriteString("    " + name + ": {enabled: false, interval: 6h}\n")
	}
	sb.WriteString("  rss: []\n  ats:\n")
	for name := range def.Sources.ATS {
		sb.WriteString("    " + name + ": {enabled: false, interval: 1h}\n")
	}
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte(sb.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func run(t *testing.T, cfg string, args ...string) (string, error) {
	t.Helper()
	var out, errb bytes.Buffer
	err := Run(context.Background(), append([]string{"--config", cfg}, args...), &out, &errb)
	return out.String(), err
}

func TestUsage(t *testing.T) {
	err := Run(context.Background(), nil, &bytes.Buffer{}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "usage") {
		t.Fatalf("err = %v, want usage", err)
	}
}

func TestRerate(t *testing.T) {
	cfgPath := writeConfig(t, "")
	cfg, err := config.Load(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(cfg.DataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(filepath.Join(cfg.DataDir, "jobparser.db"))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	now := time.Now()
	id, _, err := st.Ingest(ctx, job.Posting{Source: "a", SourceJobID: "1", URL: "https://a/1", Title: "Go Dev", Company: "Acme", Location: "R", Description: "d"}, true, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SaveRating(ctx, id, rating.Result{Title: "Go Dev", Company: "Acme"}, now); err != nil {
		t.Fatal(err)
	}
	st.Close()

	out, err := run(t, cfgPath, "rerate")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "Marked 1 jobs for re-rating") {
		t.Errorf("out = %q", out)
	}
}

func TestCompaniesIgnoreAndList(t *testing.T) {
	cfg := writeConfig(t, "")
	out, err := run(t, cfg, "companies", "ignore", "greenhouse", "acme")
	if err != nil || out != "Ignored greenhouse/acme\n" {
		t.Fatalf("ignore = %q, %v", out, err)
	}
	out, err = run(t, cfg, "companies", "list")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "greenhouse\tacme\tdiscovered\tyes\t-\t") {
		t.Errorf("list = %q", out)
	}
	out, err = run(t, cfg, "companies", "remove", "greenhouse", "acme")
	if err != nil || out != "Removed greenhouse/acme\n" {
		t.Fatalf("remove = %q, %v", out, err)
	}
	if out, _ = run(t, cfg, "companies", "list"); out != "" {
		t.Errorf("list after remove = %q", out)
	}
}

func TestScanLockedReturnsNil(t *testing.T) {
	cfgPath := writeConfig(t, "")
	cfg, err := config.Load(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(cfg.DataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	unlock, err := scan.Lock(filepath.Join(cfg.DataDir, "scan.lock"))
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	var out, errb bytes.Buffer
	if err := Run(context.Background(), []string{"--config", cfgPath, "scan"}, &out, &errb); err != nil {
		t.Fatalf("scan with lock held = %v, want nil", err)
	}
	if !strings.Contains(errb.String(), "another scan is running") {
		t.Errorf("stderr = %q, want lock message", errb.String())
	}
	if _, err := os.Stat(filepath.Join(cfg.DataDir, "jobparser.db")); !os.IsNotExist(err) {
		t.Errorf("jobparser.db exists after locked scan (stat err = %v); scan must lock before opening the store", err)
	}
}

func TestBuildBoardsHonorsEnabled(t *testing.T) {
	cfg := config.Default()
	b := cfg.Sources.Boards["themuse"]
	b.Enabled = false
	cfg.Sources.Boards["themuse"] = b
	got, err := buildBoards(&cfg, config.Secrets{}, newClient(&cfg))
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, b := range got {
		names[b.Source.Name()] = true
	}
	if !names["remoteok"] || !names["weworkremotely"] || names["themuse"] {
		t.Errorf("names = %v", names)
	}
}

func TestBuildDepsNetworkWait(t *testing.T) {
	cfg := config.Default()
	deps, err := buildDeps(&cfg, config.Secrets{}, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if deps.WaitNetwork == nil {
		t.Error("default config: WaitNetwork is nil, want the network wait")
	}
	cfg.HTTP.NetworkWait = 0
	if deps, err = buildDeps(&cfg, config.Secrets{}, nil, ""); err != nil || deps.WaitNetwork != nil {
		t.Errorf("network_wait 0: WaitNetwork set = %v, err = %v; want nil", deps.WaitNetwork != nil, err)
	}
}

func TestBuildDepsLocationFilter(t *testing.T) {
	cfg := config.Default()
	deps, err := buildDeps(&cfg, config.Secrets{}, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, hidden := range []string{"Kyiv, Ukraine", "Senior Go Developer в Sombra, Київ, Львів", "Remote (у Києві)",
		"Mariupol", "Remote: Poland, Ukraine", "Kryvyi Rih office"} {
		if deps.Location.Pass(hidden) {
			t.Errorf("default deps show %q, want it hidden", hidden)
		}
	}
	// "ровно" is an ordinary Russian word ("exactly"), not only the old name of Rivne.
	for _, shown := range []string{"Belgrade, Serbia", "Berlin", "Start ровно в 9:00, remote", "Kievit Labs, Amsterdam"} {
		if !deps.Location.Pass(shown) {
			t.Errorf("default deps hide %q, want it shown", shown)
		}
	}
}

func TestBuildATSEnabledOnly(t *testing.T) {
	cfg := config.Default()
	a := cfg.Sources.ATS["lever"]
	a.Enabled = false
	cfg.Sources.ATS["lever"] = a
	got, err := buildATS(&cfg, newClient(&cfg))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := got["lever"]; ok || len(got) != len(cfg.Sources.ATS)-1 {
		t.Errorf("ats = %v", got)
	}
}

func TestProfileWritesFile(t *testing.T) {
	fake, err := filepath.Abs("../rating/claudecli/testdata/fake-claude.sh")
	if err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()
	envelope := filepath.Join(tmp, "out.json")
	const body = "## Most recent job\nGo developer"
	if err := os.WriteFile(envelope, []byte(`{"type":"result","subtype":"success","is_error":false,"result":"## Most recent job\nGo developer"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FAKE_ARGS", filepath.Join(tmp, "args"))
	t.Setenv("FAKE_PWD", filepath.Join(tmp, "pwd"))
	t.Setenv("FAKE_TOKEN", filepath.Join(tmp, "token"))
	t.Setenv("FAKE_STDIN", filepath.Join(tmp, "stdin"))
	t.Setenv("FAKE_OUT", envelope)

	cfgPath := writeConfig(t, "llm:\n  claude_path: "+fake+"\nperson:\n  resume: resume.md\n")
	if err := os.WriteFile(filepath.Join(filepath.Dir(cfgPath), "resume.md"), []byte("resume"), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := run(t, cfgPath, "profile")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(filepath.Dir(cfgPath), "data", "profile.md")
	if !strings.Contains(out, "Profile written to "+path) {
		t.Errorf("out = %q", out)
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != body {
		t.Fatalf("profile = %q, %v", got, err)
	}
	fi, _ := os.Stat(path)
	if fi.Mode().Perm() != 0o600 {
		t.Errorf("mode = %v", fi.Mode().Perm())
	}
}

func TestServeStopsOnCancel(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()
	cfg := writeConfig(t, "server:\n  addr: "+addr+"\n")

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- Run(ctx, []string{"--config", cfg, "serve"}, &bytes.Buffer{}, &bytes.Buffer{}) }()
	time.Sleep(300 * time.Millisecond)
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("serve = %v, want nil", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("serve did not return after cancel")
	}
}
