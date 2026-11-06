# Pending job sources

Sources that need something from you before an adapter can be built.
Last checked: 2026-11-06.

## 1. Greenhouse cross-company search (needs your login)

- Page: https://my.greenhouse.io/jobs/search?query=golang
- One keyword search returns jobs from every company that uses Greenhouse,
  so no company list is needed for Greenhouse.
- Without a login it redirects to `https://my.greenhouse.io/users/sign_in`.
  It's a feature of the candidate account (MyGreenhouse), not a public API.

**What's needed to continue:** find the request that returns the results.

1. Open the search page in Chrome while logged in.
2. DevTools (Cmd+Option+I) → Network → Fetch/XHR.
3. Run the search again.
4. Click the request whose Response tab shows the job list.
5. Share its URL and the first lines of the response (not cookies or headers).

**Caveats:**

- The tool would need your session cookie, stored in a local, gitignored file.
  The session cookie Greenhouse set expires after 14 days, so expect to refresh it
  about every two weeks.
- It's your real candidate account (where your applications live), so
  automated use could get it flagged.

Fallback without a login: the public per-company Greenhouse API
(`https://boards-api.greenhouse.io/v1/boards/{company}/jobs`) works, but it
needs a list of companies to watch.

## 2. Sources that need a free API key

Sign up, then put the keys in the tool's local secrets file (never commit them).

| Source | Sign up | What you get | Notes |
|---|---|---|---|
| Adzuna | https://developer.adzuna.com/ | `app_id` + `app_key` | Covers many European countries (DE, NL, FR, PL, UK, ...). |
| Findwork.dev | https://findwork.dev/developers/ | API token | Developer-only jobs. Needs an account login first. |
| Jooble | https://jooble.org/api/about | API key (request form) | The page blocks scripts. Open it in a browser. |
| Reed | https://www.reed.co.uk/developers/jobseeker | API key | UK only. |
| SerpAPI (Google Jobs) | https://serpapi.com/google-jobs-api | API key | Small free monthly quota. Includes LinkedIn and Indeed postings indirectly. Probably too few calls for hourly runs. |

Check each provider's free-tier limits when you sign up. The scan schedule
for each source should stay within them.
