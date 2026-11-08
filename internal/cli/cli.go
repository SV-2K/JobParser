// Package cli implements the jobparser command line.
package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"JobParser/internal/config"
	"JobParser/internal/rating/claudecli"
	"JobParser/internal/scan"
	"JobParser/internal/store"
	"JobParser/internal/web"
)

const usage = `usage: jobparser [--config path] <scan|serve|profile|rerate [--all]|companies list|companies remove <ats> <slug>|companies ignore <ats> <slug>>`

const shutdownTimeout = 5 * time.Second

// Run executes one jobparser command.
func Run(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("jobparser", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	cfgPath := flags.String("config", "config/config.yaml", "path to the config file")
	if err := flags.Parse(args); err != nil {
		return fmt.Errorf("%w\n%s", err, usage)
	}
	rest := flags.Args()
	if len(rest) == 0 {
		return errors.New(usage)
	}
	cfg, err := config.Load(*cfgPath)
	if err != nil {
		return err
	}
	r := runner{cfg: cfg, out: stdout, log: slog.New(slog.NewTextHandler(stderr, nil))}

	switch rest[0] {
	case "scan":
		return r.scan(ctx)
	case "serve":
		return r.serve(ctx)
	case "profile":
		return r.profile(ctx)
	case "rerate":
		return r.rerate(ctx, rest[1:])
	case "companies":
		return r.companies(ctx, rest[1:])
	default:
		return fmt.Errorf("unknown command %q\n%s", rest[0], usage)
	}
}

type runner struct {
	cfg *config.Config
	out io.Writer
	log *slog.Logger
}

func (r runner) openStore() (*store.Store, error) {
	if err := os.MkdirAll(r.cfg.DataDir, 0o755); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}
	return store.Open(filepath.Join(r.cfg.DataDir, "jobparser.db"))
}

func (r runner) scan(ctx context.Context) error {
	sec, err := config.LoadSecrets(r.cfg.SecretsFile)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(r.cfg.DataDir, 0o755); err != nil {
		return fmt.Errorf("create data dir: %w", err)
	}
	unlock, err := scan.Lock(filepath.Join(r.cfg.DataDir, "scan.lock"))
	if errors.Is(err, scan.ErrLocked) {
		r.log.Info("another scan is running; exiting")
		return nil
	}
	if err != nil {
		return err
	}
	defer unlock()

	st, err := r.openStore()
	if err != nil {
		return err
	}
	defer st.Close()

	profile := ""
	raw, err := os.ReadFile(r.cfg.Person.Profile)
	switch {
	case err == nil:
		profile = string(raw)
	case !errors.Is(err, fs.ErrNotExist):
		return fmt.Errorf("read profile: %w", err)
	}
	deps, err := buildDeps(r.cfg, sec, st, profile)
	if err != nil {
		return err
	}
	deps.Log = r.log
	sum, err := scan.Run(ctx, deps)
	r.log.Info("scan finished",
		"fetched", sum.Fetched, "new", sum.New, "merged", sum.Merged, "filtered", sum.Filtered, "refiltered", sum.Refiltered,
		"rated", sum.Rated, "skipped", sum.Skipped, "rating_failures", sum.RatingFailures,
		"rating_error", sum.RatingError, "network_down", sum.NetworkDown)
	return err
}

func (r runner) serve(ctx context.Context) error {
	st, err := r.openStore()
	if err != nil {
		return err
	}
	defer st.Close()

	srv := &http.Server{Addr: r.cfg.Server.Addr, Handler: web.New(st, r.cfg, time.Now).Handler()}
	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	r.log.Info("serving", "addr", r.cfg.Server.Addr)

	select {
	case err := <-errc:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
	}
	shCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shCtx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	if err := <-errc; err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func (r runner) profile(ctx context.Context) error {
	sec, err := config.LoadSecrets(r.cfg.SecretsFile)
	if err != nil {
		return err
	}
	b := claudecli.New(r.cfg.LLM, filepath.Join(r.cfg.DataDir, "claude-work"), sec)
	text, err := b.BuildProfile(ctx, r.cfg.Person.Resume)
	if err != nil {
		return err
	}
	path := r.cfg.Person.Profile
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create profile dir: %w", err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		return fmt.Errorf("write profile: %w", err)
	}
	if err := os.Chmod(path, 0o600); err != nil {
		return fmt.Errorf("chmod profile: %w", err)
	}
	_, err = fmt.Fprintf(r.out, "Profile written to %s. Review and edit it, then run \"jobparser rerate\" if you change it later.\n", path)
	return err
}

func (r runner) rerate(ctx context.Context, args []string) error {
	rflags := flag.NewFlagSet("rerate", flag.ContinueOnError)
	rflags.SetOutput(io.Discard)
	all := rflags.Bool("all", false, "re-rate every job, not only recent ones")
	if err := rflags.Parse(args); err != nil {
		return fmt.Errorf("%w\n%s", err, usage)
	}
	st, err := r.openStore()
	if err != nil {
		return err
	}
	defer st.Close()
	since := time.Now().AddDate(0, 0, -r.cfg.Rating.RerateWindowDays)
	n, err := st.MarkStale(ctx, since, *all)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(r.out, "Marked %d jobs for re-rating. They'll be rated over the next scans.\n", n)
	return err
}

func (r runner) companies(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errors.New(usage)
	}
	st, err := r.openStore()
	if err != nil {
		return err
	}
	defer st.Close()

	switch args[0] {
	case "list":
		cs, err := st.ListCompanies(ctx)
		if err != nil {
			return err
		}
		for _, c := range cs {
			ignored, polled := "no", "-"
			if c.Ignored {
				ignored = "yes"
			}
			if !c.LastPolledAt.IsZero() {
				polled = c.LastPolledAt.Format(time.RFC3339)
			}
			if _, err := fmt.Fprintf(r.out, "%s\t%s\t%s\t%s\t%s\t%s\n", c.ATS, c.Slug, c.Origin, ignored, polled, c.LastError); err != nil {
				return err
			}
		}
		return nil
	case "remove", "ignore":
		if len(args) != 3 {
			return errors.New(usage)
		}
		ats, slug := args[1], args[2]
		if args[0] == "remove" {
			if err := st.RemoveCompany(ctx, ats, slug); err != nil {
				return err
			}
			_, err = fmt.Fprintf(r.out, "Removed %s/%s\n", ats, slug)
			return err
		}
		if err := st.IgnoreCompany(ctx, ats, slug); err != nil {
			return err
		}
		_, err = fmt.Fprintf(r.out, "Ignored %s/%s\n", ats, slug)
		return err
	default:
		return fmt.Errorf("unknown companies command %q\n%s", args[0], usage)
	}
}
