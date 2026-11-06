package sources

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

// ErrRateLimited is returned (wrapped) when a server answers HTTP 429.
var ErrRateLimited = errors.New("rate limited (HTTP 429)")

// HTTPError reports a non-2xx response.
type HTTPError struct {
	Status int
	URL    string
}

func (e *HTTPError) Error() string {
	return fmt.Sprintf("HTTP %d from %s", e.Status, e.URL)
}

// Client is a bounded HTTP client shared by all source adapters.
type Client struct {
	hc      *http.Client
	ua      string
	maxBody int64
}

// NewClient builds a Client. A nil rt uses the default transport.
func NewClient(userAgent string, timeout time.Duration, maxBody int64, rt http.RoundTripper) *Client {
	return &Client{
		hc:      &http.Client{Timeout: timeout, Transport: rt},
		ua:      userAgent,
		maxBody: maxBody,
	}
}

// Get fetches url and returns the body.
func (c *Client) Get(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("GET %s: %w", url, err)
	}
	return c.do(req)
}

// PostJSON posts body marshaled as JSON to url and returns the response body.
func (c *Client) PostJSON(ctx context.Context, url string, body any) ([]byte, error) {
	b, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("POST %s: marshal body: %w", url, err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(b))
	if err != nil {
		return nil, fmt.Errorf("POST %s: %w", url, err)
	}
	req.Header.Set("Content-Type", "application/json")
	return c.do(req)
}

func (c *Client) do(req *http.Request) ([]byte, error) {
	url := req.URL.String()
	req.Header.Set("User-Agent", c.ua)
	resp, err := c.hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%s %s: %w", req.Method, url, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusTooManyRequests {
		return nil, fmt.Errorf("%s: %w", url, ErrRateLimited)
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, &HTTPError{Status: resp.StatusCode, URL: url}
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, c.maxBody+1))
	if err != nil {
		return nil, fmt.Errorf("%s %s: read body: %w", req.Method, url, err)
	}
	if int64(len(data)) > c.maxBody {
		return nil, fmt.Errorf("%s: response body exceeds %d bytes", url, c.maxBody)
	}
	return data, nil
}
