// Package rating defines the job-rating result types, scoring and prompts.
package rating

import (
	"context"
	"errors"
	"fmt"
	"math"

	"JobParser/internal/config"
	"JobParser/internal/job"
)

// Part is one scored dimension with a one-line reason.
type Part struct {
	Score  int    `json:"score"`
	Reason string `json:"reason"`
}

// SkipReason explains why a job was skipped. Kind is location, role or language.
type SkipReason struct {
	Kind string `json:"kind"`
	Text string `json:"text"`
}

// SalaryOut is the salary as extracted from the posting.
type SalaryOut struct {
	Stated   bool    `json:"stated"`
	Min      float64 `json:"min"`
	Max      float64 `json:"max"`
	Currency string  `json:"currency"`
	Period   string  `json:"period"`
	Text     string  `json:"text"`
}

// ToSalary converts to job.Salary; the zero value unless Stated.
func (s SalaryOut) ToSalary() job.Salary {
	if !s.Stated {
		return job.Salary{}
	}
	return job.Salary{Min: s.Min, Max: s.Max, Currency: s.Currency, Period: s.Period, Text: s.Text}
}

// Result is the structured rating output for one job.
type Result struct {
	Skip        bool         `json:"skip"`
	SkipReasons []SkipReason `json:"skip_reasons"`
	Tech        Part         `json:"tech"`
	Experience  Part         `json:"experience"`
	Domain      Part         `json:"domain"`
	EnglishC1   bool         `json:"english_c1"`
	Notes       []string     `json:"notes"`
	Salary      SalaryOut    `json:"salary"`
	Title       string       `json:"title"`
	Company     string       `json:"company"`
	Location    string       `json:"location"`
}

// Prefs are the candidate's location and role preferences.
type Prefs struct{ HomeCountry, HomeCity, Role string }

// Input is everything needed to rate one job.
type Input struct {
	Profile string
	Prefs   Prefs
	Job     job.Posting
}

// Rater rates a single job.
type Rater interface {
	Rate(ctx context.Context, in Input) (Result, error)
}

// Profiler builds the Markdown candidate profile from a resume PDF.
type Profiler interface {
	BuildProfile(ctx context.Context, resumePath string) (string, error)
}

var (
	// ErrBackend is systemic: stop rating this run.
	ErrBackend = errors.New("rating backend unavailable")
	// ErrBadOutput affects this job only.
	ErrBadOutput = errors.New("rating output invalid")
)

// MaxDescriptionRunes caps the job description sent to the model.
const MaxDescriptionRunes = 30000

func clamp(v int) int {
	return max(0, min(100, v))
}

// Overall computes the weighted 0-100 score, minus penalty when englishC1.
func Overall(tech, experience, domain int, englishC1 bool, w config.Weights, penalty int) int {
	t, e, d := float64(clamp(tech)), float64(clamp(experience)), float64(clamp(domain))
	var mean float64
	if sum := w.Tech + w.Experience + w.Domain; sum > 0 {
		mean = (w.Tech*t + w.Experience*e + w.Domain*d) / sum
	} else {
		mean = (t + e + d) / 3
	}
	score := int(math.Round(mean))
	if englishC1 {
		score -= penalty
	}
	return clamp(score)
}

// C1Note is the note shown when the C1 English penalty applies.
func C1Note(penalty int) string {
	return fmt.Sprintf("Asks for fluent English (C1), −%d", penalty)
}
