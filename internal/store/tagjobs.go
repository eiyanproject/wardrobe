package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

// JobStates are the values of TagJob.State.
var JobStates = []string{"queued", "running", "done", "failed"}

// TagJob is one look at a photo by the tagger.
type TagJob struct {
	ID       int64           `json:"id"`
	PhotoID  int64           `json:"photo_id"`
	Kind     string          `json:"kind"`
	State    string          `json:"state"`
	Attempts int             `json:"attempts"`
	Result   json.RawMessage `json:"result,omitempty"`
	Error    string          `json:"-"` // for the log and the database only
}

const jobColumns = `SELECT id,photo_id,kind,state,attempts,result,error FROM tag_job `

func scanJob(row interface{ Scan(...any) error }) (TagJob, error) {
	var j TagJob
	var result string
	err := row.Scan(&j.ID, &j.PhotoID, &j.Kind, &j.State, &j.Attempts, &result, &j.Error)
	if errors.Is(err, sql.ErrNoRows) {
		return j, ErrNotFound
	}
	if result != "" {
		j.Result = json.RawMessage(result)
	}
	return j, err
}

// QueueTagJob asks for a photo to be looked at, again if that was done before.
func (s *Store) QueueTagJob(ctx context.Context, photo int64) (j TagJob, err error) {
	err = s.tx(ctx, func(tx *sql.Tx) error {
		if _, err := scanPhoto(tx.QueryRowContext(ctx, photoColumns+`WHERE id=?`, photo)); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO tag_job(photo_id,kind,state,created_at) VALUES(?,'tag','queued',?)
			ON CONFLICT(photo_id,kind) DO UPDATE SET state='queued',attempts=0,result='',error='',finished_at=NULL WHERE state IN ('done','failed')`,
			photo, stamp(time.Now())); err != nil {
			return err
		}
		j, err = scanJob(tx.QueryRowContext(ctx, jobColumns+`WHERE photo_id=? AND kind='tag'`, photo))
		return err
	})
	return j, err
}

// QueueCutouts asks for the cut-out of every item's photo that has none and is
// not waiting for one. One that did not work out is asked for again once its
// job is cleaned up.
func (s *Store) QueueCutouts(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO tag_job(photo_id,kind,state,created_at)
		SELECT p.id,'cutout','queued',? FROM photo p WHERE p.kind='garment' AND p.item_id IS NOT NULL
			AND NOT EXISTS (SELECT 1 FROM photo c WHERE c.item_id=p.item_id AND c.kind='cutout')
		ON CONFLICT(photo_id,kind) DO NOTHING`, stamp(time.Now()))
	return err
}

func (s *Store) TagJob(ctx context.Context, id int64) (TagJob, error) {
	return scanJob(s.db.QueryRowContext(ctx, jobColumns+`WHERE id=?`, id))
}

func (s *Store) TagJobOf(ctx context.Context, photo int64) (TagJob, error) {
	return scanJob(s.db.QueryRowContext(ctx, jobColumns+`WHERE photo_id=? AND kind='tag'`, photo))
}

// NextTagJob marks the job that has waited longest as running and returns it;
// tags go before cut-outs, so that each
// model is loaded once, and one that failed before goes behind the others. ErrNotFound: nothing waits.
func (s *Store) NextTagJob(ctx context.Context) (TagJob, error) {
	return scanJob(s.db.QueryRowContext(ctx, `UPDATE tag_job SET state='running'
		WHERE id=(SELECT id FROM tag_job WHERE state='queued' ORDER BY kind='cutout',attempts,id LIMIT 1)
		RETURNING id,photo_id,kind,state,attempts,result,error`))
}

// EndTagJob stores how a job stands. The job may be gone with its photo: that
// is fine.
func (s *Store) EndTagJob(ctx context.Context, j TagJob) error {
	var finished any
	if j.State == "done" || j.State == "failed" {
		finished = stamp(time.Now())
	}
	_, err := s.db.ExecContext(ctx, `UPDATE tag_job SET state=?,attempts=?,result=?,error=?,finished_at=? WHERE id=?`,
		j.State, j.Attempts, string(j.Result), j.Error, finished, j.ID)
	return err
}

// RequeueTagJobs puts back the jobs that a stop of the app cut off.
func (s *Store) RequeueTagJobs(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `UPDATE tag_job SET state='queued' WHERE state='running'`)
	return err
}

// CountTagJobs has every state, also those with no job.
func (s *Store) CountTagJobs(ctx context.Context) (map[string]int, error) {
	out := map[string]int{}
	for _, st := range JobStates {
		out[st] = 0
	}
	rows, err := s.db.QueryContext(ctx, `SELECT state,count(*) FROM tag_job GROUP BY state`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var st string
		var n int
		if err := rows.Scan(&st, &n); err != nil {
			return nil, err
		}
		out[st] = n
	}
	return out, rows.Err()
}

func (s *Store) DeleteTagJobs(ctx context.Context, finishedBefore time.Time) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM tag_job WHERE finished_at<?`, stamp(finishedBefore))
	return err
}
