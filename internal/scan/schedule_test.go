package scan

import (
	"testing"
	"time"

	"JobParser/internal/config"
	"JobParser/internal/store"
)

func TestDue(t *testing.T) {
	for _, c := range []struct {
		name string
		last time.Time
		want bool
	}{
		{"never ran", time.Time{}, true},
		{"59m ago", t0.Add(-59 * time.Minute), false},
		{"1h-31s ago", t0.Add(-(time.Hour - 31*time.Second)), false},
		{"1h-10s ago (within jitter slack)", t0.Add(-(time.Hour - 10*time.Second)), true},
		{"exactly 1h ago", t0.Add(-time.Hour), true},
		{"61m ago", t0.Add(-61 * time.Minute), true},
	} {
		if got := due(c.last, time.Hour, t0); got != c.want {
			t.Errorf("%s: due = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestCompanyInterval(t *testing.T) {
	d := config.Default().Discovery // 6h, quiet after 30 days, quiet interval 24h
	day := 24 * time.Hour
	for _, c := range []struct {
		name string
		c    store.Company
		want time.Duration
	}{
		{"config", store.Company{Origin: store.OriginConfig, AddedAt: t0.Add(-90 * day)}, time.Hour},
		{"discovered fresh", store.Company{Origin: store.OriginDiscovered, AddedAt: t0.Add(-2 * day)}, 6 * time.Hour},
		{"discovered, relevant 31 days ago", store.Company{Origin: store.OriginDiscovered,
			AddedAt: t0.Add(-60 * day), LastRelevantAt: t0.Add(-31 * day)}, 24 * time.Hour},
		{"discovered, relevant 5 days ago", store.Company{Origin: store.OriginDiscovered,
			AddedAt: t0.Add(-60 * day), LastRelevantAt: t0.Add(-5 * day)}, 6 * time.Hour},
		{"discovered 31 days ago, never relevant", store.Company{Origin: store.OriginDiscovered,
			AddedAt: t0.Add(-31 * day)}, 24 * time.Hour},
	} {
		if got := companyInterval(c.c, time.Hour, d, t0); got != c.want {
			t.Errorf("%s: interval = %v, want %v", c.name, got, c.want)
		}
	}
}
