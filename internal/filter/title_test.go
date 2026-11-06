package filter

import "testing"

func TestTitlePass(t *testing.T) {
	include := []string{"engineer", "go", "golang", "backend"}
	exclude := []string{"go-to-market", "sales", "frontend"}

	cases := []struct {
		name  string
		title string
		want  bool
	}{
		{"plain go engineer", "Senior Go Engineer", true},
		{"go-to-market excluded", "Go-to-Market Manager", false},
		{"golang developer", "Golang Developer", true},
		{"no include term", "Django Developer", false},
		{"exclude wins over include", "Backend Engineer (Sales Platform)", false},
		{"frontend excluded", "Frontend Engineer", false},
		{"case insensitive", "ENGINEER", true},
	}

	f := NewTitle(include, exclude)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := f.Pass(tc.title); got != tc.want {
				t.Errorf("Pass(%q) = %v, want %v", tc.title, got, tc.want)
			}
		})
	}
}

func TestTitleEmptyInclude(t *testing.T) {
	f := NewTitle(nil, []string{"sales"})

	if !f.Pass("Anything") {
		t.Error(`empty include: Pass("Anything") = false, want true`)
	}
	if f.Pass("Sales Lead") {
		t.Error(`empty include: Pass("Sales Lead") = true, want false`)
	}
}

func TestTitleEmptyExcludeExcludesNothing(t *testing.T) {
	f := NewTitle([]string{"go"}, nil)

	if !f.Pass("Senior Go Engineer") {
		t.Error("empty exclude: Pass(\"Senior Go Engineer\") = false, want true")
	}
	if f.Pass("Python Developer") {
		t.Error("empty exclude: Pass(\"Python Developer\") = true, want false")
	}
}

func TestTitleIgnoresBlankTerms(t *testing.T) {
	f := NewTitle([]string{"", "   ", "go"}, []string{" ", ""})

	if !f.Pass("Go Engineer") {
		t.Error("blank terms: Pass(\"Go Engineer\") = false, want true")
	}
	if f.Pass("Python Developer") {
		t.Error("blank terms: Pass(\"Python Developer\") = true, want false")
	}
}

func TestTitleWholeWordOnly(t *testing.T) {
	f := NewTitle([]string{"developer", "go"}, []string{"sales"})

	cases := []struct {
		title string
		want  bool
	}{
		{"Gopher Engineer", false},
		{"Algorithms Engineer", false},
		{"Salesforce Developer", true},
		{"Go/Rust Engineer", true},
		{"Engineer (Go)", true},
	}
	for _, tc := range cases {
		if got := f.Pass(tc.title); got != tc.want {
			t.Errorf("Pass(%q) = %v, want %v", tc.title, got, tc.want)
		}
	}
}

func TestTitleRegexMetacharactersAreLiteral(t *testing.T) {
	f := NewTitle([]string{"c++"}, []string{"c#"})

	if !f.Pass("C++ Developer") {
		t.Error(`Pass("C++ Developer") = false, want true`)
	}
	if f.Pass("Developer C# Team") {
		t.Error(`Pass("Developer C# Team") = true, want false`)
	}
}
