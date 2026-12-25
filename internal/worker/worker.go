// Package worker is the handler of horus worker: the loop of the one worker
// of the job queue. It joins the services internal/jobs, internal/generate
// and internal/speak. It takes the deliveries of the work queue jobs.comfyui
// into its image slots, and runs the plan of each job (generate.Check,
// CheckEdit or CheckMusic made it in the API process) with generate.Run,
// RunEdit or RunMusic. It takes the deliveries of
// the work queue jobs.speech into its speech slots, and runs the plan of each
// speech job (speak.Check made it) with speak.Run (ADR 0048).
//
//	slots      HORUS_WORKER_CONCURRENCY: the image jobs that run at the same time, and the prefetch of their Consume
//	speech     HORUS_SPEECH_CONCURRENCY: the speech jobs that run at the same time, and the prefetch of their Consume.
//	           Each speech slot has its own speech worker: it starts at the first job of the slot and runs
//	           until the worker stops. An image job and a speech job run at the same time
//	gate       no image job starts while ComfyUI does not answer, and no job starts while the worker has no
//	           worker lock; the queued jobs keep their place
//	consumer   jobs.Service.Handle: a run only after the move from queued to running (the idempotent consumer)
//	cancel     a cancel request of a running job ends its run (jobs.Service.Handle): the event, and the job store every 5 s
//	heartbeat  every 5 s: a check of the worker lock, then the row of this worker in horus.workers
//	lock       one worker: a second horus worker prints the first one and exits. When the session of the
//	           lock ends (a restart of horus-db), the worker takes the lock again every 2 s. When another
//	           worker took the lock in that time, this worker exits (ADR 0037)
//	sweep      every 30 s, and at each delivery: expired after the deadline, abandoned after 60 s with no waiter
//	retention  at the start and one time each day: delete the jobs that ended more than HORUS_JOB_RETENTION_DAYS ago
//
// The worker never starts ComfyUI (generate.Options.NoStart): the owner starts
// it. The worker saves backend_job_id before the wait (generate.Options.Submitted),
// and generate.Run writes the PNG as file.part, then renames it. The progress
// of a running job holds the step of the sampler node that ComfyUI reports
// (generate.Options.Step): value 9 of total 15. Without a step, the total is 0.
//
// The spec: docs/specs/2026-11-19-job-queue.md.
package worker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"sync"
	"sync/atomic"
	"time"

	"github.com/hieplam/horus/internal/generate"
	"github.com/hieplam/horus/internal/herr"
	"github.com/hieplam/horus/internal/jobdata"
	"github.com/hieplam/horus/internal/jobs"
	"github.com/hieplam/horus/internal/speak"
)

// The backend and the tool of the jobs that this worker runs.
const (
	Backend   = jobdata.BackendComfyUI
	ToolImage = jobdata.ToolImage
)

// The defaults of Config.
const (
	DefaultSlots       = 1
	DefaultRetention   = 30 * 24 * time.Hour
	DefaultHeartbeat   = 5 * time.Second
	DefaultSweep       = 30 * time.Second
	DefaultDeleteEvery = 24 * time.Hour
	DefaultComfyPoll   = 2 * time.Second
	DefaultLockRetry   = 2 * time.Second
)

// lockTimeout is the longest time of one check of the worker lock, and of one
// try to take the lock again.
const lockTimeout = 5 * time.Second

// Config holds the settings of one worker process. A zero field gets its
// default.
type Config struct {
	// ID is the id of this worker process. Each start gets a new id, so that a
	// job of an earlier process is a job of a worker that is gone.
	ID      string
	Host    string
	PID     int
	Version string
	// Slots is HORUS_WORKER_CONCURRENCY: the image jobs of jobs.comfyui that
	// run at the same time. Default 1.
	Slots int
	// SpeechSlots is HORUS_SPEECH_CONCURRENCY: the speech jobs of jobs.speech
	// that run at the same time. Default 1.
	SpeechSlots int
	// Speech makes the speak service of one speech slot: each slot has its
	// own speech worker. Run calls it one time for each slot. nil: the worker
	// consumes no speech job.
	Speech func() *speak.Service
	// Retention is HORUS_JOB_RETENTION_DAYS as a duration. Default 30 days.
	Retention time.Duration
	// Heartbeat is how often the worker checks its worker lock and writes its
	// row. Default 5 s.
	Heartbeat time.Duration
	// Sweep is how often the worker sweeps the job store. Default 30 s.
	Sweep time.Duration
	// DeleteEvery is how often the worker deletes the old jobs. Default 24 h.
	DeleteEvery time.Duration
	// ComfyPoll is how often the gate asks ComfyUI again while it does not
	// answer. Default 2 s.
	ComfyPoll time.Duration
	// LockRetry is how often the worker tries to take the worker lock again
	// after the session of its lock ended. Default 2 s.
	LockRetry time.Duration
	// Log gets one line for each start, each delivery, each change of the
	// gate and of the worker lock, and each failed step. nil: no log.
	Log io.Writer
}

