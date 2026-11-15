//go:build live

package cli

import (
	"cmp"
	"errors"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"JobParser/internal/config"
	"JobParser/internal/job"
	"JobParser/internal/scan"
	"JobParser/internal/sources"
)

// TestLiveSources checks every enabled board, feed and seed company of
// config/config.example.yaml against the real public APIs:
//
//	go test -tags live ./internal/cli/ -run TestLiveSources -v -timeout 10m
//
// LIVE_SKIP leaves sources out: a comma-separated list of board or feed
// names, ATS names or "<ats>/<slug>" seeds (e.g. LIVE_SKIP=remotive, which
// allows only four calls a day).
func TestLiveSources(t *testing.T) {
	cfg, err := config.Load("../../config/config.example.yaml")
	if err != nil {
		t.Fatal(err)
	}
	client := newClient(cfg)
	boardList, err := buildBoards(cfg, config.Secrets{}, client)
	if err != nil {
		t.Fatal(err)
	}
	atsByName, err := buildATS(cfg, client)
	if err != nil {
		t.Fatal(err)
	}
	skip := liveSkip(os.Getenv("LIVE_SKIP"))

	slices.SortFunc(boardList, func(a, b scan.Board) int { return cmp.Compare(a.Source.Name(), b.Source.Name()) })
	t.Run("boards", func(t *testing.T) {
		for _, b := range boardList {
			t.Run(b.Source.Name(), func(t *testing.T) {
				if skip[b.Source.Name()] {
					t.Skip("in LIVE_SKIP")
				}
				ps, err := b.Source.Fetch(t.Context(), time.Time{})
				if errors.Is(err, sources.ErrNoAPIKey) {
					t.Skip("needs an API key; this test never reads the secrets file")
				}
				if err != nil {
					t.Fatalf("Fetch: %v", err)
				}
				if len(ps) == 0 {
					t.Fatal("Fetch returned no postings")
				}
				logPostings(t, ps)
				liveDetail(t, b.Source, ps[0])
			})
		}
	})

	t.Run("companies", func(t *testing.T) {
		for _, name := range slices.Sorted(maps.Keys(cfg.Companies)) {
			a, enabled := atsByName[name]
			for _, slug := range cfg.Companies[name] {
				t.Run(name+"/"+slug, func(t *testing.T) {
					if !enabled {
						t.Fatalf("seed for ATS %q, which is not enabled", name)
					}
					if skip[name] || skip[name+"/"+slug] {
						t.Skip("in LIVE_SKIP")
					}
					ps, err := a.Source.FetchCompany(t.Context(), slug)
					if err != nil {
						t.Fatalf("FetchCompany: %v", err)
					}
					logPostings(t, ps) // a company with no open jobs is fine
					if len(ps) > 0 {
						liveDetail(t, a.Source, ps[0])
					}
				})
			}
		}
	})
}

// logPostings logs the count, how many postings lack each field, and the
// first posting; a posting without a URL is an error.
func logPostings(t *testing.T, ps []job.Posting) {
	t.Helper()
	var noURL, noTitle, noCompany, noPosted, noDesc int
	for _, p := range ps {
		if p.URL == "" {
			noURL++
		}
		if p.Title == "" {
			noTitle++
		}
		if p.Company == "" {
			noCompany++
		}
		if p.PostedAt.IsZero() {
			noPosted++
		}
		if strings.TrimSpace(p.Description) == "" {
			noDesc++
		}
	}
	t.Logf("%d postings; missing url=%d title=%d company=%d posted=%d description=%d",
		len(ps), noURL, noTitle, noCompany, noPosted, noDesc)
	if len(ps) > 0 {
		p := ps[0]
		t.Logf("first: %q | %q | %q | %s | posted %s | salary %q",
			p.Title, p.Company, p.Location, p.URL, p.PostedAt.Format(time.DateOnly), p.Salary.Display())
	}
	if noURL > 0 {
		t.Errorf("%d of %d postings have no URL", noURL, len(ps))
	}
}

// liveDetail calls Detail on p when src is a Detailer and requires a
// non-empty Description.
func liveDetail(t *testing.T, src any, p job.Posting) {
	t.Helper()
	det, ok := src.(sources.Detailer)
	if !ok {
		return
	}
	d, err := det.Detail(t.Context(), p)
	if err != nil {
		t.Errorf("Detail(%s): %v", p.SourceJobID, err)
		return
	}
	if strings.TrimSpace(d.Description) == "" {
		t.Errorf("Detail(%s): empty Description", p.SourceJobID)
		return
	}
	t.Logf("detail: %d chars | %q | %s | posted %s | salary %q",
		len(d.Description), d.Location, d.URL, d.PostedAt.Format(time.DateOnly), d.Salary.Display())
}

// liveSkip parses the comma-separated LIVE_SKIP value.
func liveSkip(env string) map[string]bool {
	out := map[string]bool{}
	for _, s := range strings.Split(env, ",") {
		if s = strings.TrimSpace(s); s != "" {
			out[s] = true
		}
	}
	return out
}

// TestLiveNetworkWait checks the pre-scan network wait against the real
// network: a default probe host accepts a TCP connection on 443, and a
// reserved .invalid name times out.
//
//	go test -tags live ./internal/cli/ -run TestLiveNetworkWait -v
func TestLiveNetworkWait(t *testing.T) {
	cfg := config.Default()
	if err := networkWait(&cfg)(t.Context()); err != nil {
		t.Fatalf("default probe hosts: %v", err)
	}
	cfg.HTTP.NetworkWait, cfg.HTTP.ProbeHosts = 3*time.Second, []string{"jobparser-probe.invalid"}
	if err := networkWait(&cfg)(t.Context()); err == nil || !strings.Contains(err.Error(), "network not ready after 3s") {
		t.Fatalf("unresolvable host: err = %v, want a 3s timeout", err)
	}
}
