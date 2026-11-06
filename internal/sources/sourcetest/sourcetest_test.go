package sourcetest

import (
	"context"
	"testing"
)

func TestRouting(t *testing.T) {
	c, rec := Client(t, map[string]string{
		"example.com/a":     `{"path":true}`,
		"example.com/a?x=1": `[1]`,
		"example.com/b":     "<xml/>",
		"example.com/post":  `{"ok":1}`,
	})
	ctx := context.Background()
	for url, want := range map[string]string{
		"https://example.com/a":     `{"path":true}`,
		"https://example.com/a?x=1": `[1]`,
		"https://example.com/a?x=2": `{"path":true}`,
		"https://example.com/b":     "<xml/>",
	} {
		got, err := c.Get(ctx, url)
		if err != nil || string(got) != want {
			t.Errorf("GET %s = %q, %v; want %q", url, got, err, want)
		}
	}
	if _, err := c.PostJSON(ctx, "https://example.com/post", map[string]int{"n": 1}); err != nil {
		t.Fatal(err)
	}
	reqs := rec.Requests()
	if len(reqs) != 5 {
		t.Fatalf("recorded %d requests", len(reqs))
	}
	last := reqs[4]
	if last.Method != "POST" || last.Body != `{"n":1}` || last.URL != "https://example.com/post" {
		t.Errorf("last = %+v", last)
	}
}
