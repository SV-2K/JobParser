package claudecli

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"JobParser/internal/config"
	"JobParser/internal/job"
	"JobParser/internal/rating"
)

type fixture struct {
	b       *Backend
	dir     string
	workDir string
}

func (f fixture) read(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(f.dir, name))
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	return string(data)
}

func newFixture(t *testing.T, out string, extra ...string) fixture {
	t.Helper()
	script, err := filepath.Abs("testdata/fake-claude.sh")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "out.json"), []byte(out), 0o600); err != nil {
		t.Fatal(err)
	}
	workDir := filepath.Join(dir, "work")
	env := []string{
		"FAKE_ARGS=" + filepath.Join(dir, "args"),
		"FAKE_PWD=" + filepath.Join(dir, "pwd"),
		"FAKE_TOKEN=" + filepath.Join(dir, "token"),
		"FAKE_STDIN=" + filepath.Join(dir, "stdin"),
		"FAKE_OUT=" + filepath.Join(dir, "out.json"),
	}
	env = append(env, extra...)
	return fixture{
		b:       &Backend{Path: script, Model: "haiku", WorkDir: workDir, Timeout: 10 * time.Second, Env: env},
		dir:     dir,
		workDir: workDir,
	}
}

const okEnvelope = `{"type":"result","subtype":"success","is_error":false,"result":"done","structured_output":{"skip":false,"skip_reasons":[],"tech":{"score":80,"reason":"fits"},"experience":{"score":70,"reason":"ok"},"domain":{"score":60,"reason":"meh"},"english_c1":true,"notes":["n"],"salary":{"stated":false},"title":"Go Dev","company":"Acme","location":"Remote"}}`

func testInput() rating.Input {
	return rating.Input{Profile: "profile text", Job: job.Posting{Title: "Go Dev"}}
}

// wantLines flattens args as the fake script prints them (one per line);
// embedded newlines in an argument become several lines.
func wantLines(args []string) []string {
	return strings.Split(strings.Join(args, "\n"), "\n")
}

func samePath(a, b string) bool {
	ra, err1 := filepath.EvalSymlinks(a)
	rb, err2 := filepath.EvalSymlinks(b)
	return err1 == nil && err2 == nil && ra == rb
}

func TestRateArgsAndParse(t *testing.T) {
	f := newFixture(t, okEnvelope)
	in := testInput()
	res, err := f.b.Rate(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"-p", "--safe-mode", "--model", "haiku", "--tools", "", "--no-session-persistence",
		"--disable-slash-commands", "--output-format", "json",
		"--json-schema", rating.ResultSchema(), "--system-prompt", rating.SystemPrompt(),
	}
	got := strings.Split(strings.TrimSuffix(f.read(t, "args"), "\n"), "\n")
	if !reflect.DeepEqual(got, wantLines(want)) {
		t.Errorf("args = %q\nwant %q", got, wantLines(want))
	}
	if s := f.read(t, "stdin"); s != rating.UserPrompt(in) {
		t.Errorf("stdin = %q, want %q", s, rating.UserPrompt(in))
	}
	if p := strings.TrimSpace(f.read(t, "pwd")); !samePath(p, f.workDir) {
		t.Errorf("pwd = %q, want %q", p, f.workDir)
	}
	if res.Tech.Score != 80 || res.Company != "Acme" || !res.EnglishC1 || res.Title != "Go Dev" || res.Domain.Score != 60 {
		t.Errorf("unexpected result: %+v", res)
	}
}

func TestRateBackendErrors(t *testing.T) {
	tests := []struct {
		name    string
		out     string
		extra   []string
		timeout time.Duration
	}{
		{"exit 1", okEnvelope, []string{"FAKE_EXIT=1"}, 0},
		{"is_error", `{"type":"result","subtype":"success","is_error":true,"result":"boom"}`, nil, 0},
		{"subtype", `{"type":"result","subtype":"error_max_turns","is_error":false,"result":""}`, nil, 0},
		{"not json", `this is not json`, nil, 0},
		{"timeout", okEnvelope, []string{"FAKE_SLEEP=2"}, 100 * time.Millisecond},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t, tt.out, tt.extra...)
			if tt.timeout > 0 {
				f.b.Timeout = tt.timeout
			}
			start := time.Now()
			_, err := f.b.Rate(context.Background(), testInput())
			if !errors.Is(err, rating.ErrBackend) {
				t.Fatalf("err = %v, want ErrBackend", err)
			}
			if tt.timeout > 0 && time.Since(start) > 1800*time.Millisecond {
				t.Errorf("timeout took %v", time.Since(start))
			}
		})
	}
}

func TestRateContextCancelled(t *testing.T) {
	f := newFixture(t, okEnvelope)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := f.b.Rate(ctx, testInput()); !errors.Is(err, rating.ErrBackend) {
		t.Fatalf("err = %v, want ErrBackend", err)
	}
}

