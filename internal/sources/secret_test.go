package sources

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestRedact(t *testing.T) {
	base := fmt.Errorf("https://example.com/api/k%%2By?api_key=k+y: %w", ErrRateLimited)
	got := Redact(base, "k+y")
	if strings.Contains(got.Error(), "k+y") || strings.Contains(got.Error(), "k%2By") {
		t.Errorf("secret left in %q", got)
	}
	if !strings.Contains(got.Error(), "REDACTED") {
		t.Errorf("no marker in %q", got)
	}
	if !errors.Is(got, ErrRateLimited) {
		t.Error("errors.Is lost the wrapped error")
	}
	var he *HTTPError
	if !errors.As(Redact(&HTTPError{Status: 403, URL: "https://x/k+y"}, "k+y"), &he) || he.Status != 403 {
		t.Error("errors.As lost the HTTPError")
	}
	if Redact(nil, "k") != nil {
		t.Error("nil error not kept nil")
	}
	if Redact(base, "") != base {
		t.Error("empty secret changed the error")
	}
}
