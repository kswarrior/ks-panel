package files

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"sync"
	"time"
)

// Long file operations (archive creation / extraction) run as in-memory jobs
// so the browser can poll real progress and cancel without holding an HTTP
// connection open for minutes. Jobs are node-local: the panel proxies
// op=job/op=jobcancel to the same edge that started the work. IDs are random
// 128-bit tokens and every lookup is additionally scoped to the owning
// instance (kind+name), so a caller cannot inspect another instance's job.

const (
	jobStateRunning   = "running"
	jobStateDone      = "done"
	jobStateError     = "error"
	jobStateCancelled = "cancelled"

	jobMaxConcurrent = 4
	jobMaxRuntime    = 60 * time.Minute
	jobRetention     = 30 * time.Minute
)

// errTooManyJobs is returned when the node already runs the maximum number of
// concurrent archive jobs. The panel surfaces this as HTTP 429.
var errTooManyJobs = errors.New("too many concurrent file jobs on this node; wait for one to finish")

type jobSnapshot struct {
	ID            string         `json:"id"`
	Kind          string         `json:"kind"`
	State         string         `json:"state"`
	Processed     int64          `json:"processed"`
	Total         int64          `json:"total"`
	Bytes         int64          `json:"bytes"`
	Indeterminate bool           `json:"indeterminate"`
	Error         string         `json:"error,omitempty"`
	Result        map[string]any `json:"result,omitempty"`
	Started       int64          `json:"started"`
	Updated       int64          `json:"updated"`
}

type fileJob struct {
	owner     string
	mu        sync.Mutex
	snap      jobSnapshot
	cancel    context.CancelFunc
	cancelled bool
	finished  chan struct{}
}

type jobRegistry struct {
	mu      sync.Mutex
	jobs    map[string]*fileJob
	running int
}

var fileJobs = &jobRegistry{jobs: make(map[string]*fileJob)}

// jobProgress is handed to the operation body and is safe to call from any
// goroutine.
type jobProgress struct {
	job *fileJob
}

func (p *jobProgress) SetTotal(total int64) {
	p.job.mu.Lock()
	p.job.snap.Total = total
	p.job.snap.Updated = time.Now().Unix()
	p.job.mu.Unlock()
}

func (p *jobProgress) SetIndeterminate(v bool) {
	p.job.mu.Lock()
	p.job.snap.Indeterminate = v
	p.job.snap.Updated = time.Now().Unix()
	p.job.mu.Unlock()
}

// Add advances processed and bytes counters by one entry (and its size).
func (p *jobProgress) Add(bytes int64) {
	p.job.mu.Lock()
	p.job.snap.Processed++
	p.job.snap.Bytes += bytes
	p.job.snap.Updated = time.Now().Unix()
	p.job.mu.Unlock()
}

func (p *jobProgress) Set(processed, bytes int64) {
	p.job.mu.Lock()
	p.job.snap.Processed = processed
	p.job.snap.Bytes = bytes
	p.job.snap.Updated = time.Now().Unix()
	p.job.mu.Unlock()
}

func newJobID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// startJob registers and launches an operation. run must honour ctx; the
// registry supplies a cancelable context with a hard upper bound.
func (r *jobRegistry) startJob(owner, kind string, run func(ctx context.Context, p *jobProgress) (map[string]any, error)) (*fileJob, error) {
	id, err := newJobID()
	if err != nil {
		return nil, fmt.Errorf("generate job id: %w", err)
	}
	now := time.Now()
	r.mu.Lock()
	r.pruneLocked(now)
	if r.running >= jobMaxConcurrent {
		r.mu.Unlock()
		return nil, errTooManyJobs
	}
	ctx, cancel := context.WithTimeout(context.Background(), jobMaxRuntime)
	j := &fileJob{
		owner: owner,
		snap: jobSnapshot{
			ID:      id,
			Kind:    kind,
			State:   jobStateRunning,
			Started: now.Unix(),
			Updated: now.Unix(),
		},
		cancel:   cancel,
		finished: make(chan struct{}),
	}
	r.jobs[id] = j
	r.running++
	r.mu.Unlock()

	go func() {
		defer close(j.finished)
		defer func() {
			cancel()
			r.mu.Lock()
			r.running--
			r.mu.Unlock()
		}()
		res, runErr := run(ctx, &jobProgress{job: j})
		j.mu.Lock()
		defer j.mu.Unlock()
		j.snap.Updated = time.Now().Unix()
		switch {
		case j.cancelled || ctx.Err() == context.Canceled:
			j.snap.State = jobStateCancelled
			j.snap.Error = "cancelled"
		case runErr != nil:
			j.snap.State = jobStateError
			j.snap.Error = runErr.Error()
		default:
			j.snap.State = jobStateDone
			j.snap.Result = res
			if j.snap.Total > 0 {
				j.snap.Processed = j.snap.Total
			}
		}
	}()
	return j, nil
}

func (r *jobRegistry) get(id, owner string) (*fileJob, bool) {
	r.mu.Lock()
	j := r.jobs[id]
	r.mu.Unlock()
	if j == nil || j.owner != owner {
		return nil, false
	}
	return j, true
}

// pruneLocked drops finished jobs past the retention window. Caller holds r.mu.
func (r *jobRegistry) pruneLocked(now time.Time) {
	for id, j := range r.jobs {
		j.mu.Lock()
		state := j.snap.State
		updated := time.Unix(j.snap.Updated, 0)
		hasResult := j.snap.Result != nil
		j.mu.Unlock()
		if state != jobStateRunning && now.Sub(updated) > jobRetention {
			_ = hasResult
			delete(r.jobs, id)
		}
	}
}

func (j *fileJob) snapshot() jobSnapshot {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.snap
}

func (j *fileJob) cancelJob() {
	j.mu.Lock()
	if j.snap.State == jobStateRunning {
		j.cancelled = true
	}
	cancel := j.cancel
	j.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}
