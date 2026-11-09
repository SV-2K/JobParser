// Package web serves the local job table.
package web

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"html/template"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"JobParser/internal/config"
	"JobParser/internal/store"
)

//go:embed templates/*.html
var templateFS embed.FS

//go:embed static
var staticFS embed.FS

// Server renders the job table and handles the Open, Applied, Hide and Unhide actions.
type Server struct {
	st   *store.Store
	cfg  *config.Config
	now  func() time.Time
	tmpl *template.Template
}

// New builds a Server. now is injectable for tests.
func New(st *store.Store, cfg *config.Config, now func() time.Time) *Server {
	funcs := template.FuncMap{"has": contains}
	return &Server{
		st: st, cfg: cfg, now: now,
		tmpl: template.Must(template.New("list.html").Funcs(funcs).ParseFS(templateFS, "templates/list.html")),
	}
}

// Handler returns the routed http.Handler, which serves loopback hosts only.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.handleList)
	mux.HandleFunc("GET /jobs/{id}/open", s.handleOpen)
	mux.HandleFunc("POST /jobs/{id}/applied", s.handleApplied)
	mux.HandleFunc("POST /jobs/{id}/hide", func(w http.ResponseWriter, r *http.Request) { s.setHidden(w, r, true) })
	mux.HandleFunc("POST /jobs/{id}/unhide", func(w http.ResponseWriter, r *http.Request) { s.setHidden(w, r, false) })
	sub, err := fs.Sub(staticFS, "static")
	if err != nil {
		panic(err)
	}
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServerFS(sub)))
	return loopbackOnly(mux)
}

// loopbackOnly refuses requests whose Host is not a loopback name. Binding to
// loopback alone does not stop a DNS-rebinding page: the browser sends the
// attacker's host name, and its requests count as same-origin.
func loopbackOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isLoopbackHost(r.Host) {
			http.Error(w, "forbidden host", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// isLoopbackHost reports whether a Host header, with or without a port, names
// 127.0.0.1, localhost or ::1 (case-insensitive).
func isLoopbackHost(hostport string) bool {
	host := hostport
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		host = h
	}
	host = strings.TrimSuffix(strings.TrimPrefix(host, "["), "]")
	switch strings.ToLower(host) {
	case "127.0.0.1", "localhost", "::1":
		return true
	}
	return false
}

func (s *Server) handleList(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	now := s.now()
	q := parseQuery(r)
	f := q.filter()

	jobs, err := s.st.ListJobs(ctx, f)
	if err != nil {
		s.fail(w, "list jobs", err)
		return
	}
	skipped, err := s.st.CountSkipped(ctx, f)
	if err != nil {
		s.fail(w, "count skipped", err)
		return
	}
	names, err := s.st.CompanyNames(ctx)
	if err != nil {
		s.fail(w, "company names", err)
		return
	}
	runs, err := s.st.SourceRuns(ctx)
	if err != nil {
		s.fail(w, "source runs", err)
		return
	}
	companies, err := s.st.ListCompanies(ctx)
	if err != nil {
		s.fail(w, "list companies", err)
		return
	}
	newToday, err := s.st.NewSince(ctx, dayStart(now))
	if err != nil {
		s.fail(w, "new since", err)
		return
	}
	data := pageData{
		Q: q, Columns: q.columns(), Rows: buildRows(jobs, q, s.cfg, now), Companies: names, SkippedCount: skipped,
		Footer: buildFooter(runs, companies, newToday, now),
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := s.tmpl.Execute(w, data); err != nil {
		slog.Error("web: render list", "err", err)
	}
}

func (s *Server) handleOpen(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	target, err := s.st.MarkViewed(r.Context(), id)
	if errors.Is(err, sql.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.fail(w, "mark viewed", err)
		return
	}
	if u, perr := url.Parse(target); perr != nil || (u.Scheme != "http" && u.Scheme != "https") {
		http.Error(w, "job has no web link", http.StatusBadGateway)
		return
	}
	http.Redirect(w, r, target, http.StatusFound)
}

// refuseCrossSite answers 403 and returns true when the browser marks the
// request as sent from another site.
func refuseCrossSite(w http.ResponseWriter, r *http.Request) bool {
	if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" {
		http.Error(w, "cross-site request refused", http.StatusForbidden)
		return true
	}
	return false
}

func (s *Server) handleApplied(w http.ResponseWriter, r *http.Request) {
	if refuseCrossSite(w, r) {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	var amount float64
	if raw := strings.NewReplacer(",", "", " ", "").Replace(r.PostForm.Get("amount")); raw != "" {
		amount, err = strconv.ParseFloat(raw, 64)
		if err != nil || amount < 0 || amount > 1e9 {
			http.Error(w, "invalid amount", http.StatusBadRequest)
			return
		}
	}
	currency := ""
	if amount > 0 {
		currency = strings.ToUpper(strings.TrimSpace(r.PostForm.Get("currency")))
		if currency == "" {
			currency = "EUR"
		}
		if len(currency) > 8 {
			currency = currency[:8]
		}
	}
	if err := s.st.MarkApplied(r.Context(), id, amount, currency); err != nil {
		s.fail(w, "mark applied", err)
		return
	}
	http.Redirect(w, r, sameOriginPath(r.Referer(), r.Host), http.StatusSeeOther)
}

// setHidden hides or unhides a job, then returns to the page the button was on.
func (s *Server) setHidden(w http.ResponseWriter, r *http.Request, hide bool) {
	if refuseCrossSite(w, r) {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if hide {
		err = s.st.Hide(r.Context(), id, s.now())
	} else {
		err = s.st.Unhide(r.Context(), id)
	}
	if errors.Is(err, sql.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.fail(w, "hide or unhide", err)
		return
	}
	http.Redirect(w, r, sameOriginPath(r.Referer(), r.Host), http.StatusSeeOther)
}

func (s *Server) fail(w http.ResponseWriter, what string, err error) {
	if errors.Is(err, context.Canceled) {
		return
	}
	slog.Error("web: "+what, "err", err)
	http.Error(w, "internal error", http.StatusInternalServerError)
}
