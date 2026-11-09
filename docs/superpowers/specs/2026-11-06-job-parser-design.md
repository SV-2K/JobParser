# Job Parser: Design

Date: 2026-11-06
Status: approved by the user on 2026-11-06

## 1. Why

The user is a senior Go backend engineer living in Europe, looking
for a remote role. Today the search is manual, mostly on LinkedIn. That's
tedious, and LinkedIn bans accounts that automate it. The user wants a local
tool that checks many job sites every hour. It should rate each new posting
against their resume and show everything on one page they can check daily,
sorted by rating.

The tool runs locally for one person. The user may later share it with
friends, so everything person-specific (location, role, languages, resume,
rating weights) must live in config, not code.

## 2. Goals, non-goals, anti-goals

**Goals**
- Scan as many job sources as possible every hour, on a schedule (launchd on
  macOS, cron on Linux).
- Rate each new job against the user's resume with a cheap Claude model
  (Haiku), and skip jobs that fail the user's dealbreakers.
- Provide a local web page to review jobs: sort by rating, filter, open the
  original posting, and track viewed and applied jobs.
- Make it easy to add a new site: one adapter plus one config entry.

**Non-goals (first version)**
- Notifications. The user checks the page daily.
- Hosting, user accounts, multi-user support. Each friend runs their own copy.
- Tracking when jobs close.
- Applying through the tool.
- Salary estimates of any kind (see §6.4).
- Sites that need a login or an API key. These are tracked in
  `docs/pending-sources.md` for later.

**Anti-goals (failure even if it technically works)**
- Getting any of the user's accounts flagged or banned. No logged-in scraping
  in v1, and LinkedIn is excluded entirely by the user's decision.
- Burning through the user's Claude subscription limits.
- Missing good jobs because one site broke. Sources fail independently.
- Showing a salary the posting didn't state.

## 3. Constraints

- **Language:** Go. The repo already has `go.mod` and `main.go`, with Go 1.26
  installed.
- **Platform:** macOS for the user. Nothing should rule out Linux for friends.
- **Claude access:** through the user's Claude subscription via the Claude
  Code CLI (`claude -p`). The user may switch to an Anthropic API key later,
  so the Claude call sits behind one interface with a config switch (§5.5).
- **Local only:** the web server binds to 127.0.0.1.
- **Respect each site's terms:**
  - Always link to the original posting. Remote OK, Remotive and Jobicy
    require it.
  - Call Remotive at most 4 times a day. It also delays its jobs by 24h.
  - Back off on HTTP 429.
- **Keep private files out of git:** the resume (currently
  `docs/resume.pdf`), the
  generated profile, secrets, the database, and `.superpowers/`. The repo
  isn't under git yet.
- **Project rules:** keep source files under 500 lines.

## 4. Sources

### 4.1 Job boards, no account needed (all verified 2026-11-06)

| Source | Endpoint | Notes |
|---|---|---|
| Remote OK | `GET https://remoteok.com/api` (`?tag=golang`) | JSON array. The first element is a legal notice. Link back required. |
| We Work Remotely | RSS `https://weworkremotely.com/categories/remote-back-end-programming-jobs.rss` | Other category feeds exist. |
| Remotive | `GET https://remotive.com/api/remote-jobs?search=golang` | Jobs delayed 24h. Max 4 calls/day. Link back required. |
| Jobicy | `GET https://jobicy.com/api/v2/remote-jobs?count=50&tag=golang` | Has `geo` and `industry` params and cursor pagination. Credit and link back required. |
| Himalayas | `GET https://himalayas.app/jobs/api` | Cursor pagination (`nextCursor` → `?cursor=`). Offset is deprecated. |
| Working Nomads | `GET https://www.workingnomads.com/api/exposed_jobs/` | JSON. |
| Jobspresso | RSS `https://jobspresso.co/feed/?post_type=job_listing` | |
| Arbeitnow | `GET https://www.arbeitnow.com/api/job-board-api` (`?remote=true`) | Mostly Germany. About 2.5 MB per page. |
| Landing.jobs | `GET https://landing.jobs/api/v1/jobs` | Europe-focused. Includes salary fields. |
| No Fluff Jobs | `GET https://nofluffjobs.com/api/posting` | Poland. Always states a salary. The unfiltered response was **135 MB**, so a filtered query is needed. |
| ~~DOU~~ | ~~RSS `https://jobs.dou.ua/vacancies/feeds/?category=Golang`~~ | **Removed 2026-11-08:** the user does not apply to jobs in Ukraine. `filter.exclude_locations` now hides Ukraine-based jobs from every board. |
| ~~Djinni~~ | ~~RSS `https://djinni.co/jobs/rss/?primary_keyword=Golang`~~ | **Removed 2026-11-08** for the same reason. |
| Golangprojects | RSS `https://www.golangprojects.com/rss.xml`, plus each new job page | Go-only board. The feed has only a teaser and "Remote", so new jobs that pass the filters get their page read for the full description and location. |
| Hacker News "Who is hiring?" | `GET https://hn.algolia.com/api/v1/search_by_date?tags=story,author_whoishiring` to find the monthly thread, then its comments | Each top-level comment is one job, written as free text. |
| The Muse | `GET https://www.themuse.com/api/public/jobs` | Mostly US. **Disabled by default.** |

