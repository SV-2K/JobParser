package rating

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"JobParser/internal/config"
	"JobParser/internal/job"
)

func TestOverall(t *testing.T) {
	w := config.Weights{Tech: 0.4, Experience: 0.3, Domain: 0.3}
	cases := []struct {
		name    string
		t, e, d int
		c1      bool
		w       config.Weights
		want    int
	}{
		{"plain", 90, 95, 95, false, w, 93},
		{"c1 penalty", 90, 95, 95, true, w, 83},
		{"clamped low", 5, 5, 5, true, w, 0},
		{"parts clamped", 120, 100, 100, false, w, 100},
		{"zero weights mean", 60, 80, 100, false, config.Weights{}, 80},
	}
	for _, c := range cases {
		if got := Overall(c.t, c.e, c.d, c.c1, c.w, 10); got != c.want {
			t.Errorf("%s: got %d want %d", c.name, got, c.want)
		}
	}
}

func TestC1Note(t *testing.T) {
	if got, want := C1Note(10), "Asks for fluent English (C1), −10"; got != want {
		t.Errorf("got %q want %q", got, want)
	}
}

func checkStrict(t *testing.T, path string, m map[string]any) {
	t.Helper()
	if m["type"] == "object" {
		if ap, ok := m["additionalProperties"]; !ok || ap != false {
			t.Errorf("%s: additionalProperties not false", path)
		}
		props, _ := m["properties"].(map[string]any)
		req, _ := m["required"].([]any)
		if len(req) != len(props) {
			t.Errorf("%s: required has %d keys, properties %d", path, len(req), len(props))
		}
		for k, v := range props {
			if sub, ok := v.(map[string]any); ok {
				checkStrict(t, path+"."+k, sub)
			}
		}
	}
	if items, ok := m["items"].(map[string]any); ok {
		checkStrict(t, path+"[]", items)
	}
}

func TestResultSchema(t *testing.T) {
	var m map[string]any
	if err := json.Unmarshal([]byte(ResultSchema()), &m); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	req, _ := m["required"].([]any)
	if len(req) != 11 {
		t.Errorf("top-level required: got %d keys, want 11", len(req))
	}
	checkStrict(t, "$", m)
	props := m["properties"].(map[string]any)
	sr := props["skip_reasons"].(map[string]any)["items"].(map[string]any)
	kind := sr["properties"].(map[string]any)["kind"].(map[string]any)
	enum, _ := kind["enum"].([]any)
	got := []string{}
	for _, e := range enum {
		got = append(got, e.(string))
	}
	if strings.Join(got, ",") != "location,role,language" {
		t.Errorf("kind enum: %v", got)
	}
}

func assertNoNumericBounds(t *testing.T, path string, v any) {
	t.Helper()
	switch x := v.(type) {
	case map[string]any:
		for k, sub := range x {
			if k == "minimum" || k == "maximum" || k == "multipleOf" {
				t.Errorf("%s: unsupported keyword %q", path, k)
			}
			assertNoNumericBounds(t, path+"."+k, sub)
		}
	case []any:
		for i, sub := range x {
			assertNoNumericBounds(t, fmt.Sprintf("%s[%d]", path, i), sub)
		}
	}
}

func TestResultSchemaNoNumericBounds(t *testing.T) {
	var m map[string]any
	if err := json.Unmarshal([]byte(ResultSchema()), &m); err != nil {
		t.Fatal(err)
	}
	assertNoNumericBounds(t, "$", m)
}

func TestSystemPromptRules(t *testing.T) {
	p := SystemPrompt()
	for _, s := range []string{"Remote EU", "EMEA", "Worldwide", "hybrid", "backend", "nice to have", "C1", "most recent"} {
		if !strings.Contains(p, s) {
			t.Errorf("system prompt missing %q", s)
		}
	}
}

func TestUserPrompt(t *testing.T) {
	in := Input{
		Profile: "PROFILE-TEXT",
		Prefs:   Prefs{"Serbia", "Belgrade", "backend"},
		Job:     job.Posting{Title: "Go Engineer", Company: "Acme", Description: "desc"},
	}
	p := UserPrompt(in)
	for _, s := range []string{"Belgrade, Serbia", "backend", "PROFILE-TEXT", "Go Engineer", "Leave title, company and location empty"} {
		if !strings.Contains(p, s) {
			t.Errorf("user prompt missing %q", s)
		}
	}
	if strings.Contains(p, "Extract the job title, company and location") {
		t.Error("unexpected free-text instruction")
	}
	in.Job.Description = strings.Repeat("я", MaxDescriptionRunes+1)
	if !strings.Contains(UserPrompt(in), "[truncated]") {
		t.Error("long description not truncated")
	}
	in.Job.FreeText = true
	if !strings.Contains(UserPrompt(in), "Extract the job title, company and location") {
		t.Error("missing free-text instruction")
	}
}

func TestProfilePrompt(t *testing.T) {
	p := ProfilePrompt("/tmp/cv.pdf")
	for _, s := range []string{"/tmp/cv.pdf", "## Most recent job", "## Domains", "## Experience", "## Skills", "## Languages"} {
		if !strings.Contains(p, s) {
			t.Errorf("profile prompt missing %q", s)
		}
	}
	if ProfileSystemPrompt() == "" {
		t.Error("empty profile system prompt")
	}
}

func TestToSalary(t *testing.T) {
	if got := (SalaryOut{Min: 1, Currency: "EUR"}).ToSalary(); got != (job.Salary{}) {
		t.Errorf("unstated: got %+v", got)
	}
	got := SalaryOut{Stated: true, Min: 5000, Currency: "EUR", Period: "month"}.ToSalary()
	want := job.Salary{Min: 5000, Currency: "EUR", Period: "month"}
	if got != want {
		t.Errorf("got %+v want %+v", got, want)
	}
}
