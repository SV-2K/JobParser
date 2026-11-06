package rating

import (
	"encoding/json"
	"fmt"
	"strings"

	"JobParser/internal/job"
)

const systemPrompt = `You rate job postings against a candidate profile. Reply only with the JSON object required by the output schema.

Skip rules (set skip=true and add one skip_reasons entry per reason):
- location: skip when office presence (hybrid or on-site) is required anywhere other than the candidate's home city, or when remote work is limited to countries or regions that exclude the candidate's home country. "Remote EU", "Remote Europe", "EMEA" and "Worldwide" are eligible.
- role: skip anything that is not the target role (backend).
- language: skip when any language the candidate's profile does not list is required. A posting written entirely in such a language counts as requiring it. A language that is only "a plus" or "nice to have" goes in notes and is not a skip.

English: set english_c1=true when English at C1 or above is required (for example "fluent", "excellent", "native-level"). Otherwise false.

Scores: give tech, experience and domain each a score from 0 to 100 and a one-line reason. For domain, the business domain of the candidate's most recent job counts the most; earlier domains count less.

Salary: extract it only as the posting states it. Never estimate one. If none is stated, set stated=false and leave the other salary fields empty or zero.

Skipped jobs: still return all fields.`

// SystemPrompt returns the system prompt with the rating rules.
func SystemPrompt() string { return systemPrompt }

// UserPrompt builds the per-job prompt.
func UserPrompt(in Input) string {
	var b strings.Builder
	b.WriteString("Candidate profile:\n")
	b.WriteString(in.Profile)
	fmt.Fprintf(&b, "\n\nHome: %s, %s\n", in.Prefs.HomeCity, in.Prefs.HomeCountry)
	fmt.Fprintf(&b, "Target role: %s\n\n", in.Prefs.Role)
	fmt.Fprintf(&b, "Job title: %s\nCompany: %s\nLocation: %s\n\nDescription:\n%s\n\n",
		in.Job.Title, in.Job.Company, in.Job.Location,
		job.Truncate(in.Job.Description, MaxDescriptionRunes))
	if in.Job.FreeText {
		b.WriteString("The posting is free text. Extract the job title, company and location from it.")
	} else {
		b.WriteString("Leave title, company and location empty in your answer.")
	}
	return b.String()
}

func obj(props map[string]any, order []string) map[string]any {
	return map[string]any{
		"type":                 "object",
		"properties":           props,
		"required":             order,
		"additionalProperties": false,
	}
}

func str() map[string]any  { return map[string]any{"type": "string"} }
func num() map[string]any  { return map[string]any{"type": "number"} }
func flag() map[string]any { return map[string]any{"type": "boolean"} }

func part() map[string]any {
	return obj(map[string]any{
		"score":  map[string]any{"type": "integer", "minimum": 0, "maximum": 100},
		"reason": str(),
	}, []string{"score", "reason"})
}

// ResultSchema returns the JSON schema for Result as a string.
func ResultSchema() string {
	skipReason := obj(map[string]any{
		"kind": map[string]any{"type": "string", "enum": []string{"location", "role", "language"}},
		"text": str(),
	}, []string{"kind", "text"})
	salary := obj(map[string]any{
		"stated":   flag(),
		"min":      num(),
		"max":      num(),
		"currency": str(),
		"period":   str(),
		"text":     str(),
	}, []string{"stated", "min", "max", "currency", "period", "text"})
	schema := obj(map[string]any{
		"skip":         flag(),
		"skip_reasons": map[string]any{"type": "array", "items": skipReason},
		"tech":         part(),
		"experience":   part(),
		"domain":       part(),
		"english_c1":   flag(),
		"notes":        map[string]any{"type": "array", "items": str()},
		"salary":       salary,
		"title":        str(),
		"company":      str(),
		"location":     str(),
	}, []string{"skip", "skip_reasons", "tech", "experience", "domain", "english_c1",
		"notes", "salary", "title", "company", "location"})
	out, err := json.Marshal(schema)
	if err != nil {
		panic(err) // static structure; cannot fail
	}
	return string(out)
}

const profileSystemPrompt = `You turn a resume into a compact Markdown candidate profile. Read the PDF with the Read tool. Output only Markdown with exactly these headings, in this order:

## Most recent job
One line: employer — title (dates), domain: <business domain or industry; not a web domain>

## Domains
One line per domain: - <domain>: <years> years (<employers>)

## Experience
Total years of experience and seniority.

## Skills
The candidate's technical skills.

## Languages
One line per language: - <language>: <level>

Do not add any other headings or commentary.`

// ProfileSystemPrompt returns the system prompt for profile building.
func ProfileSystemPrompt() string { return profileSystemPrompt }

// ProfilePrompt asks Claude to read the resume at resumePath and write the profile.
func ProfilePrompt(resumePath string) string {
	return "Read the resume PDF at " + resumePath +
		" with the Read tool and write the candidate profile as Markdown with the headings: " +
		"## Most recent job, ## Domains, ## Experience, ## Skills, ## Languages."
}
