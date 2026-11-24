package filter

import "testing"

func TestLocationPass(t *testing.T) {
	f := NewLocation([]string{"Ukraine", "Україна", "Kyiv", "Київ", "Ivano-Frankivsk"})
	cases := []struct {
		name, location string
		want           bool
	}{
		{"country", "Remote, Ukraine", false},
		{"city", "Kyiv", false},
		{"case insensitive", "KYIV, UA", false},
		{"cyrillic city", "Київ (за кордоном, віддалено)", false},
		{"latin and cyrillic", "Kyiv (Київ), abroad, remote (за кордоном, віддалено)", false},
		{"one of several countries", "Remote: Poland, Ukraine", false},
		{"hyphenated city", "Ivano-Frankivsk office", false},
		{"other country", "Berlin, Germany", true},
		{"empty location", "", true},
		{"whole word only", "Ukrainevich Street, Belgrade", true},
		{"cyrillic whole word only", "Київська вулиця, Belgrade", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := f.Pass(tc.location); got != tc.want {
				t.Errorf("Pass(%q) = %v, want %v", tc.location, got, tc.want)
			}
		})
	}
}

func TestLocationEmptyListPassesAll(t *testing.T) {
	for _, f := range []*Location{NewLocation(nil), NewLocation([]string{" ", ""}), nil} {
		if !f.Pass("Kyiv, Ukraine") {
			t.Errorf("%+v: an empty exclude list must pass every location", f)
		}
	}
}

func TestLocationExcludeUSOnly(t *testing.T) {
	f := NewLocation([]string{"Kyiv"}).ExcludeUSOnly()
	cases := []struct {
		location string
		want     bool
	}{
		{"Remote, United States", false},
		{"Canada, United States", true},
		{"Kyiv", false},
		{"Belgrade, Serbia", true},
	}
	for _, tc := range cases {
		if got := f.Pass(tc.location); got != tc.want {
			t.Errorf("Pass(%q) = %v, want %v", tc.location, got, tc.want)
		}
	}
	if !f.PassTitle("Go Engineer, Washington Post") {
		t.Error("PassTitle must not apply the US-only check")
	}
	if f.PassTitle("Go Engineer, Kyiv") {
		t.Error("PassTitle must apply the exclude list")
	}
	if !NewLocation(nil).Pass("Remote, United States") {
		t.Error("the US-only check must be off unless ExcludeUSOnly is called")
	}
}