### 4.2 Company careers pages (one company per request)

These are hiring systems that companies run their own careers pages on. Each
adapter polls a list of watched companies.

| System | Endpoint | Company id example |
|---|---|---|
| Greenhouse | `GET https://boards-api.greenhouse.io/v1/boards/{token}/jobs?content=true` | `gitlab` |
| Lever | `GET https://api.lever.co/v0/postings/{company}?mode=json` | `spotify` |
| Ashby | `GET https://api.ashbyhq.com/posting-api/job-board/{org}?includeCompensation=true` | `ramp` |
| Workable | `GET https://apply.workable.com/api/v1/widget/accounts/{company}` | `hotjar` |
| SmartRecruiters | `GET https://api.smartrecruiters.com/v1/companies/{company}/postings` | `BoschGroup` |
| Recruitee | `GET https://{company}.recruitee.com/api/offers/` | `bunq` |
| Personio | `GET https://{company}.jobs.personio.de/xml` | XML. |
| Breezy | `GET https://{company}.breezy.hr/json` | |
| Workday | `POST https://{tenant}.wd{N}.myworkdayjobs.com/wday/cxs/{tenant}/{site}/jobs` with body `{"appliedFacets":{},"limit":20,"offset":0,"searchText":"go"}` | `nvidia` / `NVIDIAExternalCareerSite`. Descriptions need one extra call per job. |

**Where the watched companies come from:**
1. **The config list.** The user can add companies there. The builder
   provides a starter list.
2. **Automatic discovery.** When a job that **passed the title filter** links
   to a known careers-page URL pattern, that company is added to the watched
   list in the database. The patterns are `boards.greenhouse.io/{x}`,
   `job-boards.greenhouse.io/{x}`, `jobs.lever.co/{x}`, `jobs.ashbyhq.com/{x}`,
   `apply.workable.com/{x}`, `{x}.recruitee.com`, `{x}.jobs.personio.de`,
   `{x}.breezy.hr` and `{tenant}.wdN.myworkdayjobs.com/.../{site}`.

**Keeping the watched list from growing too large:**
- Companies from the config list are polled hourly.
- Discovered companies are polled every 6 hours (configurable).
- A discovered company that hasn't produced a job passing the title filter in
  30 days drops to daily polling.
- A `companies` command lists watched companies and can remove or ignore one.
  Ignored companies are never re-discovered.

### 4.3 Excluded

- **LinkedIn:** the user's decision. A logged-out search exists, but it's
  against LinkedIn's terms.
- **Bot-blocked:** Indeed, Glassdoor, Wellfound, hiring.cafe and Europe
  Remotely. golang.cafe returned 429 on the very first request.
- **HTML-only, so brittle to scrape:** Welcome to the Jungle, JustJoin.it,
  Arc.dev, 4dayweek and Remote Rocketship. These are candidates for later.
- **EU Remote Jobs:** its feed only contains blog posts.

### 4.4 Later

See `docs/pending-sources.md`: the logged-in Greenhouse cross-company search,
and the API-key sources (Adzuna, Findwork.dev, Jooble, Reed, SerpAPI).

## 5. How a scan works

`scan` runs hourly (§8). Each run:

1. **Fetch.** For every enabled source whose own minimum interval has
   elapsed, fetch new jobs. Each source has an interval in config, e.g.
   Remotive 6h, most others 1h. A failing source is logged and recorded with
   its error and time. It never stops the others.
2. **Normalize.** Each adapter maps its site's format to one common job shape:
   source, source job id, URL, title, company, location text, description,
   posted date, apply URL, and salary as stated, if the source gives one.
3. **Skip known jobs.** A job already stored (same source and source id or URL)
   is ignored.
