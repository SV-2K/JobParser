package web

import (
	"net/http"
	"strings"
	"testing"
)

func (e *env) post(path string, hdr map[string]string) *http.Response {
	e.t.Helper()
	req, _ := http.NewRequest("POST", e.srv.URL+path, nil)
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	resp, err := noRedirect().Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	resp.Body.Close()
	return resp
}

func TestHideAndUnhide(t *testing.T) {
	e := newEnv(t)
	e.add("Arango Go Job")
	e.add("Other Job")
	if body := e.get("/"); !strings.Contains(body, `action="/jobs/1/hide"`) {
		t.Fatalf("Hide button missing")
	}
	resp := e.post("/jobs/1/hide", map[string]string{"Referer": e.srv.URL + "/?q=job&sort=title"})
	if resp.StatusCode != 303 || resp.Header.Get("Location") != "/?q=job&sort=title" {
		t.Fatalf("hide: status=%d location=%q", resp.StatusCode, resp.Header.Get("Location"))
	}
	body := e.get("/")
	if strings.Contains(body, "Arango Go Job") || !strings.Contains(body, "Other Job") {
		t.Errorf("hidden job still listed, or the other job missing")
	}
	body = e.get("/?status=hidden")
	if !strings.Contains(body, "Arango Go Job") || strings.Contains(body, "Other Job") {
		t.Errorf("hidden listing should hold only the hidden job")
	}
	if !strings.Contains(body, `action="/jobs/1/unhide"`) || !strings.Contains(body, `value="hidden" checked`) {
		t.Errorf("Unhide button or checked Hidden box missing")
	}
	if !strings.Contains(body, "status=hidden") {
		t.Errorf("column sort links must keep the Hidden selection")
	}
	if resp := e.post("/jobs/1/unhide", nil); resp.StatusCode != 303 {
		t.Fatalf("unhide: status=%d", resp.StatusCode)
	}
	if body := e.get("/"); !strings.Contains(body, "Arango Go Job") {
		t.Errorf("unhidden job missing")
	}
}

func TestHideRejectsCrossSite(t *testing.T) {
	e := newEnv(t)
	e.add("Job")
	for _, path := range []string{"/jobs/1/hide", "/jobs/1/unhide"} {
		if resp := e.post(path, map[string]string{"Sec-Fetch-Site": "cross-site"}); resp.StatusCode != 403 {
			t.Errorf("%s cross-site: status = %d, want 403", path, resp.StatusCode)
		}
	}
	if body := e.get("/"); !strings.Contains(body, "Job") {
		t.Errorf("job should stay visible")
	}
}

func TestHideUnknownJob(t *testing.T) {
	e := newEnv(t)
	for _, path := range []string{"/jobs/9/hide", "/jobs/x/hide", "/jobs/x/unhide"} {
		if resp := e.post(path, nil); resp.StatusCode != 404 {
			t.Errorf("%s: status = %d, want 404", path, resp.StatusCode)
		}
	}
}
