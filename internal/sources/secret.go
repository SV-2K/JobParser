package sources

import (
	"errors"
	"net/url"
	"strings"
)

// ErrNoAPIKey is returned (wrapped) by a source that needs an API key from
// the secrets file and has none.
var ErrNoAPIKey = errors.New("no API key in the secrets file")

// redactedError hides a secret in an error's text but keeps the original
// error for errors.Is and errors.As.
type redactedError struct {
	msg string
	err error
}

func (e *redactedError) Error() string { return e.msg }
func (e *redactedError) Unwrap() error { return e.err }

// Redact returns err with every occurrence of secret, as written and
// URL-escaped, replaced by "REDACTED". Errors from Client name the request
// URL, so a source that puts its API key in the URL passes them through
// Redact before they reach the logs or the source_runs table. A nil err or
// an empty secret returns err unchanged.
func Redact(err error, secret string) error {
	if err == nil || secret == "" {
		return err
	}
	msg := err.Error()
	for _, s := range []string{secret, url.QueryEscape(secret), url.PathEscape(secret)} {
		msg = strings.ReplaceAll(msg, s, "REDACTED")
	}
	return &redactedError{msg: msg, err: err}
}
