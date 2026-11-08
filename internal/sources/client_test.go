package sources

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func newTestClient(maxBody int64) *Client {
	return NewClient("jobparser-test/1.0", 5*time.Second, maxBody, nil)
}

func TestGetRateLimited(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer srv.Close()
	_, err := newTestClient(1024).Get(context.Background(), srv.URL)
	if !errors.Is(err, ErrRateLimited) {
		t.Fatalf("want ErrRateLimited, got %v", err)
	}
	if !strings.Contains(err.Error(), srv.URL) {
		t.Errorf("error should include URL: %v", err)
	}
}

func TestGetHTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()
	_, err := newTestClient(1024).Get(context.Background(), srv.URL)
	var he *HTTPError
	if !errors.As(err, &he) || he.Status != 500 {
		t.Fatalf("want HTTPError 500, got %v", err)
	}
	if he.Error() != "HTTP 500 from "+srv.URL {
		t.Errorf("Error() = %q", he.Error())
	}
}

func TestGetBodyTooLarge(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(strings.Repeat("x", 2048)))
	}))
	defer srv.Close()
	_, err := newTestClient(1024).Get(context.Background(), srv.URL)
	if err == nil || !strings.Contains(err.Error(), "exceeds") {
		t.Fatalf("want exceeds error, got %v", err)
	}
}

func TestGetBodyAtLimitOK(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(strings.Repeat("x", 1024)))
	}))
	defer srv.Close()
	b, err := newTestClient(1024).Get(context.Background(), srv.URL)
	if err != nil || len(b) != 1024 {
		t.Fatalf("len=%d err=%v", len(b), err)
	}
}

func TestUserAgent(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Get("User-Agent")
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()
	if _, err := newTestClient(1024).Get(context.Background(), srv.URL); err != nil {
		t.Fatal(err)
	}
	if got != "jobparser-test/1.0" {
		t.Errorf("User-Agent = %q", got)
	}
}

func TestPostJSON(t *testing.T) {
	var ct, ua, body string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ct = r.Header.Get("Content-Type")
		ua = r.Header.Get("User-Agent")
		b, _ := io.ReadAll(r.Body)
		body = string(b)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()
	out, err := newTestClient(1024).PostJSON(context.Background(), srv.URL, map[string]any{"q": "go", "n": 2})
	if err != nil {
		t.Fatal(err)
	}
	if ct != "application/json" || ua != "jobparser-test/1.0" {
		t.Errorf("ct=%q ua=%q", ct, ua)
	}
	if body != `{"n":2,"q":"go"}` {
		t.Errorf("body = %s", body)
	}
	if string(out) != `{"ok":true}` {
		t.Errorf("out = %s", out)
	}
}

func TestFlexString(t *testing.T) {
	var v struct {
		A FlexString `json:"a"`
		B FlexString `json:"b"`
		C FlexString `json:"c"`
	}
	if err := json.Unmarshal([]byte(`{"a":"123","b":123,"c":null}`), &v); err != nil {
		t.Fatal(err)
	}
	if v.A != "123" || v.B != "123" || v.C != "" {
		t.Errorf("got %q %q %q", v.A, v.B, v.C)
	}
}

func TestFlexNumber(t *testing.T) {
	cases := map[string]FlexNumber{
		`60000`:         {Value: 60000},
		`1.5e3`:         {Value: 1500},
		`"75000"`:       {Value: 75000},
		`" 4200.50 "`:   {Value: 4200.5},
		`""`:            {},
		`"  "`:          {},
		`null`:          {},
		`"Competitive"`: {Raw: "Competitive"},
		`"60,000"`:      {Raw: "60,000"},
		`"NaN"`:         {Raw: "NaN"},
	}
	for in, want := range cases {
		var v struct {
			N FlexNumber `json:"n"`
		}
		v.N = FlexNumber{Value: -1, Raw: "stale"}
		if err := json.Unmarshal([]byte(`{"n":`+in+`}`), &v); err != nil {
			t.Errorf("%s: %v", in, err)
			continue
		}
		if v.N != want {
			t.Errorf("%s: got %+v, want %+v", in, v.N, want)
		}
	}
	for _, in := range []string{`true`, `{}`, `[1]`} {
		var n FlexNumber
		if err := json.Unmarshal([]byte(in), &n); err == nil {
			t.Errorf("%s: expected error, got %+v", in, n)
		}
	}
}

func TestDisplayName(t *testing.T) {
	cases := map[string]string{
		"remoteok": "Remote OK", "remotive": "Remotive", "jobicy": "Jobicy", "himalayas": "Himalayas",
		"workingnomads": "Working Nomads", "arbeitnow": "Arbeitnow", "landingjobs": "Landing.jobs",
		"nofluffjobs": "No Fluff Jobs", "hackernews": "Hacker News", "themuse": "The Muse",
		"weworkremotely": "We Work Remotely", "jobspresso": "Jobspresso",
		"golangprojects": "Golangprojects",
		"greenhouse":     "Greenhouse", "lever": "Lever", "ashby": "Ashby", "workable": "Workable",
		"smartrecruiters": "SmartRecruiters", "recruitee": "Recruitee", "personio": "Personio",
		"breezy": "Breezy", "workday": "Workday", "claude": "Claude", "network": "Network",
		"dou": "dou", "djinni": "djinni",
		"somethingelse": "somethingelse",
	}
	for in, want := range cases {
		if got := DisplayName(in); got != want {
			t.Errorf("DisplayName(%q) = %q, want %q", in, got, want)
		}
	}
}
