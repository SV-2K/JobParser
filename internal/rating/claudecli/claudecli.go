// Package claudecli implements rating.Rater and rating.Profiler by running
// the Claude Code CLI (`claude -p`) as a subprocess.
package claudecli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"JobParser/internal/config"
	"JobParser/internal/rating"
)

const (
	tailBytes      = 500 // of stdout/stderr kept in an error
	reasonMaxBytes = 200 // of the envelope's result text kept in an error
	waitDelay      = time.Second
)

// Backend runs the claude CLI.
type Backend struct {
	Path, Model, WorkDir string
	Timeout              time.Duration
	Env                  []string
}

var (
	_ rating.Rater    = (*Backend)(nil)
	_ rating.Profiler = (*Backend)(nil)
)

// New builds a Backend from config; the OAuth token, when set, is passed to
// the child through CLAUDE_CODE_OAUTH_TOKEN.
func New(cfg config.LLM, workDir string, sec config.Secrets) *Backend {
	b := &Backend{Path: cfg.ClaudePath, Model: cfg.Model, WorkDir: workDir, Timeout: cfg.Timeout}
	if sec.ClaudeOAuthToken != "" {
		b.Env = append(b.Env, "CLAUDE_CODE_OAUTH_TOKEN="+sec.ClaudeOAuthToken)
	}
	return b
}

type envelope struct {
	Type             string          `json:"type"`
	Subtype          string          `json:"subtype"`
	IsError          bool            `json:"is_error"`
	Result           string          `json:"result"`
	StructuredOutput json.RawMessage `json:"structured_output"`
}

// Rate rates one job using JSON-schema structured output.
func (b *Backend) Rate(ctx context.Context, in rating.Input) (rating.Result, error) {
	args := []string{
		"-p", "--safe-mode", "--model", b.Model, "--tools", "",
		"--no-session-persistence", "--disable-slash-commands",
		"--output-format", "json",
		"--json-schema", rating.ResultSchema(),
		"--system-prompt", rating.SystemPrompt(),
	}
	env, err := b.run(ctx, args, rating.UserPrompt(in))
	if err != nil {
		return rating.Result{}, err
	}
	so := bytes.TrimSpace(env.StructuredOutput)
	if len(so) == 0 || string(so) == "null" {
		return rating.Result{}, fmt.Errorf("%w: no structured_output", rating.ErrBadOutput)
	}
	var res rating.Result
	if err := json.Unmarshal(so, &res); err != nil {
		return rating.Result{}, fmt.Errorf("%w: decode structured_output: %v", rating.ErrBadOutput, err)
	}
	return res, nil
}

// BuildProfile asks Claude to read the resume and return a Markdown profile.
func (b *Backend) BuildProfile(ctx context.Context, resumePath string) (string, error) {
	abs, err := filepath.Abs(resumePath)
	if err != nil {
		return "", fmt.Errorf("%w: resolve resume path: %v", rating.ErrBackend, err)
	}
	args := []string{
		"-p", "--safe-mode", "--model", b.Model,
		"--tools", "Read", "--allowedTools", "Read",
		"--add-dir", filepath.Dir(abs),
		"--no-session-persistence", "--disable-slash-commands",
		"--output-format", "json",
		"--system-prompt", rating.ProfileSystemPrompt(),
	}
	env, err := b.run(ctx, args, rating.ProfilePrompt(abs))
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(env.Result) == "" {
		return "", fmt.Errorf("%w: empty profile result", rating.ErrBadOutput)
	}
	return env.Result, nil
}

// run executes the CLI and returns the validated success envelope.
func (b *Backend) run(ctx context.Context, args []string, stdin string) (envelope, error) {
	if err := os.MkdirAll(b.WorkDir, 0o755); err != nil {
		return envelope{}, fmt.Errorf("%w: create work dir: %v", rating.ErrBackend, err)
	}
	runCtx := ctx
	if b.Timeout > 0 {
		var cancel context.CancelFunc
		runCtx, cancel = context.WithTimeout(ctx, b.Timeout)
		defer cancel()
	}
	cmd := exec.CommandContext(runCtx, b.Path, args...)
	cmd.Dir = b.WorkDir
	cmd.Env = append(os.Environ(), b.Env...)
	cmd.Stdin = strings.NewReader(stdin)
	cmd.WaitDelay = waitDelay
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr

	runErr := cmd.Run()
	switch {
	case ctx.Err() != nil:
		return envelope{}, fmt.Errorf("%w: cancelled: %v", rating.ErrBackend, ctx.Err())
	case errors.Is(runCtx.Err(), context.DeadlineExceeded):
		return envelope{}, fmt.Errorf("%w: timed out after %s", rating.ErrBackend, b.Timeout)
	case runErr != nil:
		// The reason leads so it survives the footer's cut.
		return envelope{}, fmt.Errorf("claude: %s (%v): %w", exitReason(stdout.Bytes(), stderr.Bytes()), runErr, rating.ErrBackend)
	}

	var env envelope
	if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
		return envelope{}, fmt.Errorf("%w: stdout is not a JSON envelope: %v", rating.ErrBackend, err)
	}
	if env.IsError {
		return envelope{}, fmt.Errorf("claude: %s: %w", or(resultReason(env), "error without a message"), rating.ErrBackend)
	}
	if env.Subtype != "success" {
		return envelope{}, fmt.Errorf("%w: unexpected subtype %q", rating.ErrBackend, env.Subtype)
	}
	return env, nil
}

// exitReason explains a non-zero exit. The CLI states why (usage limit,
// logged out) in its stdout JSON envelope and often leaves stderr empty, so
// it prefers the envelope's result, then a stdout tail, plus any stderr tail.
func exitReason(stdout, stderr []byte) string {
	var parts []string
	var env envelope
	if json.Unmarshal(stdout, &env) == nil && resultReason(env) != "" {
		parts = append(parts, resultReason(env))
	} else if t := tail(stdout); t != "" {
		parts = append(parts, t)
	}
	if t := tail(stderr); t != "" {
		parts = append(parts, t)
	}
	return or(strings.Join(parts, "; "), "no output")
}

// resultReason is the envelope's result text on one line, at most
// reasonMaxBytes long.
func resultReason(env envelope) string {
	s := oneLine(env.Result)
	if len(s) <= reasonMaxBytes {
		return s
	}
	cut := reasonMaxBytes
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + "…"
}

// tail returns the last tailBytes of p on one line, starting at a rune.
func tail(p []byte) string {
	p = bytes.TrimSpace(p)
	if len(p) > tailBytes {
		p = p[len(p)-tailBytes:]
		for len(p) > 0 && !utf8.RuneStart(p[0]) {
			p = p[1:]
		}
	}
	return oneLine(string(p))
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

func or(s, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
}
