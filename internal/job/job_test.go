package job

import (
	"testing"
	"time"
)

func TestSalaryDisplay(t *testing.T) {
	tests := []struct {
		name string
		in   Salary
		want string
	}{
		{"range", Salary{Min: 4200, Max: 5040, Currency: "EUR", Period: "month"}, "4,200–5,040 EUR / month"},
		{"min only", Salary{Min: 100000, Currency: "USD", Period: "year"}, "100,000 USD / year"},
		{"max only", Salary{Max: 90000, Currency: "USD", Period: "year"}, "90,000 USD / year"},
		{"no period", Salary{Min: 50, Max: 60, Currency: "GBP"}, "50–60 GBP"},
		{"text", Salary{Text: "$120k–$150k"}, "$120k–$150k"},
		{"numbers win", Salary{Min: 1, Max: 2, Currency: "EUR", Text: "ignored"}, "1–2 EUR"},
		{"zero", Salary{}, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.in.Display(); got != tc.want {
				t.Errorf("Display() = %q, want %q", got, tc.want)
			}
		})
	}
	if !(Salary{}).IsZero() || (Salary{Text: "x"}).IsZero() {
		t.Error("IsZero wrong")
	}
}

func TestNormalize(t *testing.T) {
	tests := map[string]string{
		"Brightcart GmbH":                  "brightcart",
		"Acme, Inc.":                       "acme",
		"Senior Golang Entwickler (m/w/d)": "senior golang entwickler",
		"  Remote – EU! ":                  "remote eu",
		"Foo Sp. z o.o.":                   "foo",
		"Dev (all genders)":                "dev",
		"Foo Ltd LLC":                      "foo",
	}
	for in, want := range tests {
		if got := Normalize(in); got != want {
			t.Errorf("Normalize(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestMergeKey(t *testing.T) {
	got := MergeKey("Brightcart GmbH", "Senior Go Engineer", "Remote · Europe")
	if want := "brightcart|senior go engineer|remote europe"; got != want {
		t.Errorf("MergeKey = %q, want %q", got, want)
	}
}

func TestStripHTML(t *testing.T) {
	tests := map[string]string{
		`<p>Hello&nbsp;<b>world</b></p><ul><li>Go</li><li>Kafka</li></ul>`: "Hello world\nGo\nKafka",
		`&lt;p&gt;Hi &amp;amp; bye&lt;/p&gt;`:                              "Hi & bye",
		`<a href="https:&#x2F;&#x2F;x.io&#x2F;jobs">apply</a>`:             "apply (https://x.io/jobs)",
		`<a href="https://x.io">https://x.io</a>`:                          "https://x.io",
	}
	for in, want := range tests {
		if got := StripHTML(in); got != want {
			t.Errorf("StripHTML(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestParseTime(t *testing.T) {
	d := func(y int, m time.Month, day, h, mi, s, ns int) time.Time {
		return time.Date(y, m, day, h, mi, s, ns, time.UTC)
	}
	tests := []struct {
		in   string
		want time.Time
	}{
		{"2026-11-02T20:01:00", d(2026, 11, 2, 20, 1, 0, 0)},
		{"2026-11-05T03:10:45-05:00", d(2026, 11, 5, 8, 10, 45, 0)},
		{"2026-10-30 15:29:49 UTC", d(2026, 10, 30, 15, 29, 49, 0)},
		{"2026-10-30", d(2026, 10, 30, 0, 0, 0, 0)},
		{"2026-10-30T12:00:00.123Z", d(2026, 10, 30, 12, 0, 0, 123000000)},
		{"2026-10-30T12:00:00.123+00:00", d(2026, 10, 30, 12, 0, 0, 123000000)},
		{"garbage", time.Time{}},
		{"", time.Time{}},
	}
	for _, tc := range tests {
		got := ParseTime(tc.in)
		if !got.Equal(tc.want) || (!got.IsZero() && got.Location() != time.UTC) {
			t.Errorf("ParseTime(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}
}

func TestTruncate(t *testing.T) {
	if got := Truncate("héllo", 3); got != "hél\n[truncated]" {
		t.Errorf("got %q", got)
	}
	if got := Truncate("héllo", 5); got != "héllo" {
		t.Errorf("got %q", got)
	}
	if got := Truncate("hi", 10); got != "hi" {
		t.Errorf("got %q", got)
	}
}
