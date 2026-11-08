package scan

import (
	"context"

	"JobParser/internal/job"
)

// refilter hides stored unrated jobs that the current title and location
// filters reject. Filters run when a posting is first stored, so without this
// a stricter filter would leave the existing rating backlog untouched. Rated
// and skipped jobs keep their ratings.
func (r *runner) refilter(ctx context.Context) error {
	unrated, err := r.d.Store.Unrated(ctx)
	if err != nil {
		return err
	}
	var ids []int64
	for _, j := range unrated {
		p := job.Posting{Title: j.Title, Location: j.Location, FreeText: j.FreeText}
		if !r.d.Filter.Pass(j.Title) || !r.locationOK(p) {
			ids = append(ids, j.ID)
		}
	}
	n, err := r.d.Store.MarkFiltered(ctx, ids)
	if err != nil {
		return err
	}
	r.sum.Refiltered = n
	if n > 0 {
		r.log.Info("scan: hid unrated jobs the filters now reject", "count", n)
	}
	return nil
}
