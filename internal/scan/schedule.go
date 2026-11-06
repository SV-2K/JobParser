package scan

import (
	"time"

	"JobParser/internal/config"
	"JobParser/internal/store"
)

// dueSlack lets a source count as due slightly before its interval has fully
// passed. The scan is started hourly at :00 (launchd), and the start time of
// each run varies by a second or two, while run times are stored as whole unix
// seconds. Without slack, a 1h source whose previous run started a little later
// than the current one would be skipped for a whole hour.
const dueSlack = 30 * time.Second

// due reports whether a source last run at last is due again at now, allowing
// dueSlack of jitter. A source that never ran is always due.
func due(last time.Time, interval time.Duration, now time.Time) bool {
	return last.IsZero() || now.Sub(last) >= interval-dueSlack
}

// companyInterval returns how often company c is polled. Config companies use
// their ATS interval. Discovered ones use d.Interval, or d.QuietInterval once
// neither their discovery nor their last relevant posting is within
// d.QuietAfterDays days.
func companyInterval(c store.Company, atsInterval time.Duration, d config.Discovery, now time.Time) time.Duration {
	if c.Origin != store.OriginDiscovered {
		return atsInterval
	}
	last := c.AddedAt
	if c.LastRelevantAt.After(last) {
		last = c.LastRelevantAt
	}
	if now.Sub(last) > time.Duration(d.QuietAfterDays)*24*time.Hour {
		return d.QuietInterval
	}
	return d.Interval
}
