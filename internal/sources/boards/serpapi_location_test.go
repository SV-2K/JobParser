package boards

import (
	"testing"
	"time"

	"JobParser/internal/config"
)

// Google Jobs' "Anywhere" is anywhere in the search's country, which for
// SerpApi is the US. Other locations are kept.
func TestSerpAPIAnywhereIsUS(t *testing.T) {
	s := newSerpAPI(nil, config.Board{}).(serpAPI)
	cases := []struct {
		location string
		remote   bool
		want     string
	}{
		{"Anywhere", true, "United States (remote)"},
		{"Anywhere", false, "United States"},
		{"anywhere", true, "United States (remote)"},
		{"Toronto, ON", true, "Toronto, ON (remote)"},
		{"Belgrade, Serbia", false, "Belgrade, Serbia"},
		{"", false, ""},
	}
	for _, tc := range cases {
		it := serpAPIJob{Location: tc.location, SourceLink: "https://www.linkedin.com/jobs/view/1"}
		it.Detected.WorkFromHome = tc.remote
		if got := s.posting(it, time.Now()).Location; got != tc.want {
			t.Errorf("location %q (remote %v) = %q, want %q", tc.location, tc.remote, got, tc.want)
		}
	}
}
