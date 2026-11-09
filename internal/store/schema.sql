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
CREATE TABLE IF NOT EXISTS hidden_jobs (
  job_id INTEGER PRIMARY KEY REFERENCES jobs(id) ON DELETE CASCADE, hidden_at INTEGER NOT NULL
);
