// Package sourcetest provides a fixture-serving sources.Client for adapter tests.
package sourcetest

import (
	"bytes"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"JobParser/internal/sources"
)

// Request is one recorded outgoing request.
type Request struct{ Method, URL, Body string }

// Recorder records every request made through the test client.
type Recorder struct {
	mu   sync.Mutex
	reqs []Request
}

// Requests returns a copy of the recorded requests in order.
func (r *Recorder) Requests() []Request {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]Request(nil), r.reqs...)
}

func (r *Recorder) add(q Request) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.reqs = append(r.reqs, q)
}

type transport struct {
	t      *testing.T
	routes map[string]string
	rec    *Recorder
}

// Client returns a *sources.Client whose transport serves fixtures instead of
// the network. Route keys are "host/path" or "host/path?rawquery" (an exact
// query match is preferred). A value starting with {, [ or < is an inline
// body; otherwise it is a file name under testdata/.
func Client(t *testing.T, routes map[string]string) (*sources.Client, *Recorder) {
	t.Helper()
	rec := &Recorder{}
	tr := &transport{t: t, routes: routes, rec: rec}
	return sources.NewClient("jobparser-test", 10*time.Second, 10<<20, tr), rec
}

func (tr *transport) RoundTrip(req *http.Request) (*http.Response, error) {
	var body string
	if req.Body != nil {
		b, err := io.ReadAll(req.Body)
		req.Body.Close()
		if err != nil {
			return nil, err
		}
		body = string(b)
	}
	tr.rec.add(Request{Method: req.Method, URL: req.URL.String(), Body: body})

	pathKey := req.URL.Host + req.URL.Path
	key := pathKey
	val, ok := "", false
	if req.URL.RawQuery != "" {
		key = pathKey + "?" + req.URL.RawQuery
		val, ok = tr.routes[key]
	}
	if !ok {
		val, ok = tr.routes[pathKey]
	}
	if !ok {
		tr.t.Errorf("no fixture for %s", key)
		return respond(req, http.StatusNotFound, "not found"), nil
	}
	if v := strings.TrimSpace(val); strings.HasPrefix(v, "{") || strings.HasPrefix(v, "[") || strings.HasPrefix(v, "<") {
		return respond(req, http.StatusOK, val), nil
	}
	data, err := os.ReadFile(filepath.Join("testdata", val))
	if err != nil {
		tr.t.Errorf("fixture %s for %s: %v", val, key, err)
		return respond(req, http.StatusInternalServerError, "fixture error"), nil
	}
	return respond(req, http.StatusOK, string(data)), nil
}

func respond(req *http.Request, status int, body string) *http.Response {
	return &http.Response{
		StatusCode:    status,
		Status:        http.StatusText(status),
		Proto:         "HTTP/1.1",
		ProtoMajor:    1,
		ProtoMinor:    1,
		Header:        make(http.Header),
		Body:          io.NopCloser(bytes.NewReader([]byte(body))),
		ContentLength: int64(len(body)),
		Request:       req,
	}
}