func (c Config) withDefaults() Config {
	if c.Slots <= 0 {
		c.Slots = DefaultSlots
	}
	if c.SpeechSlots <= 0 {
		c.SpeechSlots = DefaultSlots
	}
	if c.Retention <= 0 {
		c.Retention = DefaultRetention
	}
	if c.Heartbeat <= 0 {
		c.Heartbeat = DefaultHeartbeat
	}
	if c.Sweep <= 0 {
		c.Sweep = DefaultSweep
	}
	if c.DeleteEvery <= 0 {
		c.DeleteEvery = DefaultDeleteEvery
	}
	if c.ComfyPoll <= 0 {
		c.ComfyPoll = DefaultComfyPoll
	}
	if c.LockRetry <= 0 {
		c.LockRetry = DefaultLockRetry
	}
	if c.Log == nil {
		c.Log = io.Discard
	}
	return c
}

// LockedError is the error of Run when another worker holds the worker lock:
// at the start, or when this worker takes the lock again after its session
// ended. First is the worker row with the newest heartbeat, or nil.
type LockedError struct {
	First *jobdata.Worker
}

func (e *LockedError) Error() string {
	if e.First == nil {
		return "another horus worker holds the worker lock, and it wrote no heartbeat yet"
	}
	w := e.First
	return fmt.Sprintf("another horus worker runs: id %s, host %s, pid %d, version %s, %s, started at %s, last heartbeat at %s",
		w.ID, w.Host, w.PID, w.Version, jobdata.SlotsText(w.Slots, w.SpeechSlots), w.StartedAt.UTC().Format(time.RFC3339), w.HeartbeatAt.UTC().Format(time.RFC3339))
}

// loop is one run of the worker.
type loop struct {
	cfg  Config
	jobs *jobs.Service
	gen  *generate.Service
	// speech holds the speech slots, or nil when Config.Speech is nil.
	speech *speechSlots

	// rowMu guards row: the heartbeat reads it while the jobs change
	// LoadedResourceKey.
	rowMu sync.Mutex
	row   jobdata.Worker

	// lock is the worker lock of this worker. Only the goroutine of the
	// heartbeat changes it, and Run releases it after that goroutine ends.
	lock jobdata.Lock
	// fail stops Run with its cause: a *LockedError when another worker took
	// the lock.
	fail context.CancelCauseFunc

	logMu    sync.Mutex
	down     atomic.Bool // the gate saw ComfyUI not answer, and logged it
	noLock   atomic.Bool // the session of the lock ended, and the worker does not hold the lock again yet
	lockWait atomic.Bool // the gate holds a delivery because of noLock, and logged it
}

func (l *loop) logf(format string, args ...any) {
	l.logMu.Lock()
	defer l.logMu.Unlock()
	fmt.Fprintf(l.cfg.Log, "horus worker: "+format+"\n", args...)
}

