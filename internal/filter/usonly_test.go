package filter

import "testing"

func TestUSOnly(t *testing.T) {
	cases := []struct {
		location string
		want     bool
	}{
		// US only.
		{"United States", true},
		{"United States (Remote)", true},
		{"Remote, United States", true},
		{"Remote US", true},
		{"Remote, US", true},
		{"USA", true},
		{"U.S. Remote (remote)", true},
		{"Boston, Massachusetts, USA; New York, New York, USA", true},
		{"Austin, TX, New York, NY, San Francisco, CA, U.S. Remote, Seattle, WA", true},
		{"Sunnyvale, us", true},
		{"US, CA, Santa Clara; US, WA, Seattle", true},
		{"California, USA, Remote", true},
		{"New York, NY (HQ) (remote)", true},
		{"Texas", true},
		{"Remote › 100% remote position (in the US)", true},
		{"Washington, DC, United States", true},
		{"Albuquerque, New Mexico", true},
		{"Newark, New Jersey, USA", true},
		{"Atlanta, Georgia, USA", true},
		// Open beyond the US, or not about the US at all.
		{"Canada, United States", false},
		{"Remote, Canada; Remote, United States", false},
		{"EMEA,  LATAM,  Canada,  USA", false},
		{"Europe, LATAM, APAC, the U.S., Canada", false},
		{"Fully remote (team across US and Europe)", false},
		{"United Kingdom, United States", false},
		{"Remote, Canada; Remote, United Kingdom; Remote, United States", false},
		{"Argentina, Chile, Colombia, El Salvador, Honduras, Mexico, Peru, United States", false},
		{"North America, Europe (remote)", false},
		{"Worldwide", false},
		{"Anywhere (remote)", false},
		{"Remote", false},
		{"", false},
		{"Belgrade, Serbia", false},
		{"Tbilisi, Georgia", false},
		{"Mexico City, Mexico", false},
		{"Jersey City", false},
		{"Remote (join us!)", false},
		{"Remote, North America", false},
	}
	for _, tc := range cases {
		t.Run(tc.location, func(t *testing.T) {
			if got := USOnly(tc.location); got != tc.want {
				t.Errorf("USOnly(%q) = %v, want %v", tc.location, got, tc.want)
			}
		})
	}
}
