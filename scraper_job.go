package dawgsdk

import (
	"context"
	"net/http"
	"time"
)

// Job is a handle to a crawl or batch job. Construct via Scraper.Crawl,
// Scraper.Batch, or Scraper.GetJob.
//
// All fields reflect the most recent server snapshot. Call Refresh to update
// in-place, or Wait to block until Status transitions out of JobRunning.
type Job struct {
	JobID       string
	Type        string
	Status      JobStatus
	Progress    Progress
	Pages       []JobPage
	Errors      []string
	CreatedAt   time.Time
	CompletedAt *time.Time
	ElapsedMS   int

	tx *transport
}

func newJob(p jobPayload, tx *transport) *Job {
	j := &Job{tx: tx}
	j.apply(p)
	return j
}

func (j *Job) apply(p jobPayload) {
	j.JobID = p.JobID
	j.Type = p.Type
	j.Status = p.Status
	if j.Status == "" {
		j.Status = JobRunning
	}
	j.Progress = p.Progress
	j.Pages = p.Pages
	j.Errors = p.Errors
	if p.CreatedAt.Set {
		j.CreatedAt = p.CreatedAt.T
	}
	if p.CompletedAt.Set {
		t := p.CompletedAt.T
		j.CompletedAt = &t
	} else {
		j.CompletedAt = nil
	}
	j.ElapsedMS = p.ElapsedMS
}

// Refresh polls the server once and updates the Job in place.
func (j *Job) Refresh(ctx context.Context) error {
	var raw jobPayload
	if err := j.tx.do(ctx, http.MethodGet, "/api/v1/jobs/"+j.JobID, nil, &raw); err != nil {
		return err
	}
	j.apply(raw)
	return nil
}

// Wait blocks until Status leaves JobRunning, the context is cancelled, or
// its deadline expires. pollInterval defaults to 2s when zero. On ctx
// cancellation/timeout returns *JobTimeoutError wrapping ctx.Err().
func (j *Job) Wait(ctx context.Context, pollInterval time.Duration) error {
	if pollInterval <= 0 {
		pollInterval = 2 * time.Second
	}
	if j.Status != JobRunning {
		return nil
	}
	start := time.Now()
	t := time.NewTicker(pollInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return &JobTimeoutError{
				APIError: &APIError{Err: ctx.Err()},
				JobID:    j.JobID,
				Waited:   time.Since(start),
			}
		case <-t.C:
			if err := j.Refresh(ctx); err != nil {
				if ctxErr := ctx.Err(); ctxErr != nil {
					return &JobTimeoutError{
						APIError: &APIError{Err: ctxErr},
						JobID:    j.JobID,
						Waited:   time.Since(start),
					}
				}
				return err
			}
			if j.Status != JobRunning {
				return nil
			}
		}
	}
}

// Cancel cancels the job server-side and refreshes local state.
func (j *Job) Cancel(ctx context.Context) error {
	var raw jobPayload
	if err := j.tx.do(ctx, http.MethodDelete, "/api/v1/jobs/"+j.JobID, nil, &raw); err != nil {
		return err
	}
	if raw.JobID != "" {
		j.apply(raw)
	}
	return nil
}