4. **Merge duplicates across sites.** A new job is attached to an existing
   job as another "found on" source, and not rated again, only when all of
   these match:
   - normalized company and title
   - location and remote scope ("Berlin on-site" and "Remote EU" stay
     separate)
   - the existing job was first seen within the last 30 days

   Anything else becomes a new job. A role reopened months later shows up
   fresh and never inherits Viewed or Applied.
5. **Title filter.** This is a free keyword check before any Claude call.
   Config has include and exclude word lists (e.g. drop sales, marketing,
   design). Jobs that fail are recorded so they're not re-checked, but they
   are never shown. Hacker News comments have no title, so the check runs on
   the comment text instead.
6. **Queue for rating.** Two limits from config cap the rating:
   `max_ratings_per_run` (default 30) and `max_ratings_per_day` (default 300).
   Jobs are rated newest first, and the rest wait for later runs. This
   protects the subscription limits on the first run, when every currently
   open job is new.

   Waiting jobs never expire. They appear on the page as **Pending**, with no
   score, sorted below scored jobs. Nothing passing the title filter is
   hidden just because it hasn't been rated yet.
7. **Rate** (§6), then **store.**
8. **Discover companies** (§4.2) from links in the new jobs.

A lock prevents two scans from overlapping. If a run is still going when the
next one starts, the new run exits.

### 5.5 Claude backend

One interface, two implementations, chosen in config:

- **`claude-cli` (v1, default):** calls `claude -p` with the Haiku model and
  JSON output. It runs with no tools and without the user's global CLAUDE.md,
  hooks, plugins or MCP servers. The user's setup has a "Forced Skill
  Activation" prompt hook that would otherwise fire on every call. It also
  runs from a neutral working directory.

  **Login:** on macOS the scan runs as a LaunchAgent, which can use the
  normal Claude Code login stored in the Keychain. On Linux, where cron runs
  it, the fallback is a long-lived token from `claude setup-token`, stored in
  the secrets file.

  The builder confirms the exact flags against the installed Claude Code
  version and verifies a real scheduled call works on macOS.
- **`anthropic-api` (later):** the official Go SDK with `claude-haiku-5-5`
  and an API key from the secrets file. v1 only needs the interface shaped so
  this is a drop-in addition.

## 6. Rating

### 6.1 Profile

`profile` reads the resume PDF and asks Claude to write a short profile:
- the most recent job and its domain
- every domain with its years
- total years of experience and seniority
- skills
- spoken languages with levels

It's saved as an editable text file, and every rating uses it instead of the
PDF. Replacing the PDF and running `profile` again regenerates it. The
user's resume has a clean text layer, with the most recent job at a retail
company.

### 6.2 Dealbreakers (skip)

A skipped job gets no score. It's stored with its reasons and shown only when
"Show skipped" is on.

- **Location.** Skip when the job requires office presence (hybrid or on-site)
  anywhere other than the user's home city, or limits remote work to
  countries or regions that exclude the home country. "Remote EU", "Remote
  Europe", "EMEA" and "Worldwide" count as **eligible**. Per the user, nearly
  all such employers hire from the home country.
- **Role.** Skip anything that isn't a backend role. The role type comes from
  config.
- **Language.** Skip when the job requires **any** language the user doesn't
  speak, e.g. German, Spanish, French, Polish or Hindi. The profile lists
  English (B2) and Russian (native), and the check uses the profile's
  languages, never a fixed list.
  - A posting written entirely in a language the user doesn't speak counts as
    requiring that language.
  - A language listed only as "a plus" or "nice to have" is not a
    requirement: it gets a note, not a skip.

### 6.3 Score (0–100)

Claude returns three part-scores, each 0–100 with a one-line reason:
- **Tech:** required technologies versus the profile's skills.
- **Experience:** years and seniority asked versus the profile.
- **Domain:** a job in a domain the user has worked in scores higher. The
  domain of the most recent job counts the most, and earlier domains count
  less.

The Go code computes the overall score from the parts using weights from
config, so changing weights can re-score without Claude.

**Penalties** are subtracted with a visible note. The first one: a job asking
for English at C1 or above ("fluent", "excellent", "native-level") gets a
config-set penalty and the note "Asks for fluent English (C1)".

### 6.4 Extraction (same call)

- **Salary exactly as the posting states it:** min, max, currency, period and
  raw text. It's shown in the **original currency, never converted**. No
  salary is shown when the posting has none. There are no estimates and no
  "similar jobs" ranges.
- **For free-text sources (Hacker News):** title, company and location.

### 6.5 Rerating

`rerate` marks stored jobs as stale after the profile or the rating rules
change. Hourly scans re-rate stale jobs **after** new ones, within the same
limits.