// Run is the loop of horus worker. It takes the worker lock, writes the
// heartbeat, sweeps, deletes the old jobs, and consumes the work queue
// jobs.comfyui, and jobs.speech when Config.Speech is set, until ctx ends.
// Then it ends the speech worker of each speech slot, and returns nil. A
// worker lock that another
// worker holds gives a *LockedError at once. At each heartbeat, Run checks the
// lock, and takes it again when its session ended (keepLock). When another
// worker took the lock in that time, Run stops its jobs and gives a
// *LockedError.
func Run(ctx context.Context, cfg Config, j *jobs.Service, g *generate.Service) error {
	cfg = cfg.withDefaults()
	l := &loop{cfg: cfg, jobs: j, gen: g}
	lock, err := j.WorkerLock(ctx)
	if errors.Is(err, jobdata.ErrWorkerLocked) {
		return l.locked(ctx)
	}
	if err != nil {
		return err
	}
	l.lock = lock
	defer func() { l.lock.Release() }()

	l.row = jobdata.Worker{ID: cfg.ID, Host: cfg.Host, PID: cfg.PID, Version: cfg.Version, Slots: cfg.Slots, StartedAt: time.Now()}
	if cfg.Speech != nil {
		l.row.SpeechSlots = cfg.SpeechSlots
	}
	if err := j.Heartbeat(ctx, l.row); err != nil { // no other goroutine runs yet
		return err
	}
	l.logf("started: id %s, %s, work queue %s", cfg.ID, jobdata.SlotsText(l.row.Slots, l.row.SpeechSlots), jobs.WorkQueue(Backend))
	if cfg.Speech != nil {
		l.logf("speech: %s, work queue %s", jobdata.SlotCount(cfg.SpeechSlots, "speech"), jobs.WorkQueue(jobdata.BackendSpeech))
	}
	l.sweep(ctx)
	l.deleteOld(ctx)

	rctx, fail := context.WithCancelCause(ctx)
	defer fail(nil)
	l.fail = fail
	bctx, stop := context.WithCancel(rctx)
	var wg sync.WaitGroup
	every := func(d time.Duration, f func(context.Context)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			t := time.NewTicker(d)
			defer t.Stop()
			for {
				select {
				case <-bctx.Done():
					return
				case <-t.C:
					f(bctx)
				}
			}
		}()
	}
	every(cfg.Heartbeat, l.heartbeat)
	every(cfg.Sweep, l.sweep)
	every(cfg.DeleteEvery, l.deleteOld)

	consumers := []jobs.Consumer{{
		WorkerID: cfg.ID,
		Queue:    jobs.WorkQueue(Backend),
		Slots:    cfg.Slots,
		Run:      l.run,
		Ready:    l.ready,
		Done:     l.done,
	}}
	if cfg.Speech != nil {
		l.speech = newSpeechSlots(cfg.SpeechSlots, cfg.Speech)
		defer l.speech.close()
		consumers = append(consumers, jobs.Consumer{
			WorkerID: cfg.ID,
			Queue:    jobs.WorkQueue(jobdata.BackendSpeech),
			Slots:    cfg.SpeechSlots,
			Run:      l.runSpeech,
			Ready:    l.holdsLock,
			Done:     l.done,
		})
	}
	err = consumeAll(rctx, j, consumers)
	stop()
	wg.Wait()
	var le *LockedError
	if cause := context.Cause(rctx); errors.As(cause, &le) {
		l.logf("stopped: id %s: %v", cfg.ID, cause)
		return cause
	}
	if ctx.Err() != nil {
		l.logf("stopped: id %s", cfg.ID)
		return nil
	}
	return err
}

// locked gives the *LockedError of a worker lock that another worker holds,
// with the worker row of the newest heartbeat. The row of this worker is not
// the other worker: then First is nil.
func (l *loop) locked(ctx context.Context) error {
	sum, err := l.jobs.Summary(ctx, time.Time{})
	if err != nil {
		return errors.Join(&LockedError{}, err)
	}
	if sum.Worker != nil && sum.Worker.ID == l.cfg.ID {
		return &LockedError{}
	}
	return &LockedError{First: sum.Worker}
}

// heartbeat checks the worker lock, then writes the row of this worker with
// the time now. A worker without the lock writes no row.
func (l *loop) heartbeat(ctx context.Context) {
	if !l.keepLock(ctx) {
		return
	}
	l.beat(ctx)
}

// beat writes the row of this worker, with the resource key of the last job
// that ran on ComfyUI.
func (l *loop) beat(ctx context.Context) {
	l.rowMu.Lock()
	row := l.row
	l.rowMu.Unlock()
	if err := l.jobs.Heartbeat(ctx, row); err != nil && ctx.Err() == nil {
		l.logf("the heartbeat failed: %v", err)
	}
}

