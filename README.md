# JobParser

A local job-search tool for one person. Every hour it checks about two dozen
job boards and company careers pages. Claude rates each new posting against
your resume, and you review the results on one local web page, sorted by
score.

It runs on your machine and needs no account on any job site. Nothing is
hosted. The page binds to `127.0.0.1` only.

## What it does

- **Scans many sources independently.** When one site breaks, the others
  still run, and the failure shows in the page footer.
  - Job boards: Remote OK, Remotive, Jobicy, Himalayas, Working Nomads,
    Arbeitnow, Landing.jobs, No Fluff Jobs, Hacker News "Who is hiring",
    golangprojects, The Muse, sobes.tech, Jooble and SerpApi (Google Jobs).
  - RSS feeds: We Work Remotely and Jobspresso.
  - Careers pages, polled per company: Greenhouse, Lever, Ashby, Workable,
    SmartRecruiters, Recruitee, Personio, Breezy and Workday.
- **Discovers companies.** When a relevant job links to a known careers page,
  that company is added to the watched list. A company that stops posting
  relevant jobs is polled less often.
- **Filters before rating.** Job titles must pass whole-word include and
  exclude lists. Configurable location filters drop places you don't want,
  plus jobs open only in the US.
- **Rates with Claude.** First, the resume PDF is turned once into a short
  editable profile. Each job then gets three part-scores with reasons (tech,
  experience, domain), combined into a 0–100 score using weights from
  config. A job is skipped, with its reasons stored, when it fails a
  dealbreaker:
  - it needs office presence outside your city;
  - it is not open to remote work from your country;
  - it isn't the role type you set;
  - it requires a language your profile doesn't list.
- **Shows salary only as stated.** Salary appears only when the posting
  gives one, in its original currency. It is never estimated or converted.
- **Respects limits.** A per-run and per-day rating budget protects your
  Claude subscription. The scraper backs off on HTTP 429 and keeps
  per-source intervals, such as Remotive's minimum of 6 hours.

## The page

`jobparser serve` shows a dense, sortable table with these columns: score,
job, company, location, salary, posted date, the boards the job was found
on, and status.

- **Filters:** search, posted date range, company, minimum score, status
  (New, Viewed, Applied, Hidden) and a "Show skipped" toggle.
- **Expanding a row** shows the part-scores, their reasons, notes and
  penalties.
- **Open ↗** opens the original posting and marks the job viewed.
- **Applied** and **Hide** track your progress. Hidden jobs can be brought
  back.
- **The footer** shows the last and next scan, new jobs today, and any
  failing sources.

## Requirements

- Go 1.26 or newer.
- The [Claude Code](https://claude.com/claude-code) CLI (`claude`) on your
  `PATH`, logged in with a Claude subscription. Ratings run through
  `claude -p` with the model from config (Haiku by default).
- macOS or Linux. macOS uses launchd for scheduling; Linux uses cron.
- Optional API keys: [Jooble](https://jooble.org/api/about) and
  [SerpApi](https://serpapi.com/). Both sources are enabled by default.
  Without a key, either one fails with "no API key" in the page footer, so
  set `enabled: false` for it under `sources.boards`.

## Setup

```bash
git clone <this repo> JobParser && cd JobParser
cp config/config.example.yaml config/config.yaml
```

Edit `config/config.yaml`:

- Under `person`, set your home country and city, role, and the path to your
  resume PDF.
- Optionally, adjust the title filters, the sources, the watched companies
  and the rating weights. Every key in the example shows its default, and
  you only need to keep the keys you change.

Keys go in `config/secrets.yaml`. Both config files are gitignored.

```yaml
claude_oauth_token: ""   # only for cron/headless runs: output of `claude setup-token`
jooble_api_key: ""
serpapi_api_key: ""
```

Build the binary, then generate your profile from the resume:

```bash
scripts/build.sh                 # builds bin/jobparser
bin/jobparser profile            # writes data/profile.md — review and edit it
```

The profile is plain text, and every rating uses it in place of the PDF.
After you edit it, run `bin/jobparser rerate` so recent jobs are scored
again.

## Running

### Manually

```bash
bin/jobparser scan               # one scan: fetch, filter, rate
bin/jobparser serve              # page at http://127.0.0.1:8742
```

### macOS (launchd)

```bash
scripts/make-signing-cert.sh     # once: local code-signing certificate
scripts/install-launchd.sh       # builds, then installs two LaunchAgents
```

This installs two LaunchAgents:

- `com.jobparser.scan` runs a scan every hour.
- `com.jobparser.serve` keeps the page running from login.

Logs go to `data/logs/`. Scans run under your login session, so the Claude
CLI uses its Keychain login and needs no token.

The signing certificate is optional but recommended. Without a stable
signature, macOS asks again for "Documents folder" access after every
rebuild. Always rebuild with `scripts/build.sh`, which signs the binary.

### Linux (cron)

See [`deploy/cron.example`](deploy/cron.example). Cron has no Keychain, so
put a `claude setup-token` token in `secrets.yaml` and give cron a `PATH`
that contains `claude`.

## Commands

```
jobparser [--config path] <command>

  scan                          fetch all due sources, filter, rate new and stale jobs
  serve                         serve the job table on server.addr
  profile                       build data/profile.md from the resume PDF
  rerate [--all]                mark recent (or all) jobs for re-rating on the next scans
  companies list                list watched careers-page companies
  companies remove <ats> <slug> stop watching a company
  companies ignore <ats> <slug> stop watching it and never re-discover it
```

The config path defaults to `config/config.yaml`. Relative paths inside the
config resolve against the config file's directory.

## Project layout

```
main.go                     entry point
internal/cli                commands and wiring
internal/config             config, defaults, secrets
internal/scan               scan loop, scheduling, lock, re-filtering
internal/sources            HTTP client, network wait
  boards/                   job-board and RSS adapters
  ats/                      careers-page adapters and company discovery
internal/filter             title, location and US-only filters
internal/rating             prompt, scoring; claudecli/ runs `claude -p`
internal/store              SQLite storage (modernc.org/sqlite, no cgo)
internal/web                the page: handlers, templates, static files
deploy/                     launchd templates, cron example
scripts/                    build, signing, launchd install
docs/                       design spec, implementation plan, pending sources
```

## Adding a source

A job board needs two things:

1. An adapter in `internal/sources/boards`, registered in `registry.go`.
2. A default entry in config.

Careers-page systems follow the same pattern in `internal/sources/ats`.
Adapters are tested against recorded responses in `testdata/`.

## Tests

```bash
go test ./...
go test -tags live ./internal/cli/ -run TestLiveSources   # hits the real sites
```

## Privacy

Everything stays on your machine: the resume, the generated profile, the
database, the config and the secrets. All of them are gitignored. The only
data sent to Claude is your profile and the job postings being rated.
