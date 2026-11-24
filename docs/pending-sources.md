# Pending job sources

Sources that need something from you before an adapter can be built.
Last checked: 2026-11-15.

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

Keys go in `config/secrets.yaml` (gitignored, never commit it).

Connected (2026-11-15):

- **Jooble** (`jooble_api_key`): board `jooble`, every 6h, up to 3 pages of
  100. The key's limit isn't published and the API doesn't report it.
  The key works on jooble.org (the US site) only; rs./de./pl.jooble.org
  answer 403. Its "remote" search returned US jobs, so since 2026-11-18 the
  search location is "Europe" (about 150 Go jobs in European countries).
- **SerpAPI / Google Jobs** (`serpapi_api_key`): board `serpapi`, every 8h
  (the minimum the config allows), two searches a run. The free plan is 250
  searches a month, so that uses about 180.

Still pending:

| Source | Sign up | What you get | Free limit | Notes |
|---|---|---|---|---|
| Findwork.dev | https://findwork.dev/developers/ | API token (`findwork_token`) | Not published; third-party sites say ~500/month; 10 requests/minute | Developer-only jobs. The token pasted on 2026-11-15 was the Jooble key, and Findwork rejected it. |

Rejected: **Adzuna**. The free tier is 25 API calls in total, then paid
(confirmed 2026-11-15).

Rejected: **Reed**. Mostly UK jobs, and about 90% require office or hybrid
work.