// loaded records that a job with the resource key key ran on ComfyUI: ComfyUI
// holds the model files of that key in memory now. The next heartbeat writes
// it to loaded_resource_key. A job without a key changes nothing.
func (l *loop) loaded(key string) {
	if key == "" {
		return
	}
	l.rowMu.Lock()
	l.row.LoadedResourceKey = key
	l.rowMu.Unlock()
}

// keepLock gives true while this worker holds the worker lock. When the
// session of the lock ended (a restart of horus-db), the gate takes no new
// delivery, and keepLock takes the lock again on a new session: at once, then
// every Config.LockRetry. When another worker holds the lock, keepLock stops
// Run with a *LockedError. It gives false when ctx ends or Run stops.
func (l *loop) keepLock(ctx context.Context) bool {
	cctx, cancel := context.WithTimeout(ctx, lockTimeout)
	err := l.lock.Check(cctx)
	cancel()
	if err == nil {
		return true
	}
	if ctx.Err() != nil {
		return false
	}
	lost := time.Now()
	l.noLock.Store(true)
	l.logf("the worker lock is lost: %v: the worker takes no delivery until it holds the lock again", err)
	l.lock.Release()
	logged := false
	for {
		tctx, cancel := context.WithTimeout(ctx, lockTimeout)
		lock, err := l.jobs.WorkerLock(tctx)
		cancel()
		switch {
		case err == nil:
			l.lock = lock
			l.noLock.Store(false)
			l.lockWait.Store(false)
			l.logf("the worker holds the worker lock again, %s after the lock was lost", time.Since(lost).Round(time.Millisecond))
			return true
		case errors.Is(err, jobdata.ErrWorkerLocked):
			l.fail(l.locked(ctx))
			return false
		case ctx.Err() != nil:
			return false
		case !logged:
			l.logf("the worker cannot take the worker lock again: %v: it tries again every %s", err, l.cfg.LockRetry)
			logged = true
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(l.cfg.LockRetry):
		}
	}
}

// sweep moves the queued jobs after their deadline and the queued jobs with
// no waiter to their end state.
func (l *loop) sweep(ctx context.Context) {
	expired, abandoned, err := l.jobs.Sweep(ctx)
	switch {
	case err != nil && ctx.Err() == nil:
		l.logf("the sweep failed: %v", err)
	case expired+abandoned > 0:
		l.logf("the sweep: %d expired, %d abandoned", expired, abandoned)
	}
}

// deleteOld deletes the jobs that ended more than Config.Retention ago.
func (l *loop) deleteOld(ctx context.Context) {
	// An input image of edit_image goes with the jobs of its age (ADR 0061).
	if n, err := generate.DeleteOldInputs(l.cfg.Retention, time.Now()); err != nil {
		l.logf("the deletion of old input images failed: %v", err)
	} else if n > 0 {
		l.logf("deleted %d input images that are older than %s", n, l.cfg.Retention)
	}
	n, err := l.jobs.DeleteOld(ctx, l.cfg.Retention)
	switch {
	case err != nil && ctx.Err() == nil:
		l.logf("the deletion of old jobs failed: %v", err)
	case n > 0:
		l.logf("deleted %d jobs that ended more than %s ago", n, l.cfg.Retention)
	}
}

