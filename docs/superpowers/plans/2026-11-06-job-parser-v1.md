# Job Parser v1 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build a local Go tool. Every hour it scans about 25 job sources, rates new jobs against the user's resume with Claude Haiku (through the Claude Code CLI), and shows them in a local web table.

**Architecture:** One binary, `jobparser`, with the commands `scan`, `serve`, `profile`, `rerate` and `companies`.
- Source adapters turn each site's format into `job.Posting`.
- `scan` stores postings in SQLite and merges cross-site duplicates. It applies a title filter, rates queued jobs through a `rating.Rater`, and discovers careers-page companies.
- `serve` renders a server-side HTML table from the same database.
- On macOS, launchd runs both commands.

**Tech Stack:**
- Go 1.26: stdlib `net/http`, `html/template`, `log/slog`, `embed`, `encoding/xml`
- `modernc.org/sqlite` v1.61.1 (pure Go)
- `github.com/mmcdole/gofeed` v1.5.0
- `go.yaml.in/yaml/v3` v3.0.6
- Claude Code CLI 2.1.318 (`claude -p`)

**Spec:** `docs/superpowers/specs/2026-11-06-job-parser-design.md`. Read it before any task.

## Global Constraints

- **Module and entry point:** module `JobParser` (existing `go.mod`, `go 1.26`). The entry point stays at root `main.go`. Everything else lives under `internal/`, `config/`, `deploy/` and `scripts/`.
- **File size:** every source file stays under 500 lines (project rule).
- **Dependencies:** only the three libraries above. No CGO.
- **Output:** log with `log/slog`. No `fmt.Println` debugging. Command output goes to the `stdout` writer passed into `cli.Run`.
- **Web server:** binds only to a loopback address. Config validation rejects any other `server.addr`.
- **Links:** every listed job links to its original posting. Remote OK, Remotive and Jobicy require this.
- **Rate limits:** Remotive's interval is at least `6h`. An HTTP 429 is recorded as that source's error, and the source waits for its next interval.
- **Accounts:** no logged-in requests and no LinkedIn.
- **Salaries:** show only salaries the posting states, in the original currency. Never convert or estimate one.
- **Claude CLI calls:** always pass `-p --safe-mode --model <llm.model> --no-session-persistence --disable-slash-commands --output-format json`. Never pass `--bare`, which ignores the subscription login.
- **Git:**
  - Use Conventional Commits (e.g. `feat(store): ...`).
  - Work on `feature/job-parser-v1`, branched from `develop`.
  - Add **no** `Co-Authored-By` trailer (the user's CLAUDE.md rule).
- **Never commit:** `config/config.yaml`, `config/secrets.yaml`, `data/`, `bin/`, `docs/*.pdf`, `.superpowers/`, `.idea/`, `.claude/settings.local.json`.
- **Tests:** offline only, using a fixture-routing HTTP client and a fake `claude` script. Real-network tests run only under build tag `live` (Task 21).
- **UI:** the job table follows mockup A in `.superpowers/brainstorm/49873-1793964601/content/job-list-layout.html` (the "Dense table" option). The file is local and not in git.

## Review Focus

1. **"Go-to-Market Manager" must not pass the Go keyword filter.** Whole-word matching plus the default exclude list handles it. Test in Task 7.
2. **A failing Claude CLI stops rating for that run.** A failure means logged out, usage limit hit, or non-zero exit. The jobs stay Pending with attempts unchanged, and the footer shows Claude as failing. Jobs must not be marked Failed. Test in Task 18.
3. **launchd starts the binary with working directory `/`.** Relative paths in the config resolve against the config file's directory. Test in Task 1.
4. **A broken source fails alone.** An HTML error page, malformed JSON or an oversized body (No Fluff unfiltered is 135 MB) is recorded as that source's error. Every other source still ingests. Tests in Tasks 6 and 18.
5. **Job identity over time.** A job re-fetched every hour after being marked Applied keeps Applied. The same role reposted more than 30 days later shows up as a new job with status New. Test in Task 4.

---

## File Structure

```
main.go                                   signal-aware entry → cli.Run
internal/config/{config.go,secrets.go}    Config, Default, Load, path resolution, validation; Secrets
internal/job/{job.go,text.go}             Posting, Salary, MergeKey; StripHTML, ParseTime, Truncate
internal/rating/{rating.go,prompt.go}     Result types, Rater/Profiler, Overall; prompts and JSON schema
internal/rating/claudecli/claudecli.go    `claude -p` backend
internal/store/{store.go,schema.sql}      Open (WAL), embedded schema
internal/store/jobs.go                    Known, Ingest, MarkViewed, MarkApplied, ListJobs, CompanyNames, NewSince
internal/store/ratings.go                 RatingQueue, SaveRating, failures, calls, MarkStale
internal/store/{companies.go,runs.go}     watched companies; source run status
internal/filter/title.go                  title keyword filter
internal/sources/{source.go,client.go}    interfaces, DisplayName, FlexString; HTTP client
internal/sources/sourcetest/sourcetest.go fixture-routing client for tests
internal/sources/boards/*.go              registry + remoteok, remotive, jobicy, himalayas, workingnomads,
                                          arbeitnow, landingjobs, themuse, rss, hackernews, nofluff
internal/sources/ats/*.go                 registry + greenhouse, lever, ashby, workable, smartrecruiters,
                                          recruitee, personio, breezy, workday, discover
internal/scan/{scan.go,schedule.go,lock.go}
internal/cli/{cli.go,wire.go}
internal/web/{server.go,view.go}, internal/web/templates/list.html, internal/web/static/{app.css,app.js}
config/config.example.yaml
deploy/launchd/*.plist.tmpl, deploy/cron.example, scripts/install-launchd.sh
```

Tests live beside the code. Fixtures go in each package's `testdata/`.

---

### Task 1: Repository setup and config loading

**Files:**
- Create: `.gitignore`, `config/config.example.yaml`, `internal/config/config.go`, `internal/config/secrets.go`, `internal/config/config_test.go`
- Modify: `go.mod` (add `go.yaml.in/yaml/v3`)

**Interfaces:**
- Produces:
```go
package config
type Config struct {
    Dir         string              `yaml:"-"`            // absolute dir of the loaded file
    DataDir     string              `yaml:"data_dir"`
    SecretsFile string              `yaml:"secrets_file"`
    Person      Person              `yaml:"person"`
    LLM         LLM                 `yaml:"llm"`
    Rating      Rating              `yaml:"rating"`
    Filter      Filter              `yaml:"filter"`
    Server      Server              `yaml:"server"`
    HTTP        HTTP                `yaml:"http"`
    Sources     Sources             `yaml:"sources"`
    Companies   map[string][]string `yaml:"companies"`    // ats name → slugs
    Discovery   Discovery           `yaml:"discovery"`
}
type Person struct{ HomeCountry, HomeCity, Role, Resume, Profile string }       // yaml: home_country, home_city, role, resume, profile
type LLM struct{ Backend, Model, ClaudePath string; Timeout time.Duration }      // backend, model, claude_path, timeout
type Weights struct{ Tech, Experience, Domain float64 }                          // tech, experience, domain
type Rating struct{ Weights Weights; EnglishC1Penalty, MaxPerRun, MaxPerDay, RerateWindowDays int } // weights, english_c1_penalty, max_per_run, max_per_day, rerate_window_days
type Filter struct{ Include, Exclude []string }
type Server struct{ Addr string }
type HTTP struct{ UserAgent string; Timeout time.Duration; MaxBodyMB int }       // user_agent, timeout, max_body_mb
type Sources struct{ Boards map[string]Board; RSS []Feed; ATS map[string]ATSConf } // boards, rss, ats
type Board struct{ Enabled bool; Interval time.Duration; URL string }            // URL "" = adapter default
type Feed struct{ Name, URL string; Enabled bool; Interval time.Duration; TitleFormat string } // title_format: "company: title" | "free_text" | ""
type ATSConf struct{ Enabled bool; Interval time.Duration; SearchText string }   // search_text (workday only)
type Discovery struct{ Enabled bool; Interval time.Duration; QuietAfterDays int; QuietInterval time.Duration } // quiet_after_days, quiet_interval
func Default() Config
func Load(path string) (*Config, error)
func (c *Config) Path(p string) string // p if absolute, else filepath.Join(c.Dir, p)
type Secrets struct{ ClaudeOAuthToken string `yaml:"claude_oauth_token"`; AnthropicAPIKey string `yaml:"anthropic_api_key"` }
func LoadSecrets(path string) (Secrets, error) // missing file → Secrets{}, nil
```

**Defaults (`Default()`):**
- **Paths:** `data_dir: data`, `secrets_file: secrets.yaml`, `person.role: backend`. `person.profile` empty means `<DataDir>/profile.md`.
- **LLM:** `claude-cli`, model `haiku`, `claude_path: claude`, timeout `2m`.
- **Rating:**
  - weights 0.4 / 0.3 / 0.3
  - `english_c1_penalty: 10`, `max_per_run: 30`, `max_per_day: 300`, `rerate_window_days: 30`
- **Server and HTTP:**
  - `server.addr: 127.0.0.1:8742`
  - user agent `JobParser/0.1 (personal job search tool)`, timeout `30s`, `max_body_mb: 25`
- **Discovery:** enabled, interval `6h`, `quiet_after_days: 30`, quiet interval `24h`.
- **Boards:** all enabled at `1h` except:
  - `remotive` (`6h`)
  - `hackernews` (`6h`)
  - `themuse` (`enabled: false`, `6h`)

  The full list is `remoteok`, `remotive`, `jobicy`, `himalayas`, `workingnomads`, `arbeitnow`, `landingjobs`, `nofluffjobs`, `hackernews`, `themuse`.
- **RSS feeds** (all enabled, `1h`):

  | Name | URL | Title format |
  |---|---|---|
  | `weworkremotely` | `https://weworkremotely.com/categories/remote-back-end-programming-jobs.rss` | `company: title` |
  | `jobspresso` | `https://jobspresso.co/feed/?post_type=job_listing` | `free_text` |
  | `dou` | `https://jobs.dou.ua/vacancies/feeds/?category=Golang` | `free_text` |
  | `djinni` | `https://djinni.co/jobs/rss/?primary_keyword=Golang` | `free_text` |
  | `golangprojects` | `https://www.golangprojects.com/rss.xml` | `free_text` |

- **Careers-page systems** (all 9 enabled, `1h`): `greenhouse`, `lever`, `ashby`, `workable`, `smartrecruiters`, `recruitee`, `personio`, `breezy`, `workday`. Workday's `search_text` is `golang`.
- **`filter.include`:** `engineer, developer, programmer, golang, go, backend, back-end, back end, architect, sre, site reliability, platform, tech lead, team lead`
- **`filter.exclude`:** `go-to-market, sales, marketing, designer, recruiter, recruiting, account executive, account manager, customer success, support, frontend, front-end, front end, ios, android, mobile, data scientist, data analyst, machine learning, qa, tester, intern, internship, junior, working student, werkstudent, hr, finance, legal`

**`Load` rules:**
- Start from `Default()` and unmarshal the YAML over it.
- Set `Dir` to the absolute directory of `path`.
- Resolve `DataDir`, `SecretsFile`, `Person.Resume` and `Person.Profile` with `Path`.
- Validate:
  - `llm.backend` must be `claude-cli`. `anthropic-api` gives the error `anthropic-api backend not implemented yet`, and anything else gives `unknown llm.backend`.
  - Weights must be ≥ 0 and sum to more than 0. Otherwise the error contains `weights`.
  - The `server.addr` host must be `127.0.0.1`, `localhost` or `::1`. Otherwise the error contains `loopback`.
  - `max_per_run` and `max_per_day` must be ≥ 0.

- [ ] **Step 1: Initialize git**

```bash
cd path/to/JobParser
git init -b master
```

Write `.gitignore` with the never-commit list from Global Constraints. Then:

```bash
git add .gitignore go.mod main.go docs/
git status --short   # confirm no docs/*.pdf, .superpowers, .idea staged
git commit -m "chore: initial skeleton with design spec and plan"
git checkout -b develop && git checkout -b feature/job-parser-v1
```

- [ ] **Step 2: Write failing tests in `internal/config/config_test.go`**
  - `TestLoadResolvesRelativePaths`:
    1. Write `tmp/config/config.yaml` with `data_dir: ../data` and `person: {resume: ../docs/cv.pdf}`.
    2. Call `t.Chdir("/")`, then `Load(abs)`.
    3. Assert `DataDir == tmp/data`, `Person.Resume == tmp/docs/cv.pdf`, `Person.Profile == tmp/data/profile.md` and `SecretsFile == tmp/config/secrets.yaml`.
  - `TestLoadOverlaysDefaults`: the YAML sets only `rating: {max_per_run: 5}` and `llm: {timeout: 90m}`.
    - `MaxPerRun == 5`, `MaxPerDay == 300`, `Weights == Weights{0.4, 0.3, 0.3}`
    - `Sources.Boards["remotive"].Interval == 6*time.Hour`
    - `Sources.Boards["themuse"].Enabled == false`
    - `LLM.Model == "haiku"`, `LLM.Timeout == 90*time.Minute`
  - `TestLoadRejects` (table-driven):
    - `server: {addr: "0.0.0.0:8742"}` → error contains `loopback`
    - `llm: {backend: anthropic-api}` → error contains `not implemented`
    - `rating: {weights: {tech: 0, experience: 0, domain: 0}}` → error contains `weights`
  - `TestLoadSecrets`: a missing path gives `Secrets{}` and nil. A file containing `claude_oauth_token: tok` gives `ClaudeOAuthToken == "tok"`.

- [ ] **Step 3: Run the tests and confirm they fail.**
  `go test ./internal/config/ -v` → FAIL, because the package is undefined.

- [ ] **Step 4: Implement `config.go` and `secrets.go`**
  Run `go get go.yaml.in/yaml/v3@v3.0.6`. yaml v3 decodes duration strings such as `90m` into `time.Duration` fields directly.

- [ ] **Step 5: Run the tests and confirm they pass.**
  `go test ./internal/config/ -v` → PASS.

- [ ] **Step 6: Write `config/config.example.yaml`**
  Include every default key, commented, plus:
  - `data_dir: ../data`
  - `person: {home_country: Germany, home_city: Berlin, role: backend, resume: ../docs/resume.pdf, profile: ../data/profile.md}`
  - a `companies:` block with probe-verified seeds:
    - `greenhouse: [gitlab]`
    - `lever: [spotify]`
    - `ashby: [ramp]`
    - `smartrecruiters: [BoschGroup]`
    - `recruitee: [bunq]`
    - `workday: [nvidia.wd5.myworkdayjobs.com/NVIDIAExternalCareerSite]`

  Add a test, `TestExampleConfigLoads`: `Load("../../config/config.example.yaml")` returns no error.

- [ ] **Step 7: Commit**
  `git add -A && git commit -m "feat(config): load YAML config with defaults, path resolution and validation"`

---

### Task 2: Job model and text helpers

**Files:**
- Create: `internal/job/job.go`, `internal/job/text.go`, `internal/job/job_test.go`

**Interfaces:**
- Produces:
```go
package job
type Salary struct{ Min, Max float64; Currency, Period, Text string }
func (s Salary) IsZero() bool
func (s Salary) Display() string
type Posting struct {
    Source, SourceJobID, URL, ApplyURL string
    Title, Company, Location, Description string // Description is plain text
    PostedAt time.Time                           // zero = unknown
    Salary   Salary                              // as stated by structured source fields
    FreeText bool                                // Claude extracts title/company/location
}
func Normalize(s string) string
func MergeKey(company, title, location string) string // Normalize(company)+"|"+Normalize(title)+"|"+Normalize(location)
func StripHTML(s string) string
func ParseTime(s string) time.Time   // UTC; zero if unparseable
func Truncate(s string, max int) string
```

- [ ] **Step 1: Write failing tests in `job_test.go`** (table-driven, exact values)

`Salary.Display`:

| Input | Output |
|---|---|
| `{Min:4200, Max:5040, Currency:"EUR", Period:"month"}` | `"4,200–5,040 EUR / month"` |
| `{Min:100000, Currency:"USD", Period:"year"}` | `"100,000 USD / year"` |
| `{Text:"$120k–$150k"}` | `"$120k–$150k"` |
| `Salary{}` | `""` |

`Normalize`:

| Input | Output |
|---|---|
| `"Brightcart GmbH"` | `"brightcart"` |
| `"Acme, Inc."` | `"acme"` |
| `"Senior Golang Entwickler (m/w/d)"` | `"senior golang entwickler"` |
| `"  Remote – EU! "` | `"remote eu"` |

`MergeKey`: `("Brightcart GmbH", "Senior Go Engineer", "Remote · Europe")` → `"brightcart|senior go engineer|remote europe"`.

`StripHTML`:

| Input | Output |
|---|---|
| `<p>Hello&nbsp;<b>world</b></p><ul><li>Go</li><li>Kafka</li></ul>` | `"Hello world\nGo\nKafka"` |
| `&lt;p&gt;Hi &amp;amp; bye&lt;/p&gt;` (escaped HTML) | `"Hi & bye"` |
| `<a href="https:&#x2F;&#x2F;x.io&#x2F;jobs">apply</a>` | `"apply (https://x.io/jobs)"` |
| `<a href="https://x.io">https://x.io</a>` | `"https://x.io"` |

`ParseTime`:

| Input | Output |
|---|---|
| `"2026-11-02T20:01:00"` | `2026-11-02 20:01:00 UTC` |
| `"2026-11-05T03:10:45-05:00"` | `08:10:45 UTC` |
| `"2026-10-30 15:29:49 UTC"` | UTC |
| `"2026-10-30"` | midnight UTC |
| `"garbage"` | zero |

`Truncate`: `("héllo", 3)` → `"hél\n[truncated]"`. A string under the limit is returned unchanged.

- [ ] **Step 2: Run and confirm failure.**
  `go test ./internal/job/ -v` → FAIL.

- [ ] **Step 3: Implement**
  - **`Normalize`:**
    1. Lowercase.
    2. Drop the gender tags `(m/w/d)`, `(f/m/d)`, `(m/f/d)`, `(w/m/d)` and `(all genders)`.
    3. Replace every non-letter, non-digit rune with a space, then collapse spaces.
    4. Drop trailing legal-suffix tokens repeatedly: `gmbh inc ltd llc bv ag sa sro oy ab plc`, and the token sequence `sp z o o`.
  - **`StripHTML`:**
    1. If the input contains `&lt;` and no `<`, unescape it once first.
    2. Turn `<a href=X>T</a>` into `T (X)`, or just `X` when `T == X`, with the href unescaped.
    3. Turn block tags (`p br li div h1-h6 ul ol tr`) into newlines and drop other tags.
    4. Unescape entities and map `&nbsp;` to a space.
    5. Trim each line and drop empty lines.
  - **`Truncate`:** counts runes and appends `"\n[truncated]"` when it cuts.

- [ ] **Step 4: Run and confirm everything passes.**
  `go test ./internal/job/ -v` → PASS.

- [ ] **Step 5: Commit**
  `git add internal/job && git commit -m "feat(job): add posting model, normalization and text helpers"`

---

### Task 3: Rating core: types, scoring, prompts, schema

**Files:**
- Create: `internal/rating/rating.go`, `internal/rating/prompt.go`, `internal/rating/rating_test.go`

**Interfaces:**
- Consumes: `config.Weights`, `job.Posting`, `job.Salary`
- Produces:
```go
package rating
type Part struct{ Score int `json:"score"`; Reason string `json:"reason"` }
type SkipReason struct{ Kind string `json:"kind"`; Text string `json:"text"` } // kind: location|role|language
type SalaryOut struct {
    Stated bool `json:"stated"`; Min float64 `json:"min"`; Max float64 `json:"max"`
    Currency string `json:"currency"`; Period string `json:"period"`; Text string `json:"text"`
}
func (s SalaryOut) ToSalary() job.Salary // zero unless Stated
type Result struct {
    Skip bool `json:"skip"`; SkipReasons []SkipReason `json:"skip_reasons"`
    Tech Part `json:"tech"`; Experience Part `json:"experience"`; Domain Part `json:"domain"`
    EnglishC1 bool `json:"english_c1"`; Notes []string `json:"notes"`; Salary SalaryOut `json:"salary"`
    Title string `json:"title"`; Company string `json:"company"`; Location string `json:"location"`
}
type Prefs struct{ HomeCountry, HomeCity, Role string }
type Input struct{ Profile string; Prefs Prefs; Job job.Posting }
type Rater interface{ Rate(ctx context.Context, in Input) (Result, error) }
type Profiler interface{ BuildProfile(ctx context.Context, resumePath string) (string, error) }
var ErrBackend = errors.New("rating backend unavailable") // systemic: stop rating this run
var ErrBadOutput = errors.New("rating output invalid")     // this job only
const MaxDescriptionRunes = 30000
func Overall(tech, experience, domain int, englishC1 bool, w config.Weights, penalty int) int
func C1Note(penalty int) string // "Asks for fluent English (C1), −10"
func SystemPrompt() string
func UserPrompt(in Input) string
func ResultSchema() string
func ProfileSystemPrompt() string
func ProfilePrompt(resumePath string) string
```

- [ ] **Step 1: Write failing tests**
  - `TestOverall` (weights `{0.4,0.3,0.3}`, penalty 10):

    | Parts | English C1 | Score |
    |---|---|---|
    | 90 / 95 / 95 | false | 93 |
    | 90 / 95 / 95 | true | 83 |
    | 5 / 5 / 5 | true | 0 (clamped) |
    | 120 / 100 / 100 | false | 100 (parts clamped to 0–100) |

    Weights `{0,0,0}` with parts 60 / 80 / 100 give 80 (plain average).
  - `TestC1Note`: `C1Note(10) == "Asks for fluent English (C1), −10"`.
  - `TestResultSchema`:
    - The schema is valid JSON.
    - The top-level `required` lists all 11 `Result` keys.
    - Every object level has `"additionalProperties": false`.
    - `Skip`'s `kind` is an enum of `location`, `role` and `language`.
  - `TestSystemPromptRules`: the prompt contains each of `Remote EU`, `EMEA`, `Worldwide`, `hybrid`, `backend`, `nice to have`, `C1`, `most recent`.
  - `TestUserPrompt`:
    - With `Prefs{"Germany","Berlin","backend"}`, the prompt contains `Berlin, Germany` and `backend`, plus the profile text and the job title.
    - A 30,001-rune description produces a prompt containing `[truncated]`.
    - When `FreeText` is true, the prompt contains `Extract the job title, company and location`. Otherwise it contains `Leave title, company and location empty`.
  - `TestProfilePrompt`: contains the resume path and all five section headings below.
  - `TestToSalary`: `Stated:false` gives a zero salary. `Stated:true, Min:5000, Currency:"EUR", Period:"month"` gives the matching `job.Salary`.

- [ ] **Step 2: Run and confirm failure.**
  `go test ./internal/rating/ -v` → FAIL.

- [ ] **Step 3: Implement `rating.go`**
  `Overall`:
  1. Clamp each part to 0–100.
  2. Take the weighted mean: `(wT·t + wE·e + wD·d) / (wT+wE+wD)`. If the weights sum to 0, use the plain mean.
  3. Round it.
  4. Subtract `penalty` if `englishC1`.
  5. Clamp to 0–100.

- [ ] **Step 4: Implement `prompt.go`**
  `SystemPrompt` must state these rules (spec §6.2–6.4):
  - **Location:** skip when office presence (hybrid or on-site) is required anywhere other than the home city, or when remote work is limited to countries or regions that exclude the home country. "Remote EU", "Remote Europe", "EMEA" and "Worldwide" are eligible.
  - **Role:** skip anything that isn't the target role (backend).
  - **Language:** skip when any language the candidate's profile doesn't list is required. A posting written entirely in such a language counts as requiring it. A language that's only "a plus" or "nice to have" goes in `notes` and isn't a skip.
  - **English:** set `english_c1` when English at C1 or above is required ("fluent", "excellent", "native-level").
  - **Scores:** tech, experience and domain, each 0–100 with a one-line reason. The domain of the most recent job counts the most, and earlier domains count less.
  - **Salary:** extract it only as the posting states it. Never estimate one.
  - **Skipped jobs:** still return all fields.

  `UserPrompt` contains, in order:
  - a profile block
  - `Home: <city>, <country>`
  - `Target role: <role>`
  - the job's title, company, location and description (`Truncate` to `MaxDescriptionRunes`)
  - the free-text instruction (see `TestUserPrompt`)

  `ProfileSystemPrompt` and `ProfilePrompt(path)` tell Claude to read the PDF at `path` with the Read tool and output Markdown with exactly these headings:
  - `## Most recent job` (one line: employer — title (dates), domain: business domain or industry, **not** a web domain)
  - `## Domains` (`- <domain>: <years> years (<employers>)`)
  - `## Experience` (total years, seniority)
  - `## Skills`
  - `## Languages` (`- <language>: <level>`)

- [ ] **Step 5: Run and confirm everything passes.**
  `go test ./internal/rating/ -v` → PASS.

- [ ] **Step 6: Commit**
  `git add internal/rating && git commit -m "feat(rating): add result types, weighted score, prompts and output schema"`

---

### Task 4: Store: schema, ingest, statuses, listing

**Files:**
- Create: `internal/store/schema.sql`, `internal/store/store.go`, `internal/store/jobs.go`, `internal/store/jobs_test.go`
- Modify: `go.mod` (add `modernc.org/sqlite@v1.61.1`)

**Interfaces:**
- Consumes: `job.Posting`, `job.Salary`, `job.MergeKey`, `rating.Part`, `rating.SkipReason`
- Produces:
```go
package store
type Store struct{ /* *sql.DB */ }
func Open(path string) (*Store, error) // driver "sqlite"; PRAGMA journal_mode=WAL, busy_timeout=5000, foreign_keys=ON; applies schema.sql
func (s *Store) Close() error
type Outcome int
const ( Known Outcome = iota; Merged; Inserted )
const ( StateFiltered = "filtered"; StatePending = "pending"; StateRated = "rated"; StateSkipped = "skipped"; StateFailed = "failed" )
const ( StatusNew = "new"; StatusViewed = "viewed"; StatusApplied = "applied" )
const MergeWindow = 30 * 24 * time.Hour
func (s *Store) Known(ctx context.Context, source, sourceJobID string) (bool, error)
func (s *Store) Ingest(ctx context.Context, p job.Posting, passed bool, now time.Time) (int64, Outcome, error)
func (s *Store) MarkViewed(ctx context.Context, id int64) (url string, err error) // only new→viewed
func (s *Store) MarkApplied(ctx context.Context, id int64, amount float64, currency string) error // amount 0 = not given
type SourceLink struct{ Source, URL string }
type JobRow struct {
    ID int64; Title, Company, Location, URL, Description string
    PostedAt time.Time; PostedKnown bool; FirstSeenAt time.Time
    Salary job.Salary; State, Status string; FreeText bool; Attempts int
    RequestedAmount float64; RequestedCurrency string
    Tech, Experience, Domain rating.Part; EnglishC1 bool
    Notes []string; SkipReasons []rating.SkipReason
    Sources []SourceLink // ordered by seen_at
}
type ListFilter struct {
    Query, Company string; PostedFrom, PostedTo time.Time // zero = open
    Statuses []string; ShowSkipped bool                    // empty Statuses = all
}
func (s *Store) ListJobs(ctx context.Context, f ListFilter) ([]JobRow, error)
func (s *Store) CountSkipped(ctx context.Context, f ListFilter) (int, error) // same filter, state=skipped
func (s *Store) CompanyNames(ctx context.Context) ([]string, error)          // distinct non-filtered, sorted
func (s *Store) NewSince(ctx context.Context, t time.Time) (int, error)      // non-filtered, first_seen_at ≥ t
```

`schema.sql` (embedded with `//go:embed`). Timestamps are unix seconds.

```sql
CREATE TABLE IF NOT EXISTS jobs (
  id INTEGER PRIMARY KEY, merge_key TEXT NOT NULL,
  title TEXT NOT NULL, company TEXT NOT NULL DEFAULT '', location TEXT NOT NULL DEFAULT '',
  url TEXT NOT NULL, apply_url TEXT NOT NULL DEFAULT '', description TEXT NOT NULL DEFAULT '',
  free_text INTEGER NOT NULL DEFAULT 0, posted_at INTEGER, first_seen_at INTEGER NOT NULL,
  salary_min REAL NOT NULL DEFAULT 0, salary_max REAL NOT NULL DEFAULT 0,
  salary_currency TEXT NOT NULL DEFAULT '', salary_period TEXT NOT NULL DEFAULT '', salary_text TEXT NOT NULL DEFAULT '',
  state TEXT NOT NULL, stale INTEGER NOT NULL DEFAULT 0, attempts INTEGER NOT NULL DEFAULT 0,
  status TEXT NOT NULL DEFAULT 'new', requested_amount REAL NOT NULL DEFAULT 0, requested_currency TEXT NOT NULL DEFAULT '',
  tech_score INTEGER NOT NULL DEFAULT 0, tech_reason TEXT NOT NULL DEFAULT '',
  exp_score INTEGER NOT NULL DEFAULT 0, exp_reason TEXT NOT NULL DEFAULT '',
  domain_score INTEGER NOT NULL DEFAULT 0, domain_reason TEXT NOT NULL DEFAULT '',
  english_c1 INTEGER NOT NULL DEFAULT 0, notes TEXT NOT NULL DEFAULT '[]', skip_reasons TEXT NOT NULL DEFAULT '[]',
  rated_at INTEGER
);
CREATE INDEX IF NOT EXISTS jobs_merge ON jobs(merge_key, first_seen_at);
CREATE INDEX IF NOT EXISTS jobs_state ON jobs(state);
CREATE TABLE IF NOT EXISTS job_sources (
  source TEXT NOT NULL, source_job_id TEXT NOT NULL,
  job_id INTEGER NOT NULL REFERENCES jobs(id) ON DELETE CASCADE,
  url TEXT NOT NULL, seen_at INTEGER NOT NULL, PRIMARY KEY (source, source_job_id)
);
CREATE TABLE IF NOT EXISTS companies (
  ats TEXT NOT NULL, slug TEXT NOT NULL, origin TEXT NOT NULL, ignored INTEGER NOT NULL DEFAULT 0,
  added_at INTEGER NOT NULL, last_polled_at INTEGER, last_relevant_at INTEGER,
  last_error TEXT NOT NULL DEFAULT '', last_error_at INTEGER, PRIMARY KEY (ats, slug)
);
CREATE TABLE IF NOT EXISTS source_runs (
  source TEXT PRIMARY KEY, last_run_at INTEGER, last_ok_at INTEGER,
  last_error TEXT NOT NULL DEFAULT '', last_error_at INTEGER, last_count INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS rating_calls (at INTEGER NOT NULL);
```

**`Ingest` algorithm:**
1. Validate the posting. An empty `SourceJobID` or `URL` is an error. So is an empty `Title` unless `FreeText`.
2. If `(source, source_job_id)` already exists, return that job's id and `Known`. Its status is untouched.
3. If `passed` and a non-filtered job has the same `merge_key` and `first_seen_at ≥ now−MergeWindow`, insert a `job_sources` row pointing to it and return `Merged`.
4. Otherwise insert a new job with state `pending` (or `filtered` when `passed` is false), plus its `job_sources` row, and return `Inserted`.

- [ ] **Step 1: Write failing tests in `jobs_test.go`**
  Use a helper `newStore(t)` that opens `t.TempDir()/test.db`, and a helper posting `p(source, id, title, company, location)`.
  - `TestIngestKnownKeepsStatus`:
    1. Ingest a posting (`remoteok` id `1`) as passed → `Inserted`.
    2. `MarkApplied(id, 6000, "EUR")`.
    3. Ingest it again → `Known` with the same id.
    4. `ListJobs{Statuses: ["applied"]}` shows the row with `Status == "applied"`, `RequestedAmount == 6000` and `RequestedCurrency == "EUR"`.
  - `TestIngestMergesAcrossSources`: two postings with the same company, title and location, from `remoteok` and `himalayas`, ingested 2 days apart. The second returns `Merged` with the same id. `ListJobs` gives one row whose `Sources` are both links, in first-seen order.
  - `TestIngestNoMergeAcrossLocations`: locations `"Berlin"` and `"Remote EU"` produce two rows.
  - `TestIngestRepostAfterWindow`: the first posting is applied. A second posting with the same key and a new source id arrives at `t0 + 31 days` → `Inserted` with a new id and `Status == "new"`.
  - `TestFilteredNeverListed`: `passed=false` → `Inserted`. `ListJobs{ShowSkipped:true}` doesn't contain it.
  - `TestMarkViewedOnlyFromNew`: `new` becomes `viewed`, and `MarkViewed` returns the URL. An `applied` job stays `applied`.
  - `TestListFilters`:
    - `Query "go eng"` matches `"Senior Go Engineer"`, case-insensitively.
    - `Company` is an exact match.
    - `PostedFrom` and `PostedTo` filter on `COALESCE(posted_at, first_seen_at)`.
    - Skipped rows (set the state via SQL in the test) are hidden unless `ShowSkipped`.
    - `CountSkipped` counts them.
  - `TestIngestValidation`: an empty `SourceJobID` gives an error.

- [ ] **Step 2: Run and confirm failure.**
  `go test ./internal/store/ -v` → FAIL.

- [ ] **Step 3: Implement `store.go` and `jobs.go`**
  Run `go get modernc.org/sqlite@v1.61.1`. `notes` and `skip_reasons` are stored as JSON. `ListJobs` excludes `filtered` and returns `pending`, `rated` and `failed` (plus `skipped` when `ShowSkipped`). Load `Sources` with a second query over the returned ids.

- [ ] **Step 4: Run and confirm everything passes.**
  `go test ./internal/store/ -v` → PASS.

- [ ] **Step 5: Commit**
  `git add internal/store go.mod go.sum && git commit -m "feat(store): add SQLite schema, ingest with cross-site merge, statuses and listing"`

---

### Task 5: Store: rating queue, companies, source runs

**Files:**
- Create: `internal/store/ratings.go`, `internal/store/companies.go`, `internal/store/runs.go`, `internal/store/ratings_test.go`, `internal/store/companies_test.go`

**Interfaces:**
- Consumes: `rating.Result`, `rating.SalaryOut.ToSalary`, `job.Posting`
- Produces:
```go
type QueueItem struct{ ID int64; Posting job.Posting }
func (s *Store) RatingQueue(ctx context.Context, limit int) ([]QueueItem, error)
func (s *Store) SaveRating(ctx context.Context, id int64, r rating.Result, now time.Time) error
func (s *Store) RecordRatingFailure(ctx context.Context, id int64) error // attempts++; state failed at 3
func (s *Store) RecordRatingCall(ctx context.Context, now time.Time) error
func (s *Store) RatingCallsSince(ctx context.Context, t time.Time) (int, error)
func (s *Store) MarkStale(ctx context.Context, since time.Time, all bool) (int, error)
type Company struct {
    ATS, Slug, Origin string; Ignored bool // origin: "config" | "discovered"
    AddedAt, LastPolledAt, LastRelevantAt, LastErrorAt time.Time; LastError string
}
func (s *Store) SyncConfigCompanies(ctx context.Context, seeds map[string][]string, now time.Time) error
func (s *Store) AddDiscovered(ctx context.Context, ats, slug string, now time.Time) (bool, error)
func (s *Store) ListCompanies(ctx context.Context) ([]Company, error) // ordered by ats, slug
func (s *Store) RemoveCompany(ctx context.Context, ats, slug string) error
func (s *Store) IgnoreCompany(ctx context.Context, ats, slug string) error // upsert ignored=1
func (s *Store) RecordCompanyPoll(ctx context.Context, ats, slug string, now time.Time, relevant bool, fetchErr error) error
type SourceRun struct{ Source, LastError string; LastRunAt, LastOKAt, LastErrorAt time.Time; LastCount int }
func (s *Store) RecordSourceRun(ctx context.Context, source string, now time.Time, count int, fetchErr error) error
func (s *Store) SourceRuns(ctx context.Context) ([]SourceRun, error) // ordered by source
```

**Rules:**
- **`RatingQueue`:** first `state='pending' AND attempts<3`, newest first by `COALESCE(posted_at, first_seen_at)`. Then `stale=1 AND state IN ('rated','skipped')`, newest first. Return at most `limit` items in total.
- **`SaveRating`:**
  - Set `state` to `skipped` if `r.Skip`, otherwise `rated`.
  - Store the parts, `english_c1`, `notes`, `skip_reasons`, `stale=0`, `attempts=0` and `rated_at`.
  - Write `r.Salary.ToSalary()` only when the stored salary is empty (min, max and text all empty).
  - For `free_text` jobs, overwrite title, company and location with the non-empty values from `r`.
- **`MarkStale(since, all)`:**
  - With `all=false`: jobs not `applied` with `first_seen_at ≥ since`. With `all=true`: every job.
  - `rated` and `skipped` jobs get `stale=1`.
  - `failed` jobs go back to `pending` with `attempts=0`.
  - Returns the number of rows changed.
- **`SyncConfigCompanies`:**
  - Upsert each seed with `origin='config'`. An existing discovered row becomes `config`.
  - Delete `config` rows that are no longer in `seeds`.
- **`AddDiscovered`:** returns false if the row already exists, ignored or not.
- **`RecordCompanyPoll`:**
  - Sets `last_polled_at`.
  - On error, sets `last_error` and `last_error_at`. On success, clears `last_error`.
  - Sets `last_relevant_at = now` when `relevant`.

- [ ] **Step 1: Write failing tests**
  - `TestRatingQueueOrder`: pending jobs posted at t1 < t2 < t3, plus one stale rated job and one failed job → `RatingQueue(10)` returns t3, t2, t1, then the stale one. The failed job is absent. `RatingQueue(2)` returns t3, t2.
  - `TestSaveRatingStates`:
    - `Skip=false` gives `rated` with stored parts. `Skip=true` with a reason gives `skipped` and the reason round-trips.
    - A job with source salary `{Min:90000,...}` keeps it even when `r.Salary` is stated differently. A job without a salary takes `r`'s.
    - A free-text job takes `r.Title`, `r.Company` and `r.Location`.
  - `TestRatingFailures`: three `RecordRatingFailure` calls give `failed`, and the job is excluded from the queue. `MarkStale(since, false)` returns it to `pending` with attempts 0.
  - `TestMarkStaleScope`:
    - An applied job is excluded unless `all`.
    - A job first seen before `since` is excluded unless `all`.
    - A skipped job is included.
    - The returned count matches.
  - `TestRatingCallsSince`: calls at `t`, `t+1h`, `t+25h` → `RatingCallsSince(t+25h−24h) == 2`.
  - `TestCompanies`:
    1. `Sync({"greenhouse":["gitlab"]})` gives origin `config`.
    2. `AddDiscovered("greenhouse","gitlab")` → false.
    3. `AddDiscovered("lever","finch")` → true, with origin `discovered`.
    4. `IgnoreCompany("ashby","x")`, then `AddDiscovered("ashby","x")` → false.
    5. `Sync({})` deletes gitlab.
    6. `RecordCompanyPoll` with an error sets `LastError`. A later success clears it, and `relevant=true` sets `LastRelevantAt`.
  - `TestSourceRuns`: an OK run sets `LastOKAt` and `LastCount`. An error run sets `LastError` and `LastErrorAt` and keeps the earlier `LastOKAt`.

- [ ] **Step 2: Run and confirm failure.**
  `go test ./internal/store/ -v` → FAIL.

- [ ] **Step 3: Implement `ratings.go`, `companies.go` and `runs.go`.**
- [ ] **Step 4: Run and confirm everything passes.**
  `go test ./internal/store/ -v` → PASS.
- [ ] **Step 5: Commit**
  `git add internal/store && git commit -m "feat(store): add rating queue, stale marking, companies and source runs"`

---

### Task 6: Sources core: interfaces, HTTP client, test client

**Files:**
- Create: `internal/sources/source.go`, `internal/sources/client.go`, `internal/sources/client_test.go`, `internal/sources/sourcetest/sourcetest.go`

**Interfaces:**
- Produces:
```go
package sources
type Source interface {
    Name() string
    Fetch(ctx context.Context, since time.Time) ([]job.Posting, error) // since = last OK run; zero on first
}
type CompanySource interface {
    ATS() string
    FetchCompany(ctx context.Context, slug string) ([]job.Posting, error)
}
type Detailer interface { // optional on Source or CompanySource: fills Description (and may fix URL/PostedAt)
    Detail(ctx context.Context, p job.Posting) (job.Posting, error)
}
type FlexString string // JSON string or number → string
func (f *FlexString) UnmarshalJSON(b []byte) error
func DisplayName(source string) string // e.g. "remoteok"→"Remote OK", "weworkremotely"→"We Work Remotely"; unknown → source
var ErrRateLimited = errors.New("rate limited (HTTP 429)")
type HTTPError struct{ Status int; URL string } // Error(): "HTTP <status> from <url>"
type Client struct{ /* *http.Client, ua, maxBody */ }
func NewClient(userAgent string, timeout time.Duration, maxBody int64, rt http.RoundTripper) *Client // rt nil = default
func (c *Client) Get(ctx context.Context, url string) ([]byte, error)
func (c *Client) PostJSON(ctx context.Context, url string, body any) ([]byte, error)

package sourcetest
// Client returns a *sources.Client whose transport serves fixtures instead of the network.
// routes key: "host/path" or "host/path?rawquery" (exact query match preferred); value: file in testdata/ or inline body starting with { [ or <.
func Client(t *testing.T, routes map[string]string) (*sources.Client, *Recorder)
type Recorder struct{ /* mutex */ }
func (r *Recorder) Requests() []Request
type Request struct{ Method, URL, Body string }
```

- [ ] **Step 1: Write failing `client_test.go`** (with an `httptest.Server`)
  - A 429 response → `errors.Is(err, ErrRateLimited)`.
  - A 500 response → `errors.As` gives `*HTTPError{Status:500}`.
  - A 2 KB body with `maxBody=1024` → the error contains `exceeds`.
  - Requests carry the configured `User-Agent`.
  - `PostJSON` sends `Content-Type: application/json` and the marshaled body.
  - `FlexString` decodes both `"123"` and `123` to `"123"`.
  - `DisplayName("remoteok") == "Remote OK"`.

- [ ] **Step 2: Run and confirm failure.**
  `go test ./internal/sources/ -v` → FAIL.

- [ ] **Step 3: Implement**
  - `client.go` reads at most `maxBody+1` bytes and errors if more arrive.
  - `sourcetest` has an unmatched route fail the test with `t.Errorf("no fixture for %s", key)` and return a 404.
  - Fill in `DisplayName` for every board, feed and careers-page name from Task 1, plus `claude` → `Claude`.

- [ ] **Step 4: Run and confirm everything passes.**
  `go test ./internal/sources/... -v` → PASS.
- [ ] **Step 5: Commit**
  `git add internal/sources && git commit -m "feat(sources): add source interfaces, bounded HTTP client and fixture test client"`

---

### Task 7: Title filter

**Files:**
- Create: `internal/filter/title.go`, `internal/filter/title_test.go`

**Interfaces:**
- Produces: `func NewTitle(include, exclude []string) *Title` and `func (t *Title) Pass(title string) bool`

- [ ] **Step 1: Write failing table test**
  Use include `[engineer, go, golang, backend]` and exclude `[go-to-market, sales, frontend]`:

  | Title | Pass |
  |---|---|
  | `"Senior Go Engineer"` | true |
  | `"Go-to-Market Manager"` | **false** |
  | `"Golang Developer"` | true |
  | `"Django Developer"` | false |
  | `"Backend Engineer (Sales Platform)"` | false (exclude wins) |
  | `"Frontend Engineer"` | false |
  | `"ENGINEER"` | true |

  A filter with an empty include list passes `"Anything"` and fails `"Sales Lead"`.

- [ ] **Step 2: Run and confirm failure.**
  `go test ./internal/filter/ -v` → FAIL.

- [ ] **Step 3: Implement**
  Build one case-insensitive whole-term regexp per list: `(?i)(?:^|[^\p{L}\p{N}])(?:term1|term2…)(?:$|[^\p{L}\p{N}])`, with each term `regexp.QuoteMeta`-ed. Exclude wins over include.

- [ ] **Step 4: Run and confirm everything passes.**
  `go test ./internal/filter/ -v` → PASS.
- [ ] **Step 5: Commit**
  `git add internal/filter && git commit -m "feat(filter): add whole-word title keyword filter"`

---

### Task 8: Job boards A: Remote OK, Remotive, Jobicy, Himalayas

**Files:**
- Create in `internal/sources/boards/`: `registry.go`, `remoteok.go`, `remotive.go`, `jobicy.go`, `himalayas.go`, `boards_a_test.go`, and fixtures under `testdata/`

**Interfaces:**
- Consumes: `sources.Client`, `sources.FlexString`, `job.StripHTML`, `job.ParseTime`, `config.Board`
- Produces: `func New(name string, c *sources.Client, conf config.Board) (sources.Source, error)`. An unknown name gives `unknown board "<name>"`. `conf.URL == ""` uses the default URL. `Name()` returns the registry name.

**Test pattern (every adapter in Tasks 8–15):**
1. Hand-write a fixture with one or two items. Every mapped field gets a distinct value.
2. Route it with `sourcetest.Client`.
3. Assert the full `[]job.Posting` with `reflect.DeepEqual`.

`Description` is always `job.StripHTML(...)` of the mapped field(s), and `Source` is the adapter name. Worked example:

```go
func TestRemoteOKFetch(t *testing.T) {
    c, _ := sourcetest.Client(t, map[string]string{"remoteok.com/api": "remoteok.json"})
    src, _ := boards.New("remoteok", c, config.Board{Enabled: true})
    got, err := src.Fetch(context.Background(), time.Time{})
    // testdata/remoteok.json: [{"legal":"..."},{"id":"1130001","epoch":1793577613,"company":"Brightcart",
    //  "position":"Senior Go Engineer","location":"Europe","description":"<p>Build <b>Go</b> services</p>",
    //  "url":"https://remoteok.com/remote-jobs/1130001","apply_url":"https://boards.greenhouse.io/brightcart/jobs/42",
    //  "salary_min":90000,"salary_max":120000}]
    want := []job.Posting{{Source: "remoteok", SourceJobID: "1130001", URL: "https://remoteok.com/remote-jobs/1130001",
        ApplyURL: "https://boards.greenhouse.io/brightcart/jobs/42", Title: "Senior Go Engineer", Company: "Brightcart",
        Location: "Europe", Description: "Build Go services", PostedAt: time.Unix(1793577613, 0).UTC(),
        Salary: job.Salary{Min: 90000, Max: 120000, Currency: "USD", Period: "year"}}}
    // assert err == nil && reflect.DeepEqual(got, want)
}
```

**Mappings** (field ← JSON):

- **`remoteok`:** `GET https://remoteok.com/api`. Skip element 0 (the legal notice) and any element without `id`.
  - `SourceJobID` ← `id` (FlexString)
  - `URL` ← `url`, `ApplyURL` ← `apply_url`
  - `Title` ← `position`, `Company` ← `company`, `Location` ← `location`
  - `Description` ← `description`
  - `PostedAt` ← `epoch` (unix)
  - `Salary` ← `salary_min` / `salary_max` with `USD` / `year`, only when either is > 0
- **`remotive`:** `GET https://remotive.com/api/remote-jobs?category=software-dev` → `jobs[]`
  - `id`, `url`, `title`, `company_name`
  - `Location` ← `candidate_required_location`
  - `description`
  - `PostedAt` ← `publication_date` via `ParseTime` (no zone means UTC)
  - `Salary.Text` ← `salary` when non-empty
- **`jobicy`:** `GET https://jobicy.com/api/v2/remote-jobs?count=100&tag=golang` → `jobs[]`
  - `id` (FlexString), `url`, `jobTitle`, `companyName`
  - `Location` ← `jobGeo`
  - `jobDescription`
  - `pubDate`
  - `Salary` ← `annualSalaryMin` / `annualSalaryMax` / `salaryCurrency` with period `year`, when present and > 0
- **`himalayas`:** `GET https://himalayas.app/jobs/api?limit=100` → `jobs[]`
  - `SourceJobID` and `URL` ← `guid`, `ApplyURL` ← `applicationLink`
  - `title`, `companyName`
  - `Location` ← `locationRestrictions` joined with `", "`, or `"Worldwide"` when empty
  - `description`
  - `PostedAt` ← `pubDate` (unix)
  - `Salary` ← `minSalary` / `maxSalary` / `currency` / lowercased `salaryPeriod`, when min or max is > 0
  - **Paging:** fetch `…&cursor=<nextCursor>` while `nextCursor` is non-empty, the page's oldest `pubDate` is after `since`, and fewer than 10 pages have been fetched.

- [ ] **Step 1: Write failing tests**
  - `TestRemoteOKFetch`, `TestRemotiveFetch`, `TestJobicyFetch` and `TestHimalayasFetch`, with their fixtures.
  - `TestHimalayasPaging`:
    - Page 1 is all newer than `since` and has `nextCursor: "c2"`.
    - Page 2 (route key with `?limit=100&cursor=c2`) has an item older than `since` and `nextCursor: "c3"`.
    - Expect exactly 2 requests, with both pages' postings returned.
  - `TestNewUnknownBoard`: an unknown name gives an error.

- [ ] **Step 2: Run and confirm failure.**
  `go test ./internal/sources/boards/ -v` → FAIL.
- [ ] **Step 3: Implement the four adapters and `registry.go`.**
- [ ] **Step 4: Run and confirm everything passes.**
  `go test ./internal/sources/boards/ -v` → PASS.
- [ ] **Step 5: Commit**
  `git add internal/sources/boards && git commit -m "feat(sources): add Remote OK, Remotive, Jobicy and Himalayas adapters"`

---

### Task 9: Job boards B: Working Nomads, Arbeitnow, Landing.jobs, The Muse

**Files:**
- Create in `internal/sources/boards/`: `workingnomads.go`, `arbeitnow.go`, `landingjobs.go`, `themuse.go`, `boards_b_test.go`, and fixtures
- Modify: `registry.go` (register the four)

**Mappings:**
- **`workingnomads`:** `GET https://www.workingnomads.com/api/exposed_jobs/` → `[]`
  - `SourceJobID` and `URL` ← `url`
  - `title`, `company_name`, `location`, `description`
  - `PostedAt` ← `pub_date`
- **`arbeitnow`:** `GET https://www.arbeitnow.com/api/job-board-api` → `data[]`
  - `SourceJobID` ← `slug`, `URL` ← `url`
  - `title`, `company_name`
  - `Location` ← `location`, plus `" (remote)"` when `remote` is true
  - `description`
  - `PostedAt` ← `created_at` (unix)
  - **Paging:** follow `links.next` while the page's oldest item is after `since` and fewer than 5 pages have been fetched.
- **`landingjobs`:** `GET https://landing.jobs/api/v1/jobs?limit=100` → `[]`
  - `id` (FlexString), `url`, `title`
  - `Company` ← the URL path segment after `/at/`, title-cased on hyphens (`acme-corp` → `Acme Corp`), or `""` when absent
  - `Location` ← `locations[].city` joined with `", "`, plus `" (remote)"` when `remote` is true. `"Remote"` if there are no cities and `remote` is true.
  - `Description` ← `role_description`, `main_requirements` and `nice_to_have`, each stripped and joined with `"\n"`
  - `PostedAt` ← `published_at`
  - `Salary` ← `gross_salary_low` / `gross_salary_high` / `currency_code` with period `year`, when > 0
- **`themuse`:** `GET https://www.themuse.com/api/public/jobs?category=Software%20Engineering&page=1` → `results[]`
  - `id` (FlexString)
  - `URL` ← `refs.landing_page`
  - `Title` ← `name`, `Company` ← `company.name`
  - `Location` ← `locations[].name` joined with `", "`
  - `Description` ← `contents`
  - `PostedAt` ← `publication_date`

- [ ] **Step 1: Write failing tests**
  `TestWorkingNomadsFetch`, `TestArbeitnowFetch` (plus paging: two pages, stops at the item older than `since`), `TestLandingJobsFetch` and `TestTheMuseFetch`.
- [ ] **Step 2: Run and confirm failure.**
  `go test ./internal/sources/boards/ -run 'WorkingNomads|Arbeitnow|LandingJobs|TheMuse' -v` → FAIL.
- [ ] **Step 3: Implement the four adapters and register them.**
- [ ] **Step 4: Run and confirm everything passes.**
  `go test ./internal/sources/boards/ -v` → PASS.
- [ ] **Step 5: Commit**
  `git add internal/sources/boards && git commit -m "feat(sources): add Working Nomads, Arbeitnow, Landing.jobs and The Muse adapters"`

---

### Task 10: Generic RSS adapter

**Files:**
- Create: `internal/sources/boards/rss.go`, `internal/sources/boards/rss_test.go`, `testdata/feed.xml`
- Modify: `go.mod` (add `github.com/mmcdole/gofeed@v1.5.0`)

**Interfaces:**
- Produces: `func NewRSS(feed config.Feed, c *sources.Client) sources.Source`. `Name()` returns `feed.Name`. The feed is fetched through `c.Get` and parsed with `gofeed.NewParser().ParseString`.

**Mapping:**
- `SourceJobID` ← `item.GUID`, or `item.Link` if the GUID is empty
- `URL` ← `item.Link`
- `Description` ← `item.Content`, or `item.Description` if that's empty
- `PostedAt` ← `PublishedParsed`, or `UpdatedParsed`, in UTC
- Title and company depend on `title_format`:
  - `"company: title"`: split at the first `": "` into `Company` and `Title`. With no `": "`, the whole string is `Title`.
  - `"free_text"`: `Title` ← `item.Title` and `FreeText = true`.
  - `""`: `Title` ← `item.Title`.

- [ ] **Step 1: Write failing tests**
  - `TestRSSCompanyTitle`: the item titled `"Brightcart: Senior Go Engineer"` gives `Company "Brightcart"` and `Title "Senior Go Engineer"`. A title without a colon becomes the whole `Title`.
  - `TestRSSFreeText`: `FreeText == true` and `Title` is the raw item title.
  - `TestRSSBadXML`: an HTML error page gives an error.
- [ ] **Step 2: Run and confirm failure.**
  `go test ./internal/sources/boards/ -run RSS -v` → FAIL.
- [ ] **Step 3: Implement**
  Run `go get github.com/mmcdole/gofeed@v1.5.0`.
- [ ] **Step 4: Run and confirm everything passes.**
  `go test ./internal/sources/boards/ -v` → PASS.
- [ ] **Step 5: Commit**
  `git add internal/sources/boards go.mod go.sum && git commit -m "feat(sources): add generic RSS adapter"`

---

### Task 11: Hacker News "Who is hiring?"

**Files:**
- Create: `internal/sources/boards/hackernews.go`, `hackernews_test.go`, and fixtures
- Modify: `registry.go` (register `hackernews`)

**Behavior:**
1. **Find the thread:** `GET https://hn.algolia.com/api/v1/search_by_date?tags=story,author_whoishiring&hitsPerPage=10`. The first hit whose `title` starts with `"Ask HN: Who is hiring?"` gives `storyID = objectID`.
2. **Fetch comments:** `GET https://hn.algolia.com/api/v1/search?tags=comment,story_<id>&hitsPerPage=1000&page=<n>` for `n = 0 .. nbPages−1`.
3. **Keep** hits where `parent_id == story_id` and `comment_text` isn't empty.
4. **Map each kept hit:**
   - `SourceJobID` ← `objectID`
   - `URL` ← `https://news.ycombinator.com/item?id=<objectID>`
   - `Description` ← `StripHTML(comment_text)`
   - `Title` ← the first line of `Description`, truncated to 120 runes with no marker
   - `Company` and `Location` ← `""`
   - `PostedAt` ← `created_at_i`
   - `FreeText` ← true

   `since` is ignored, because dedupe handles repeat comments.

- [ ] **Step 1: Write failing tests**
  - `TestHackerNewsPicksHiringThread`: the story list has "Who wants to be hired?" first, then "Who is hiring? (November 2026)". The adapter uses the second.
  - `TestHackerNewsComments`: one top-level comment, one reply and one empty top-level comment → exactly one posting with the mapped fields.
  - `TestHackerNewsPaging`: `nbPages: 2` → two comment requests (`page=0`, `page=1`).
- [ ] **Step 2: Run and confirm failure.**
  `go test ./internal/sources/boards/ -run HackerNews -v` → FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run and confirm everything passes.**
  `go test ./internal/sources/boards/ -v` → PASS.
- [ ] **Step 5: Commit**
  `git add internal/sources/boards && git commit -m "feat(sources): add Hacker News Who is hiring adapter"`

---

### Task 12: No Fluff Jobs (list plus detail)

**Files:**
- Create: `internal/sources/boards/nofluff.go`, `nofluff_test.go`, and fixtures
- Modify: `registry.go` (register `nofluffjobs`)

**Behavior:** the adapter implements `sources.Source` and `sources.Detailer`.

- **List:** `POST https://nofluffjobs.com/api/search/posting?page=<n>&salaryCurrency=EUR&salaryPeriod=month&region=pl&language=en-GB` with body `{"criteriaSearch":{"requirement":["Go"],"category":["backend"]},"page":<n>}`.
  - Read `n = 1..` while `n ≤ totalPages` and `n ≤ 5`.
  - **Never** call the unfiltered `GET /api/posting`, which returns 135 MB.
- **Map `postings[]`:**
  - `SourceJobID` ← `id`
  - `URL` ← `https://nofluffjobs.com/job/<url>`
  - `Title` ← `title`, `Company` ← `name`
  - `Location` ← `"Remote (Poland)"` when `fullyRemote`, otherwise `location.places[].city` joined with `", "`
  - `PostedAt` ← `posted` (unix **milliseconds**)
  - `Salary` ← `{Min: salary.from, Max: salary.to, Currency: salary.currency}` with `Period` = lowercased `salary.period`, plus `" (<type>)"` when `salary.type` is set. Example: `"month (b2b)"`.
  - `Description` stays empty until `Detail` runs.
- **`Detail`:** `GET https://nofluffjobs.com/api/posting/<id>`. Set `Description` to `StripHTML(details.description)` + `"\n"` + `StripHTML(requirements.description)`.

- [ ] **Step 1: Write failing tests**
  - `TestNoFluffList`:
    - Assert the mapping.
    - The request is a POST whose body contains `"requirement":["Go"]`.
    - With `totalPages: 2`, there are two requests.
  - `TestNoFluffDetail`: the description is joined from both fields.
- [ ] **Step 2: Run and confirm failure.**
  `go test ./internal/sources/boards/ -run NoFluff -v` → FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run and confirm everything passes.**
  `go test ./internal/sources/boards/ -v` → PASS.
- [ ] **Step 5: Commit**
  `git add internal/sources/boards && git commit -m "feat(sources): add No Fluff Jobs adapter with filtered search and detail"`

---

### Task 13: Careers pages A: Greenhouse, Lever, Ashby

**Files:**
- Create in `internal/sources/ats/`: `registry.go`, `greenhouse.go`, `lever.go`, `ashby.go`, `ats_a_test.go`, and fixtures

**Interfaces:**
- Produces: `func New(name string, c *sources.Client, conf config.ATSConf) (sources.CompanySource, error)`. An unknown name gives `unknown ats "<name>"`.
- **Rule for every careers-page adapter:** `SourceJobID = slug + "/" + <native id>`. This keeps ids unique across companies, and lets `Detail` recover the slug.

**Mappings:**
- **`greenhouse`:** `GET https://boards-api.greenhouse.io/v1/boards/<slug>/jobs?content=true` → `jobs[]`
  - `id`, `URL` ← `absolute_url`, `title`
  - `Company` ← `company_name`, or the slug if empty
  - `Location` ← `location.name`
  - `Description` ← `content` (HTML-escaped; `StripHTML` handles it)
  - `PostedAt` ← `first_published`, or `updated_at` if empty
- **`lever`:** `GET https://api.lever.co/v0/postings/<slug>?mode=json`. A slug of the form `eu/<x>` uses `https://api.eu.lever.co/v0/postings/<x>?mode=json`. Response `[]`:
  - `id`
  - `URL` ← `hostedUrl`, `ApplyURL` ← `applyUrl`
  - `Title` ← `text`
  - `Company` ← the slug without `eu/`
  - `Location` ← `categories.location`, plus `" (remote)"` when `workplaceType == "remote"`
  - `Description` ← `descriptionPlain`, each `lists[].text` with stripped `lists[].content`, and `additionalPlain`, joined with `"\n"`
  - `PostedAt` ← `createdAt` (unix ms)
  - `Salary` ← `salaryRange.{min,max,currency,interval}` when present
- **`ashby`:** `GET https://api.ashbyhq.com/posting-api/job-board/<slug>?includeCompensation=true` → `jobs[]` where `isListed` is true
  - `id`
  - `URL` ← `jobUrl`, `ApplyURL` ← `applyUrl`
  - `title`
  - `Company` ← the slug
  - `Location` ← `location` and `secondaryLocations[].location` joined with `", "`, plus `" (remote)"` when `isRemote`
  - `Description` ← `descriptionPlain`
  - `PostedAt` ← `publishedAt`
  - `Salary.Text` ← `compensation.compensationTierSummary` when non-empty

- [ ] **Step 1: Write failing tests**
  - `TestGreenhouseFetch`: the fixture has an HTML-escaped `content`.
  - `TestLeverFetch` and `TestLeverEUSlug`: the request host is `api.eu.lever.co`.
  - `TestAshbyFetch`: an unlisted job is dropped.
  - `TestNewUnknownATS`.
- [ ] **Step 2: Run and confirm failure.**
  `go test ./internal/sources/ats/ -v` → FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run and confirm everything passes.**
  `go test ./internal/sources/ats/ -v` → PASS.
- [ ] **Step 5: Commit**
  `git add internal/sources/ats && git commit -m "feat(sources): add Greenhouse, Lever and Ashby company adapters"`

---

### Task 14: Careers pages B: Workable, SmartRecruiters, Recruitee

**Files:**
- Create in `internal/sources/ats/`: `workable.go`, `smartrecruiters.go`, `recruitee.go`, `ats_b_test.go`, and fixtures
- Modify: `registry.go`

**Mappings:**
- **`workable`:** `GET https://apply.workable.com/api/v1/widget/accounts/<slug>?details=true` → `jobs[]`
  - `SourceJobID` ← `slug/shortcode`, `URL` ← `url`, `title`
  - `Company` ← the top-level `name`
  - `Location` ← `city` and `country` joined with `", "`, plus `" (remote)"` when `telecommuting`
  - `Description` ← `description`
  - `PostedAt` ← `published_on`
  - If Task 21's live check shows `description` is absent, add `Detail` via `GET https://apply.workable.com/api/v2/accounts/<slug>/jobs/<shortcode>` → `description`.
- **`smartrecruiters`** (also a `Detailer`):
  - **List:** `GET https://api.smartrecruiters.com/v1/companies/<slug>/postings?limit=100&offset=<o>` → `content[]`. Page while `offset < totalFound`, up to 5 pages.
    - `SourceJobID` ← `slug/id`
    - `URL` ← `https://jobs.smartrecruiters.com/<slug>/<id>`
    - `Title` ← `name`, `Company` ← `company.name`
    - `Location` ← `location.city` and `location.country`, plus `" (remote)"` when `location.remote`
    - `PostedAt` ← `releasedDate`
  - **`Detail`:** `GET https://api.smartrecruiters.com/v1/companies/<slug>/postings/<id>`
    - `Description` ← `jobAd.sections.{jobDescription,qualifications,additionalInformation}.text`, each stripped and joined with `"\n"`
    - `URL` ← `postingUrl` when non-empty
- **`recruitee`:** `GET https://<slug>.recruitee.com/api/offers/` → `offers[]`
  - `SourceJobID` ← `slug/id`
  - `URL` ← `careers_url`, `ApplyURL` ← `careers_apply_url`
  - `title`, `company_name`
  - `Location` ← `location`, plus `" (remote)"` when `remote`
  - `Description` ← `description` and `requirements`, each stripped
  - `PostedAt` ← `published_at` (format `"2006-01-02 15:04:05 UTC"`)
  - `Salary` ← `salary.{min,max,currency,period}` when `min` or `max` > 0

- [ ] **Step 1: Write failing tests**
  `TestWorkableFetch`, `TestSmartRecruitersListPaging` (with `totalFound` 150 → 2 requests), `TestSmartRecruitersDetail` and `TestRecruiteeFetch`.
- [ ] **Step 2: Run and confirm failure.**
  `go test ./internal/sources/ats/ -run 'Workable|SmartRecruiters|Recruitee' -v` → FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run and confirm everything passes.**
  `go test ./internal/sources/ats/ -v` → PASS.
- [ ] **Step 5: Commit**
  `git add internal/sources/ats && git commit -m "feat(sources): add Workable, SmartRecruiters and Recruitee company adapters"`

---

### Task 15: Careers pages C: Personio, Breezy, Workday

**Files:**
- Create in `internal/sources/ats/`: `personio.go`, `breezy.go`, `workday.go`, `ats_c_test.go`, and fixtures
- Modify: `registry.go`

**Mappings:**
- **`personio`:** `GET https://<slug>.jobs.personio.de/xml`. Decode `<workzag-jobs><position>` with `encoding/xml`.
  - `SourceJobID` ← `slug/id`
  - `URL` ← `https://<slug>.jobs.personio.de/job/<id>`
  - `Title` ← `name`, `Company` ← the slug, `Location` ← `office`
  - `Description` ← for each `jobDescriptions/jobDescription`: `name` + `"\n"` + stripped `value`
  - `PostedAt` ← `createdAt`
- **`breezy`** (also a `Detailer`): `GET https://<slug>.breezy.hr/json` → `[]`
  - `SourceJobID` ← `slug/id`, `URL` ← `url`
  - `Title` ← `name`, `Company` ← `company.name`
  - `Location` ← `location.name`, plus `" (remote)"` when `location.is_remote`
  - `PostedAt` ← `published_date`
  - `Salary.Text` ← `salary` when it's a non-empty string
  - **`Detail`:** `GET <url>` (the HTML page) → `Description = StripHTML(page)`
- **`workday`** (also a `Detailer`): the slug is `<host>/<site>` and `tenant` is the host up to its first `.`.
  - **List:** `POST https://<host>/wday/cxs/<tenant>/<site>/jobs` with body `{"appliedFacets":{},"limit":20,"offset":<o>,"searchText":conf.SearchText}`. Page while `offset < total`, up to 5 pages. Map `jobPostings[]`:
    - `SourceJobID` ← `slug + externalPath`
    - `URL` ← `https://<host>/<site><externalPath>`
    - `title`
    - `Location` ← `locationsText`
    - `Company` ← `tenant`
  - **`Detail`:** `GET https://<host>/wday/cxs/<tenant>/<site><externalPath>`
    - `Description` ← `jobPostingInfo.jobDescription`
    - `PostedAt` ← `jobPostingInfo.startDate` (`2006-01-02`)
    - `URL` ← `jobPostingInfo.externalUrl`

- [ ] **Step 1: Write failing tests**
  - `TestPersonioFetch` and `TestBreezyFetchAndDetail`.
  - `TestWorkdayListPaging`: `total` 25 → 2 POSTs, and the second body has `"offset":20`.
  - `TestWorkdayDetail`.
  - `TestWorkdayBadSlug`: a slug without `/` gives an error.
- [ ] **Step 2: Run and confirm failure.**
  `go test ./internal/sources/ats/ -run 'Personio|Breezy|Workday' -v` → FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run and confirm everything passes.**
  `go test ./internal/sources/ats/ -v` → PASS.
- [ ] **Step 5: Commit**
  `git add internal/sources/ats && git commit -m "feat(sources): add Personio, Breezy and Workday company adapters"`

---

### Task 16: Company discovery

**Files:**
- Create: `internal/sources/ats/discover.go`, `internal/sources/ats/discover_test.go`

**Interfaces:**
- Produces: `type Ref struct{ ATS, Slug string }` and `func Discover(text string) []Ref`. Results are deduplicated and kept in order of first appearance. Slugs are lowercased, except SmartRecruiters slugs and Workday sites, which keep their case.

- [ ] **Step 1: Write failing table test `TestDiscover`**

  | Input | Expected `Ref` |
  |---|---|
  | `https://boards.greenhouse.io/brightcart/jobs/42` | `greenhouse/brightcart` |
  | `https://job-boards.eu.greenhouse.io/kestrel/jobs/7` | `greenhouse/kestrel` |
  | `https://boards.greenhouse.io/embed/job_app?for=parcelio&token=1` | `greenhouse/parcelio` |
  | `https://jobs.lever.co/ledgerline/abc` | `lever/ledgerline` |
  | `https://jobs.eu.lever.co/finch/abc` | `lever/eu/finch` |
  | `https://jobs.ashbyhq.com/northwind/1f2e` | `ashby/northwind` |
  | `https://apply.workable.com/stadtwerk/j/ABC123/` | `workable/stadtwerk` |
  | `https://apply.workable.com/j/ABC123` | none |
  | `https://jobs.smartrecruiters.com/BoschGroup/7440` | `smartrecruiters/BoschGroup` |
  | `https://bunq.recruitee.com/o/backend` | `recruitee/bunq` |
  | `https://app.recruitee.com/x` | none |
  | `https://acme.jobs.personio.de/job/1` and `https://acme.jobs.personio.com/job/1` | `personio/acme` |
  | `https://acme.breezy.hr/p/1` | `breezy/acme` |
  | `https://app.breezy.hr/x` | none |
  | `https://nvidia.wd5.myworkdayjobs.com/en-US/NVIDIAExternalCareerSite/job/x` | `workday/nvidia.wd5.myworkdayjobs.com/NVIDIAExternalCareerSite` |

  A text containing the same Greenhouse company twice gives one `Ref`.

- [ ] **Step 2: Run and confirm failure.**
  `go test ./internal/sources/ats/ -run TestDiscover -v` → FAIL.
- [ ] **Step 3: Implement** with one regexp per system.
  - Reserved subdomains are rejected: `www`, `app`, `api`.
  - Reserved Workable paths are rejected: `j`, `api`.
  - Workday sites skip an optional `xx-XX/` locale segment and reject `wday`.
- [ ] **Step 4: Run and confirm everything passes.**
  `go test ./internal/sources/ats/ -v` → PASS.
- [ ] **Step 5: Commit**
  `git add internal/sources/ats && git commit -m "feat(sources): discover careers-page companies from job links"`

---

### Task 17: Claude CLI backend

**Files:**
- Create: `internal/rating/claudecli/claudecli.go`, `claudecli_test.go`, `testdata/fake-claude.sh` (`chmod +x`)

**Interfaces:**
- Consumes: `config.LLM`, `config.Secrets`, `rating.*`
- Produces:
```go
package claudecli
type Backend struct{ Path, Model, WorkDir string; Timeout time.Duration; Env []string }
func New(cfg config.LLM, workDir string, sec config.Secrets) *Backend // Env gets CLAUDE_CODE_OAUTH_TOKEN=<tok> when set
func (b *Backend) Rate(ctx context.Context, in rating.Input) (rating.Result, error)
func (b *Backend) BuildProfile(ctx context.Context, resumePath string) (string, error)
```

**Exact arguments**
- **`Rate`** (prompt from `rating.UserPrompt(in)` on stdin):
  `-p --safe-mode --model <Model> --tools "" --no-session-persistence --disable-slash-commands --output-format json --json-schema <rating.ResultSchema()> --system-prompt <rating.SystemPrompt()>`
- **`BuildProfile`** (prompt from `rating.ProfilePrompt(absResume)` on stdin):
  `-p --safe-mode --model <Model> --tools Read --allowedTools Read --add-dir <dir of resume> --no-session-persistence --disable-slash-commands --output-format json --system-prompt <rating.ProfileSystemPrompt()>`

The child process runs with `Dir = WorkDir` (created with `MkdirAll`), `Env = os.Environ() + b.Env`, and a context timeout of `b.Timeout`.

**Output envelope** (verified 2026-11-06):

```json
{"type":"result","subtype":"success","is_error":false,"result":"<text>","structured_output":{...}}
```

**Error mapping:**

| Condition | Error |
|---|---|
| Non-zero exit | `ErrBackend`, with the stderr tail |
| Timeout | `ErrBackend` |
| stdout isn't a JSON envelope | `ErrBackend` |
| `is_error: true` | `ErrBackend` |
| `subtype != "success"` | `ErrBackend` |
| `structured_output` null or not decodable into `rating.Result` | `ErrBadOutput` |
| `BuildProfile` returns an empty `result` | `ErrBadOutput` |

All errors are wrapped with `%w`.

- [ ] **Step 1: Write the fake script and failing tests**

`testdata/fake-claude.sh`:

```sh
#!/bin/sh
printf '%s\n' "$@" > "$FAKE_ARGS"; pwd > "$FAKE_PWD"; printf '%s' "$CLAUDE_CODE_OAUTH_TOKEN" > "$FAKE_TOKEN"
cat > "$FAKE_STDIN"; [ -n "$FAKE_SLEEP" ] && sleep "$FAKE_SLEEP"; cat "$FAKE_OUT"; exit "${FAKE_EXIT:-0}"
```

Tests set `Backend.Path` to the script, and use `Backend.Env` for the `FAKE_*` variables.
- `TestRateArgsAndParse`:
  - The args file lines equal the exact `Rate` list, with `""` as an empty line.
  - stdin equals `UserPrompt(in)`, and pwd equals `WorkDir`.
  - The parsed `Result` equals the fixture's `structured_output`.
- `TestRateBackendErrors` (table): `FAKE_EXIT=1`, `is_error:true`, `subtype:"error_max_turns"`, a non-JSON stdout, and `FAKE_SLEEP=2` with `Timeout=100ms` → each `errors.Is(err, rating.ErrBackend)`.
- `TestRateBadOutput`: `structured_output: null` → `ErrBadOutput`.
- `TestBuildProfile`: the exact `BuildProfile` args (`--add-dir` is the resume's directory) and the returned text equals `result`. An empty `result` gives `ErrBadOutput`.
- `TestOAuthTokenEnv`: `New(..., Secrets{ClaudeOAuthToken:"tok"})` → the token file contains `tok`.

- [ ] **Step 2: Run and confirm failure.**
  `go test ./internal/rating/claudecli/ -v` → FAIL.
- [ ] **Step 3: Implement `claudecli.go`.**
- [ ] **Step 4: Run and confirm everything passes.**
  `go test ./internal/rating/claudecli/ -v` → PASS.
- [ ] **Step 5: Commit**
  `git add internal/rating/claudecli && git commit -m "feat(rating): add Claude CLI backend using safe-mode structured output"`

---

### Task 18: Scan orchestrator

**Files:**
- Create: `internal/scan/scan.go`, `internal/scan/schedule.go`, `internal/scan/lock.go`, `internal/scan/scan_test.go`, `internal/scan/schedule_test.go`

**Interfaces:**
- Consumes: `store.*`, `sources.Source`, `sources.CompanySource`, `sources.Detailer`, `filter.Title`, `rating.Rater`, `ats.Discover`, `config.Discovery`
- Produces:
```go
package scan
type Board struct{ Source sources.Source; Interval time.Duration }
type ATS struct{ Source sources.CompanySource; Interval time.Duration }
type Deps struct {
    Store *store.Store; Boards []Board; ATS map[string]ATS // only enabled ATS
    CompanySeeds map[string][]string; Discovery config.Discovery
    Filter *filter.Title; Rater rating.Rater; Profile string; Prefs rating.Prefs
    MaxPerRun, MaxPerDay int; Now func() time.Time; Log *slog.Logger
}
type Summary struct{ Fetched, New, Merged, Filtered, Rated, Skipped, RatingFailures int; RatingError string }
func Run(ctx context.Context, d Deps) (Summary, error)
const ClaudeSource = "claude" // source_runs row for the rating backend
var ErrLocked = errors.New("another scan is running")
func Lock(path string) (unlock func(), err error) // syscall.Flock LOCK_EX|LOCK_NB
func due(last time.Time, interval time.Duration, now time.Time) bool
func companyInterval(c store.Company, atsInterval time.Duration, d config.Discovery, now time.Time) time.Duration
```

**`Run` algorithm:**
1. `SyncConfigCompanies(CompanySeeds)`.
2. **Collect fetch jobs:**
   - Boards where `due(run.LastRunAt, Interval, now)`.
   - Non-ignored companies whose `ATS` is in `d.ATS` and that are `due(LastPolledAt, companyInterval(...), now)`.
3. **Fetch** with at most 4 goroutines. Results go through a channel to the single ingesting goroutine; SQLite writes are serialized.
4. **Per posting:**
   1. If `Known`, skip it.
   2. Set `passed = Filter.Pass(p.Title)`.
   3. If `passed` and the source implements `Detailer`, call `Detail`. On error, log it and keep the posting.
   4. `Ingest`.
   5. If `Inserted` and passed, run `ats.Discover(URL + "\n" + ApplyURL + "\n" + Description)`. For each `Ref` whose `ATS` is in `d.ATS`, and when `Discovery.Enabled`, call `AddDiscovered`.
5. **Record:**
   - Each board: `RecordSourceRun(name, now, count, err)`.
   - Each company: `RecordCompanyPoll(ats, slug, now, anyPassed, err)`.
6. **Rate:**
   - If `Profile == ""`, record `ClaudeSource` with the error `profile missing: run "jobparser profile"` and stop rating.
   - Otherwise set `budget = min(MaxPerRun, MaxPerDay − RatingCallsSince(now−24h))`, then load `RatingQueue(budget)`.
   - For each item:
     1. `RecordRatingCall`.
     2. `Rate(Input{Profile, Prefs, item.Posting})`.
     3. Handle the outcome:
        - `ErrBackend`: record `ClaudeSource` with the error, set `Summary.RatingError`, and **stop**. Don't record a failure for this job.
        - Any other error: `RecordRatingFailure`.
        - OK: `SaveRating` and count it as Rated or Skipped.
   - If at least one call ran and there was no backend error, record `ClaudeSource` OK.

**`companyInterval`:**
- A `config` company uses `atsInterval`.
- A `discovered` company uses `d.QuietInterval` when `max(LastRelevantAt, AddedAt)` is older than `QuietAfterDays`, and `d.Interval` otherwise.

- [ ] **Step 1: Write failing tests**
  Use fakes in the test file: `fakeSource` (name, postings, err, call count), `fakeCompanySource` (results per slug), a fake detailer, and `fakeRater` (result or error per title, call count). Use a real store in `t.TempDir()` and a fixed `Now`.
  - `TestRunIngestsFiltersAndRates`: postings "Senior Go Engineer" and "Sales Manager" → `New 2`, `Filtered 1`, `Rated 1`. `ListJobs` has one rated row.
  - `TestRunSourceFailureIsolated`: board A errors with `fmt.Errorf("decode: invalid character '<'")` and board B is fine. B's job is stored, A's run has `LastError`, and B's run is OK.
  - `TestRunRespectsIntervals`: a board last run 30 minutes ago with a `1h` interval isn't fetched (0 calls). At 61 minutes it is fetched.
  - `TestRunBudget`: `MaxPerRun 2`, `MaxPerDay 3`, with 2 calls already recorded in the last 24h, and 3 pending jobs → exactly 1 rated, 2 still pending.
  - `TestRunBackendErrorStops`: the rater returns `rating.ErrBackend` → 0 rated, every job pending with attempts 0, `RatingError` set, and the `claude` run's `LastError` set.
  - `TestRunBadOutputCountsAttempt`: `ErrBadOutput` → attempts 1, state pending, and the next job in the queue is still rated.
  - `TestRunDetailerOnlyForNewPassing`: the detailer is called once, for the new passing posting. It isn't called for a known or filtered one.
  - `TestRunDiscoversCompanies`:
    - A passing posting with `ApplyURL` `https://boards.greenhouse.io/brightcart/jobs/1` adds `greenhouse/brightcart` as discovered.
    - A filtered posting with a Lever link adds nothing.
    - A Ref for an ATS not in `d.ATS` adds nothing.
  - `TestRunPollsCompanies`:
    - A config company that's due is fetched, and a relevant posting sets `LastRelevantAt`.
    - A discovered company polled 2h ago isn't fetched.
    - An ignored company is never fetched.
  - `TestRunMissingProfile`: `Profile ""` → fetching still happens, 0 rated, and the `claude` run error contains `jobparser profile`.
  - `TestLock`: a second `Lock` on the same path gives `ErrLocked`. After `unlock`, `Lock` succeeds.
  - `schedule_test.go`:
    - `due(time.Time{}, time.Hour, now)` is true. `due(now−59m, time.Hour, now)` is false.
    - `companyInterval` for config → `atsInterval`; for discovered and fresh → `6h`; for discovered with last relevant 31 days ago → `24h`.

- [ ] **Step 2: Run and confirm failure.**
  `go test ./internal/scan/ -v` → FAIL.
- [ ] **Step 3: Implement `schedule.go`, `lock.go` and `scan.go`.**
- [ ] **Step 4: Run and confirm everything passes.**
  `go test ./internal/scan/ -race -v` → PASS.
- [ ] **Step 5: Commit**
  `git add internal/scan && git commit -m "feat(scan): orchestrate fetch, merge, filter, discovery and budgeted rating"`

---

### Task 19: CLI commands and wiring

**Files:**
- Create: `internal/cli/cli.go`, `internal/cli/wire.go`, `internal/cli/cli_test.go`
- Modify: `main.go`

**Interfaces:**
- Consumes: everything above. The `serve` command is added in Task 20.
- Produces:
  - `func Run(ctx context.Context, args []string, stdout, stderr io.Writer) error`
  - `func buildDeps(cfg *config.Config, sec config.Secrets, st *store.Store, profile string) (scan.Deps, error)`, in `wire.go`

**Usage:** `jobparser [--config path] <scan|profile|rerate [--all]|companies list|companies remove <ats> <slug>|companies ignore <ats> <slug>>`. Task 20 adds `serve`. The default `--config` is `config/config.yaml`.

**Commands:**
- **`scan`:**
  1. Load the config and secrets, then `MkdirAll(DataDir)`.
  2. `Lock(DataDir/scan.lock)`. On `ErrLocked`, log at info and return nil.
  3. `store.Open(DataDir/jobparser.db)`.
  4. Read the profile file. A missing file means `""`.
  5. `buildDeps(...)`, then `scan.Run`, then log the `Summary` with slog.
- **`profile`:**
  1. Call `claudecli.New(cfg.LLM, DataDir/claude-work, sec).BuildProfile(cfg.Person.Resume)`.
  2. Write the result to `cfg.Person.Profile` with mode `0600`, creating parent directories.
  3. Print `Profile written to <path>. Review and edit it, then run "jobparser rerate" if you change it later.`
- **`rerate [--all]`:** `MarkStale(now − RerateWindowDays days, all)`, then print `Marked <n> jobs for re-rating. They'll be rated over the next scans.`
- **`companies list`:** one line per company, tab-separated: `ats`, `slug`, `origin`, `ignored` (yes/no), last polled (RFC3339 or `-`), and last error.
- **`companies remove` and `companies ignore`:** call `RemoveCompany` / `IgnoreCompany`, then print `Removed <ats>/<slug>` or `Ignored <ats>/<slug>`.

**`wire.go`:**
- `buildBoards(cfg, client) ([]scan.Board, error)`: enabled boards via `boards.New`, plus enabled RSS feeds via `boards.NewRSS`.
- `buildATS(cfg, client) (map[string]scan.ATS, error)`: enabled systems only.
- `newClient(cfg)` uses `HTTP.UserAgent`, `HTTP.Timeout` and `MaxBodyMB<<20`.
- `Prefs` come from `cfg.Person`.

**`main.go`:** uses `signal.NotifyContext` (SIGINT, SIGTERM) and `cli.Run(ctx, os.Args[1:], os.Stdout, os.Stderr)`. On error it logs with `slog.Error` and calls `os.Exit(1)`.

- [ ] **Step 1: Write failing tests**
  Use a temp config in `t.TempDir()` with `data_dir: data` and every source disabled.
  - `TestUsage`: no args → the error contains `usage`.
  - `TestRerate`: seed the DB through the store with one rated job → output `Marked 1 jobs for re-rating`.
  - `TestCompaniesIgnoreAndList`: `ignore greenhouse acme`, then `list` → a line `greenhouse\tacme\tdiscovered\tyes`.
  - `TestScanLockedReturnsNil`: hold `Lock(data/scan.lock)` in the test, then `Run(scan)` → nil.
  - `TestBuildBoardsHonorsEnabled`: the default config with `themuse` disabled → names include `remoteok` and `weworkremotely` and exclude `themuse`.
  - `TestProfileWritesFile`: `llm.claude_path` points to Task 17's fake script with a `result` of `## Most recent job…` → the file exists with mode `0600` and that content.
- [ ] **Step 2: Run and confirm failure.**
  `go test ./internal/cli/ -v` → FAIL.
- [ ] **Step 3: Implement `cli.go`, `wire.go` and `main.go`.**
- [ ] **Step 4: Run and confirm everything passes.**
  `go test ./... && go vet ./...` → PASS.
- [ ] **Step 5: Commit**
  `git add internal/cli main.go && git commit -m "feat(cli): add scan, profile, rerate and companies commands"`

---

### Task 20: Web page

**Files:**
- Create: `internal/web/server.go`, `internal/web/view.go`, `internal/web/templates/list.html`, `internal/web/static/app.css`, `internal/web/static/app.js`, `internal/web/web_test.go`
- Modify: `internal/cli/cli.go` (add the `serve` command)

**Interfaces:**
- Consumes: `store.ListJobs`, `CountSkipped`, `CompanyNames`, `MarkViewed`, `MarkApplied`, `SourceRuns`, `ListCompanies`, `NewSince`; `rating.Overall`, `rating.C1Note`; `sources.DisplayName`; `job.Salary.Display`
- Produces: `func New(st *store.Store, cfg *config.Config, now func() time.Time) *Server` and `func (s *Server) Handler() http.Handler`

**Routes** (Go 1.22+ `ServeMux` patterns, templates and static files embedded):
- **`GET /`:** the table.
  - Query params: `q`, `company`, `posted_from` and `posted_to` (`YYYY-MM-DD`, local time), `status` (repeatable: `new`, `viewed`, `applied`; default `new`+`viewed`), `min_score`, `skipped=1`, `sort=score|posted` (default `score`).
- **`GET /jobs/{id}/open`:** `MarkViewed`, then a 302 to the job URL. The Open button links here with `target="_blank"`.
- **`POST /jobs/{id}/applied`:**
  - Form fields `amount` (optional number) and `currency` (optional).
  - Calls `MarkApplied`, then a 303 to the `Referer` if it's same-origin, otherwise `/`.
  - Returns 403 when the `Sec-Fetch-Site` header is present and isn't `same-origin`.
- **`GET /static/...`:** embedded files.

**View rules (`view.go`):**
- **Score:** `rating.Overall(parts, cfg.Rating.Weights, cfg.Rating.EnglishC1Penalty)`, computed on each request, so weight changes apply instantly.
- **Score label:**
  - rated: the number, with class `s-hi` for ≥80, `s-mid` for 60–79, `s-lo` below 60
  - pending: `Pending`
  - failed: `Failed`
  - skipped: `—`
- **Sort `score`:** rated jobs by score (descending), then pending and failed, then skipped. Ties break by posted date, newest first. Sort `posted` uses posted date only, newest first.
- **`min_score`:** applies to rated jobs only. Pending and failed jobs always show.
- **Columns** (mockup A): Score, Job (bold with a dot when `new`), Company, Location, Salary (`Salary.Display()`, original currency), Posted, Found on (`DisplayName` links), Status, and Actions (Open ↗, Applied).
  - Posted shows `today`, `1d ago` or `Nd ago`. When the date is unknown it shows `<em>seen Nd ago</em>`.
  - An applied row shows `Asked: 6,000 EUR` when an amount was given.
- **Detail row** (toggled by `app.js` on a row click):
  - `Tech <n> · Experience <n> · Domain <n>`, each with its reason
  - notes, plus `rating.C1Note(penalty)` when `EnglishC1`
  - skip reasons for skipped jobs
- **Applied form:** clicking Applied reveals an inline form (`app.js`) with an amount input, a currency input defaulting to `EUR`, and Save.
- **Filter bar:**
  - search
  - posted from/to
  - company `<select>` from `CompanyNames`
  - status checkboxes
  - min score
  - a `Show skipped (<CountSkipped>)` toggle
  - sort
- **Footer:**
  - `Last scan HH:MM`: the latest `LastRunAt` across source runs.
  - `next ~HH:00`: the next top of the hour.
  - `<NewSince(local midnight)> new today`.
  - `Sources: <n> OK`.
  - One `failing: <DisplayName> (<LastError>, <age> ago)` entry for each run whose `LastErrorAt` is after `LastOKAt`. The `claude` run displays as `Claude`.
  - `<k> companies failing` when any company has a `LastError`.

- [ ] **Step 1: Write failing `web_test.go`** (real store in a temp dir plus `httptest`)
  - `TestDefaultHidesApplied`: new, viewed and applied rows → the body has the first two titles and not the third.
  - `TestSortScoreThenPending`: rated 92, rated 61 and pending → their title positions in the body are in that order.
  - `TestMinScoreKeepsPending`: `min_score=70` → the 61 row is hidden, while the 92 and pending rows show.
  - `TestShowSkipped`: hidden by default, and the body contains `Show skipped (1)`. With `skipped=1`, the row shows with its reason text `requires German`.
  - `TestOpenMarksViewed`: `GET /jobs/1/open` → 302 with `Location` = the job URL, and the status is `viewed`.
  - `TestAppliedWithSalary`:
    - `POST` with `amount=6000&currency=EUR` → 303, and the list (`status=applied`) contains `Asked: 6,000 EUR`.
    - An empty amount still applies but shows no `Asked:`.
  - `TestAppliedRejectsCrossSite`: `Sec-Fetch-Site: cross-site` → 403.
  - `TestSalaryOriginalCurrency`: `{4200,5040,"EUR","month"}` renders `4,200–5,040 EUR / month`.
  - `TestScoreUsesCurrentWeights`: parts 90 / 50 / 50 with weights `{1,0,0}` → `>90<` appears in the score cell.
  - `TestFooterFailing`: a `himalayas` run with the error `HTTP 500 from …` after its last OK, and a failing `claude` run → the footer contains `Himalayas`, `HTTP 500` and `Claude`.
- [ ] **Step 2: Run and confirm failure.**
  `go test ./internal/web/ -v` → FAIL.
- [ ] **Step 3: Implement**
  - Implement `server.go`, `view.go`, the template and the static files. The CSS and markup follow mockup A: same filter chips, table, score badges and footer.
  - Add `serve` to `cli.go`:
    1. `MkdirAll(DataDir)` and `store.Open(DataDir/jobparser.db)`.
    2. Run `http.Server{Addr: cfg.Server.Addr, Handler: web.New(st, cfg, time.Now).Handler()}`, with `Shutdown` on context cancel.
    3. Add `serve` to the usage string.
- [ ] **Step 4: Run and confirm everything passes.**
  `go test ./... && go vet ./...` → PASS.
- [ ] **Step 5: Check the page by hand**
  1. `go build -o bin/jobparser . && bin/jobparser --config config/config.example.yaml serve`
  2. Open `http://127.0.0.1:8742`.
  3. The empty table renders with the filter bar and footer, and there are no console errors.
- [ ] **Step 6: Commit**
  `git add internal/web internal/cli && git commit -m "feat(web): add job table with filters, open/applied actions and source footer"`

---

### Task 21: Scheduling, live verification and first real run

**Files:**
- Create: `deploy/launchd/com.jobparser.scan.plist.tmpl`, `deploy/launchd/com.jobparser.serve.plist.tmpl`, `deploy/cron.example`, `scripts/install-launchd.sh`, `internal/cli/live_test.go` (`//go:build live`)
- Modify: `config/config.example.yaml` (seed companies), and any adapter whose live check fails

**Templates:** placeholders `__BIN__`, `__CONFIG__`, `__DATA__`, `__PATH__`.
- **scan:**
  - `Label com.jobparser.scan`
  - `ProgramArguments [__BIN__, --config, __CONFIG__, scan]`
  - `StartCalendarInterval {Minute: 0}`
  - `StandardOutPath` and `StandardErrorPath` `__DATA__/logs/scan.log`
  - `EnvironmentVariables {PATH: __PATH__}`
- **serve:** the same, but with `serve`, `RunAtLoad true`, `KeepAlive true` and logs at `__DATA__/logs/serve.log`.

**`install-launchd.sh [config] [datadir]`:**
1. Run with `set -euo pipefail`.
2. Build to `bin/jobparser`.
3. Default the config to `$ROOT/config/config.yaml` and the data dir to `$ROOT/data`.
4. `mkdir -p "$DATA/logs"`.
5. Set `PATH` to `"$(dirname "$(command -v claude)"):/usr/local/bin:/usr/bin:/bin"`.
6. Render both templates with `sed` into `~/Library/LaunchAgents/`.
7. For each one: `launchctl bootout "gui/$(id -u)/<label>" 2>/dev/null || true`, then `launchctl bootstrap "gui/$(id -u)" <plist>`.

**`cron.example` (Linux):**
- `0 * * * * /path/to/bin/jobparser --config /path/to/config/config.yaml scan >> /path/to/data/logs/scan.log 2>&1`
- A comment: run `claude setup-token` and put the token in `config/secrets.yaml` as `claude_oauth_token`.

**`live_test.go`:** `TestLiveSources` loads `config/config.example.yaml` and builds the real wiring.
- For each enabled board, `Fetch(ctx, time.Time{})` must return no error and at least one posting with a non-empty `URL`. Log the count.
- For each seed company, `FetchCompany` must return no error. A company with 0 jobs is OK.
- For each source implementing `Detailer`, call `Detail` on its first posting. It must return a non-empty `Description`.

- [ ] **Step 1: Write the templates, `cron.example` and the install script.**
- [ ] **Step 2: Run the live checks**
  `go test -tags live ./internal/cli/ -run TestLiveSources -v -timeout 10m`
  - Fix any adapter whose live shape differs from its fixture. Update the fixture to the real field names and keep the offline test green.
  - Specifically confirm Workable `?details=true` returns `description` (Task 14 fallback), and the Landing.jobs company-from-URL rule (Task 9).
- [ ] **Step 3: Choose the starter companies**
  1. Add candidate seeds to `config.example.yaml`:
     - greenhouse: `gitlab, grafanalabs, cockroachlabs, cloudflare, elastic, mongodb, datadog, n26`
     - ashby: `ramp, linear, posthog, supabase`
     - lever: `spotify`
     - smartrecruiters: `BoschGroup`
     - recruitee: `bunq`
     - workday: `nvidia.wd5.myworkdayjobs.com/NVIDIAExternalCareerSite`
  2. Re-run the live test, and remove any seed that returns 404.
  3. `go test ./...` → PASS.
- [ ] **Step 4: First real run (uses the user's subscription: one profile call and up to 30 ratings)**
  1. `cp config/config.example.yaml config/config.yaml` (only if it doesn't exist yet).
  2. `go build -o bin/jobparser . && bin/jobparser profile`. Expected: `data/profile.md` exists, `## Most recent job` names Auchan with a retail domain, and `## Languages` lists English B2 and Russian native.
  3. `bin/jobparser scan`. Expected: the log summary shows `Fetched > 0` and `Rated` between 1 and 30, with no `RatingError`.
  4. `bin/jobparser serve`. Open the page and check:
     - rated rows have scores
     - Open marks a row viewed
     - Applied with an amount shows `Asked:`
     - the footer lists any failing sources
- [ ] **Step 5: Install launchd and verify a real scheduled call**
  1. `scripts/install-launchd.sh`
  2. `launchctl kickstart -k "gui/$(id -u)/com.jobparser.scan"`
  3. Wait about a minute, then `tail -50 data/logs/scan.log`. Expected: a scan summary with no `RatingError`. This proves launchd can use the Keychain login.
  4. `curl -s http://127.0.0.1:8742/ | grep -c '<tr'` → greater than 0. The serve agent is up.
- [ ] **Step 6: Commit**
  `git add deploy scripts internal/cli/live_test.go config/config.example.yaml internal/sources && git commit -m "feat(workflow): add launchd/cron scheduling and live source checks"`
