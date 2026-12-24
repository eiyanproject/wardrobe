package httpapi

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/eiyanproject/wardrobe/internal/photo"
	"github.com/eiyanproject/wardrobe/internal/store"
)

// Photos whose item was never saved, and finished tag jobs, are kept this long.
const (
	keepWaiting = 7 * 24 * time.Hour
	keepJobs    = 30 * 24 * time.Hour
)

// Cleanup removes old tag jobs, photos that never got an item, and photo files
// that belong to nothing, such as those of an upload that was cut off. Files
// under an hour old stay: they may belong to an upload that is still going on.
func Cleanup(ctx context.Context, st *store.Store, files photo.Files, now time.Time) (removed int, err error) {
	if err := st.DeleteTagJobs(ctx, now.Add(-keepJobs)); err != nil {
		return 0, err
	}
	forgotten, err := st.DeletePhotosWaitingSince(ctx, now.Add(-keepWaiting))
	if err != nil {
		return 0, err
	}
	for _, f := range forgotten {
		if err := errors.Join(files.Remove(f), files.Remove(thumbName(f))); err != nil {
			return removed, err
		}
		removed += 2
	}
	old, err := files.Before(now.Add(-time.Hour))
	if err != nil {
		return 0, err
	}
	known, err := st.PhotoFiles(ctx, 0)
	if err != nil {
		return 0, err
	}
	keep := map[string]bool{}
	for _, f := range known {
		keep[f], keep[thumbName(f)] = true, true
	}
	var loose []string
	pictures := 0
	for _, f := range old {
		if keep[f] {
			continue
		}
		if !strings.HasPrefix(f, ".part-") {
			pictures++
		}
		loose = append(loose, f)
	}
	// More strangers than known photos: this is the wrong database, not rubbish.
	tooMany := pictures > len(keep)
	if tooMany {
		err = fmt.Errorf("%d photo files are not in the database, which knows %d; none were removed", pictures, len(keep))
	}
	for _, f := range loose {
		if tooMany && !strings.HasPrefix(f, ".part-") {
			continue
		}
		if e := files.Remove(f); e != nil {
			err = errors.Join(err, e)
			continue
		}
		removed++
	}
	return removed, err
}

// CleanDaily cleans up now and every day at 04:00, until ctx ends.
func (d Deps) CleanDaily(ctx context.Context) {
	for {
		d.cleanOnce(ctx)
		t := time.NewTimer(time.Until(nextRun(time.Now().In(d.Cfg.Location))))
		select {
		case <-ctx.Done():
			t.Stop()
			return
		case <-t.C:
		}
	}
}

func (d Deps) cleanOnce(ctx context.Context) {
	removed, err := Cleanup(ctx, d.Store, d.Files, time.Now())
	if err != nil {
		d.Errors.Capture(ctx, "job", err)
		return
	}
	d.Metrics.Cleaned.SetToCurrentTime()
	d.Log.Info("clean-up", "removed", removed)
}

func nextRun(now time.Time) time.Time {
	y, m, day := now.Date()
	next := time.Date(y, m, day, 4, 0, 0, 0, now.Location())
	if !next.After(now) {
		next = time.Date(y, m, day+1, 4, 0, 0, 0, now.Location())
	}
	return next
}