// ready is the gate: it returns when this worker holds the worker lock and
// ComfyUI answers, or with the error of ctx. While the worker has no lock or
// ComfyUI does not answer, no delivery starts, so each queued job keeps its
// place.
func (l *loop) ready(ctx context.Context) error {
	for {
		if l.noLock.Load() {
			if l.lockWait.CompareAndSwap(false, true) {
				l.logf("a delivery waits until the worker holds the worker lock again")
			}
		} else {
			up, err := l.gen.Running(ctx)
			if err == nil && up {
				if l.down.CompareAndSwap(true, false) {
					l.logf("ComfyUI answers again: the worker takes deliveries")
				}
				return nil
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if l.down.CompareAndSwap(false, true) {
				l.logf("ComfyUI does not answer: the worker takes no delivery until it answers")
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(l.cfg.ComfyPoll):
		}
	}
}

// holdsLock is the gate of the speech jobs: it returns when this worker holds
// the worker lock, or with the error of ctx. The speech worker runs in the
// process of the worker, so ComfyUI does not hold a speech job.
func (l *loop) holdsLock(ctx context.Context) error {
	for l.noLock.Load() {
		if l.lockWait.CompareAndSwap(false, true) {
			l.logf("a delivery waits until the worker holds the worker lock again")
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(l.cfg.ComfyPoll):
		}
	}
	return nil
}

// consumeAll runs one consumer for each work queue until ctx ends. When a
// consumer ends with an error first, consumeAll stops the other consumers and
// gives that error.
func consumeAll(ctx context.Context, j *jobs.Service, cs []jobs.Consumer) error {
	cctx, end := context.WithCancel(ctx)
	defer end()
	errs := make(chan error, len(cs))
	for _, c := range cs {
		go func() { errs <- j.Consume(cctx, c) }()
	}
	var first error
	for range cs {
		if err := <-errs; first == nil {
			first = err
		}
		end()
	}
	return first
}

// speechSlots are the speech slots of the worker. Each slot is a speak service
// with its own speech worker: the service starts the speech worker at the
// first job of the slot and keeps it for the next jobs. A run takes a free
// slot and gives it back at its end. The slot that ended a job last is taken
// first, so one job at a time keeps one speech worker busy and starts no
// second one.
type speechSlots struct {
	tokens chan struct{} // one token for each free slot
	mu     sync.Mutex
	free   []*speak.Service // the free slots: the last one ended a job last
	all    []*speak.Service
}

func newSpeechSlots(n int, newSlot func() *speak.Service) *speechSlots {
	s := &speechSlots{tokens: make(chan struct{}, n)}
	for range n {
		sp := newSlot()
		s.all = append(s.all, sp)
		s.free = append(s.free, sp)
		s.tokens <- struct{}{}
	}
	return s
}

// take gives a free slot, and waits for one, or gives the error of ctx.
func (s *speechSlots) take(ctx context.Context) (*speak.Service, error) {
	select {
	case <-s.tokens:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	sp := s.free[len(s.free)-1]
	s.free = s.free[:len(s.free)-1]
	return sp, nil
}

// put gives the slot back.
func (s *speechSlots) put(sp *speak.Service) {
	s.mu.Lock()
	s.free = append(s.free, sp)
	s.mu.Unlock()
	s.tokens <- struct{}{}
}

// close ends the speech worker of each slot. Run calls it after each
// consumer ended, so no job runs.
func (s *speechSlots) close() {
	for _, sp := range s.all {
		_ = sp.Close()
	}
}

// runSpeech runs one speech job: the plan of its payload, in a free speech
// slot (speak.Service.Run). The progress reports of the speak service go to
// the job row. HORUS_GENERATE_TIMEOUT limits the run. When the run ends before
// the answer of the speech worker (a cancel, the time limit), the speak
// service leaves no file of the run at the path of the plan.
func (l *loop) runSpeech(ctx context.Context, j jobdata.Job, progress func(jobdata.Progress)) (json.RawMessage, error) {
	if j.Tool != jobdata.ToolSpeech {
		return nil, herr.New("INTERNAL", "the worker has no speech run for the tool "+j.Tool, map[string]any{"job_id": j.ID, "tool": j.Tool})
	}
	var p speak.Plan
	if err := json.Unmarshal(j.Payload, &p); err != nil || p.Workflow == "" || p.Path == "" {
		return nil, herr.New("INTERNAL", "the payload of the job is not a plan of generate_speech", map[string]any{"job_id": j.ID})
	}
	sp, err := l.speech.take(ctx)
	if err != nil {
		return nil, err
	}
	defer l.speech.put(sp)
	res, err := sp.Run(ctx, p, speak.Options{
		Report: func(_ context.Context, value, total float64, message string) {
			progress(jobdata.Progress{Value: value, Total: total, Message: speakingText(value, message == speak.StartText)})
		},
	})
	if err != nil {
		return nil, notInstalledInStack(err)
	}
	return json.Marshal(res)
}

// speakingText is the progress text of a running speech job: "speaking, 3 s"
// with the seconds since the start of the run. starting: the run starts the
// speech worker of its slot, and the text says so.
func speakingText(seconds float64, starting bool) string {
	text := fmt.Sprintf("speaking, %d s", int64(math.Round(seconds)))
	if starting {
		text += ", starting the speech worker: the first job of a speech slot loads the models (5 to 20 s)"
	}
	return text
}

// notInstalledInStack gives the error of a speech job whose speech setup
// misses parts (the speech venv, a program or a model file):
// BACKEND_NOT_INSTALLED, as for an image in the stack, so that the caller
// gets install_workflow in next_step and the user does the setup (the spec
// of speech in the stack). The message and the details stay. Each other
// error keeps its code.
func notInstalledInStack(err error) error {
	var he *herr.Error
	if !errors.As(err, &he) || he.Code != "WORKFLOW_NOT_INSTALLED" {
		return err
	}
	return herr.New("BACKEND_NOT_INSTALLED", he.Message, he.Details)
}

// runOf gives the run of the plan of the job j on ComfyUI, for the tool of the
// job.
func (l *loop) runOf(j jobdata.Job) (func(context.Context, generate.Options) (any, error), error) {
	bad := herr.New("INTERNAL", "the payload of the job is not a plan of "+j.Tool, map[string]any{"job_id": j.ID})
	switch j.Tool {
	case ToolImage:
		var p generate.Plan
		if err := json.Unmarshal(j.Payload, &p); err != nil || p.Workflow == "" {
			return nil, bad
		}
		return func(ctx context.Context, o generate.Options) (any, error) { return l.gen.Run(ctx, p, o) }, nil
	case jobdata.ToolEdit:
		var p generate.EditPlan
		if err := json.Unmarshal(j.Payload, &p); err != nil || p.Workflow == "" || p.Image == "" {
			return nil, bad
		}
		return func(ctx context.Context, o generate.Options) (any, error) { return l.gen.RunEdit(ctx, p, o) }, nil
	case jobdata.ToolMusic:
		var p generate.MusicPlan
		if err := json.Unmarshal(j.Payload, &p); err != nil || p.Workflow == "" || p.Path == "" {
			return nil, bad
		}
		return func(ctx context.Context, o generate.Options) (any, error) { return l.gen.RunMusic(ctx, p, o) }, nil
	}
	return nil, herr.New("INTERNAL", "the worker has no run for the tool "+j.Tool, map[string]any{"job_id": j.ID, "tool": j.Tool})
}

// run runs one job: the plan of its payload, on ComfyUI.
func (l *loop) run(ctx context.Context, j jobdata.Job, progress func(jobdata.Progress)) (json.RawMessage, error) {
	runPlan, err := l.runOf(j)
	if err != nil {
		return nil, err
	}
	// The step of the sampler node that ComfyUI reports: steps 0 means not
	// known. Step and Report come from one goroutine.
	var step, steps float64
	o := generate.Options{
		NoStart: true,
		Step:    func(_ context.Context, value, total float64) { step, steps = value, total },
		Report: func(_ context.Context, value, total float64, message string) {
			if steps > 0 {
				// The job row holds the step, so that the Horus UI shows
				// "step 9 of 15" and its bar.
				value, total = step, steps
			}
			progress(jobdata.Progress{Value: value, Total: total, Message: message})
		},
		Submitted: func(ctx context.Context, backendJobID string) {
			l.loaded(j.ResourceKey)
			if err := l.jobs.Submitted(ctx, j.ID, backendJobID); err != nil && ctx.Err() == nil {
				l.logf("the job %s: save backend_job_id %s: %v", j.ID, backendJobID, err)
			}
		},
	}
	res, err := runPlan(ctx, o)
	if err != nil {
		return nil, err
	}
	// Show the loaded models at once, not at the next heartbeat. A worker
	// without the lock writes no row.
	if !l.noLock.Load() {
		l.beat(ctx)
	}
	return json.Marshal(res)
}

// done logs the outcome of one delivery.
func (l *loop) done(m jobdata.Message, o jobs.Outcome, err error) {
	if err != nil {
		l.logf("the job %s: %s: %v", m.JobID, o, err)
		return
	}
	l.logf("the job %s: %s", m.JobID, o)
}