func TestRateExitIncludesStderrTail(t *testing.T) {
	f := newFixture(t, okEnvelope)
	p := filepath.Join(t.TempDir(), "s.sh")
	if err := os.WriteFile(p, []byte("#!/bin/sh\necho 'auth expired' >&2\nexit 3\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	f.b.Path = p
	_, err := f.b.Rate(context.Background(), testInput())
	if !errors.Is(err, rating.ErrBackend) || !strings.Contains(err.Error(), "auth expired") {
		t.Fatalf("err = %v", err)
	}
}

// TestRateFailureReason: the CLI states why it failed in its stdout envelope
// (stderr is empty). The reason must lead the message so the footer's 80-rune
// cut keeps it, and the error must stay ErrBackend.
func TestRateFailureReason(t *testing.T) {
	const limit = `{"type":"result","subtype":"success","is_error":true,"result":"Claude AI usage limit reached"}`
	tests := []struct {
		name, out, prefix string
		extra             []string
	}{
		{"exit 1 with envelope", limit, "claude: Claude AI usage limit reached (exit status 1)", []string{"FAKE_EXIT=1"}},
		{"exit 1 with plain stdout", "Invalid API key\n· Please run /login\n",
			"claude: Invalid API key · Please run /login (exit status 1)", []string{"FAKE_EXIT=1"}},
		{"exit 1 with no output", "", "claude: no output (exit status 1)", []string{"FAKE_EXIT=1"}},
		{"is_error with exit 0", limit, "claude: Claude AI usage limit reached", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t, tt.out, tt.extra...)
			_, err := f.b.Rate(context.Background(), testInput())
			if !errors.Is(err, rating.ErrBackend) {
				t.Fatalf("err = %v, want ErrBackend", err)
			}
			if !strings.HasPrefix(err.Error(), tt.prefix) {
				t.Errorf("err = %q, want prefix %q", err, tt.prefix)
			}
		})
	}
}

func TestRateFailureReasonBounded(t *testing.T) {
	long := strings.Repeat("é", 1000)
	f := newFixture(t, `{"type":"result","is_error":true,"result":"`+long+`"}`, "FAKE_EXIT=1")
	_, err := f.b.Rate(context.Background(), testInput())
	if !errors.Is(err, rating.ErrBackend) {
		t.Fatalf("err = %v, want ErrBackend", err)
	}
	if msg := err.Error(); len(msg) > 300 || !utf8.ValidString(msg) || !strings.HasPrefix(msg, "claude: éé") {
		t.Errorf("err = %q (%d bytes)", msg, len(msg))
	}
}

func TestRateBadOutput(t *testing.T) {
	cases := map[string]string{
		"null":       `{"type":"result","subtype":"success","is_error":false,"result":"x","structured_output":null}`,
		"missing":    `{"type":"result","subtype":"success","is_error":false,"result":"x"}`,
		"wrong type": `{"type":"result","subtype":"success","is_error":false,"result":"x","structured_output":"str"}`,
	}
	for name, out := range cases {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t, out)
			if _, err := f.b.Rate(context.Background(), testInput()); !errors.Is(err, rating.ErrBadOutput) {
				t.Fatalf("err = %v, want ErrBadOutput", err)
			}
		})
	}
}

func TestBuildProfile(t *testing.T) {
	f := newFixture(t, `{"type":"result","subtype":"success","is_error":false,"result":"# Profile\nGo dev"}`)
	resumeDir := t.TempDir()
	resume := filepath.Join(resumeDir, "resume.pdf")
	got, err := f.b.BuildProfile(context.Background(), resume)
	if err != nil {
		t.Fatal(err)
	}
	if got != "# Profile\nGo dev" {
		t.Errorf("profile = %q", got)
	}
	want := []string{
		"-p", "--safe-mode", "--model", "haiku", "--tools", "Read", "--allowedTools", "Read",
		"--add-dir", resumeDir, "--no-session-persistence", "--disable-slash-commands",
		"--output-format", "json", "--system-prompt", rating.ProfileSystemPrompt(),
	}
	if g := strings.TrimSuffix(f.read(t, "args"), "\n"); g != strings.Join(want, "\n") {
		t.Errorf("args = %q\nwant %q", g, strings.Join(want, "\n"))
	}
	if s := f.read(t, "stdin"); s != rating.ProfilePrompt(resume) {
		t.Errorf("stdin = %q", s)
	}
}

func TestBuildProfileEmptyResult(t *testing.T) {
	f := newFixture(t, `{"type":"result","subtype":"success","is_error":false,"result":"  "}`)
	_, err := f.b.BuildProfile(context.Background(), filepath.Join(t.TempDir(), "r.pdf"))
	if !errors.Is(err, rating.ErrBadOutput) {
		t.Fatalf("err = %v, want ErrBadOutput", err)
	}
}

func TestOAuthTokenEnv(t *testing.T) {
	f := newFixture(t, okEnvelope)
	script := f.b.Path
	cfg := config.LLM{Backend: "claude-cli", Model: "haiku", ClaudePath: script, Timeout: 10 * time.Second}
	b := New(cfg, f.workDir, config.Secrets{ClaudeOAuthToken: "tok"})
	if b.Path != script || b.Model != "haiku" || b.Timeout != 10*time.Second {
		t.Fatalf("New mapping wrong: %+v", b)
	}
	b.Env = append(b.Env, f.b.Env...)
	if _, err := b.Rate(context.Background(), testInput()); err != nil {
		t.Fatal(err)
	}
	if tok := f.read(t, "token"); tok != "tok" {
		t.Errorf("token = %q", tok)
	}
	if e := New(cfg, f.workDir, config.Secrets{}).Env; len(e) != 0 {
		t.Errorf("Env = %v, want empty without token", e)
	}
}