- **Default scope:** jobs not marked Applied that were first seen in the last
  30 days. Skipped jobs are included, because a profile change, like adding a
  language, can reverse a dealbreaker. `--all` widens the scope to every job.
- **Weight or penalty changes only:** these are recomputed in Go right away,
  with no Claude calls.

## 7. The page

A local web page served by `serve` on 127.0.0.1. It's a dense **table**, the
layout the user chose (mockup A).

- **Columns:** Score, Job, Company, Location, Salary (as stated), Posted,
  Found on, Status, Actions.
- **Default sort:** score, high to low. Posted date is the other sort option.
- **Filters:**
  - search (title or company)
  - posted date range
  - company
  - status (default: New and Viewed, so applied jobs are hidden)
  - minimum score
  - a "Show skipped" toggle with the count of skipped jobs
- **Click a row** to expand it: the three part-scores with their reasons,
  plus notes and penalties. For skipped jobs it shows the skip reasons.
- **Open ↗** opens the original posting in a new tab and marks the job
  **Viewed**.
- **Applied** marks the job **Applied** and reveals an optional **requested
  salary** field (amount and currency). It's saved and shown on the row.
- **Footer:** last scan, next scan, new jobs today, and any failing sources
  with their error and when it happened.
- **New jobs** are visibly marked (bold title and a dot) until viewed.
- **Pending jobs** (not rated yet) show "Pending" instead of a score and sort
  below scored jobs.

## 8. Running it

- One Go binary with commands: `scan`, `serve`, `profile`, `rerate`,
  `companies`.
- **`scan`:** runs every hour. On macOS a LaunchAgent runs it. The user chose
  this over cron so the scan can use the Claude Code login in the Keychain.
  On Linux, cron runs it. The repo ships the LaunchAgent files and a crontab
  example. Logs go to a file.
- **`serve`:** started automatically at login (a macOS LaunchAgent), so the
  page is always available at a bookmarked local address.
- **Storage:** one local SQLite file.
- **Config:** one YAML file, which holds:
  - home country and city, role type, languages
  - resume and profile paths
  - rating weights and penalties
  - title filter lists
  - per-source enable flags and intervals
  - watched companies
  - Claude backend and model
  - the per-run rating limit
- **Secrets:** a separate gitignored file (Claude token, later API keys).
  An example config ships in the repo, and the real config is gitignored.

## 9. Left to the builder

- Libraries for the database, PDF text extraction, HTML templating and RSS.
- Database schema.
- Prompt wording and the exact JSON schema for Claude's output.
- Exact `claude -p` flags (§5.5).
- Defaults:
  - rating weights
  - the C1 penalty size
  - `max_ratings_per_run`
  - source intervals
  - the port
- How company and title names are normalized for duplicate merging.
- The starter list of watched companies.
- How to filter No Fluff Jobs so it doesn't download 135 MB.
- How Hacker News comments are fetched and paged.
- What to show as "Posted" when a source gives no date or only relative text
  (e.g. Workday's "Posted 7 Days Ago"). For example: fall back to the
  first-seen date, marked as such.
- Retry and backoff details.

## 10. Calls made during design (the user hasn't explicitly confirmed these)

- The Muse is included but disabled by default.
- Per-source minimum intervals, and the per-run rating limit (newest first).
- Duplicates across sites are merged by company and title.
- A title keyword filter runs before Claude, and title-filtered jobs are never
  shown.
- Automatic discovery of companies from careers-page links.
- A sources-failing footer, and one failing source never stops the others.
- The resume is turned into an editable profile, used instead of the PDF.
- A posting written entirely in a language the user doesn't speak counts as
  requiring it. A language that's only "a plus" gets a note.
- The overall score is computed in Go from weighted part-scores.
- A search box, a minimum-score filter, and applied jobs hidden by default.
- `serve` runs at login via a LaunchAgent, and storage is SQLite.
- The stripped-down `claude -p` mode.
- In v1 the API backend is only an interface, not built.
- Discovery only uses jobs that passed the title filter. Discovered companies
  are polled every 6h, dropping to daily after 30 quiet days. The `companies`
  command handles remove and ignore.
- Rating limits: 30 per run and 300 per day by default. Waiting jobs show as
  Pending and never expire.
- Merging also requires the same location and remote scope, and a first-seen
  date within 30 days. A reopened role never inherits Applied.
- `rerate` marks jobs stale. Default scope: not Applied, last 30 days, skipped
  jobs included.
- A lock prevents overlapping scans.
