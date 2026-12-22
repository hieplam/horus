// Tests of the speech slots of the worker (ADR 0048), with the in-memory
// broker and job store, the real services internal/jobs, internal/generate
// and internal/speak, the fake ComfyUI of fake_test.go and the fake speech
// worker of this file. The same worker with the adapter internal/speechworker
// and the fake speech worker program (internal/speechworker/fakeworker), on
// the Postgres job store and broker, is tested in cmd/horus
// (speech_worker_test.go).
package worker_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hieplam/horus/internal/herr"
	"github.com/hieplam/horus/internal/jobdata"
	"github.com/hieplam/horus/internal/settings"
	"github.com/hieplam/horus/internal/speak"
	"github.com/hieplam/horus/internal/speechsetup"
	"github.com/hieplam/horus/internal/worker"
)

// speechText is the text of the speech jobs of the tests.
const speechText = "Xin chào các bạn, đây là một câu thử."

// speechFarm holds the fake speech workers of all the speech slots. It
// counts the starts of a speech worker process, and the speak requests that
// run at the same time.
type speechFarm struct {
	mu       sync.Mutex
	hold     bool          // a request writes its file, then waits for release or the end of its context
	released chan struct{} // closed by release
	starts   int           // the speech worker processes that started
	active   int           // the requests that run now
	most     int           // the most requests that ran at one time
	held     int           // the requests in the mode hold that wait now
	services int           // the speak services that the worker made: one for each speech slot
	fail     error         // not nil: each request answers this error and writes no file
}

func newFarm() *speechFarm { return &speechFarm{released: make(chan struct{})} }

// service makes the speak service of one speech slot, with its own fake
// speech worker. The worker gets it as Config.Speech.
func (f *speechFarm) service() *speak.Service {
	f.mu.Lock()
	f.services++
	f.mu.Unlock()
	return speak.New(func(speechsetup.Place) speak.Worker { return &fakeSpeech{farm: f} }, allPrograms{})
}

func (f *speechFarm) setHold(hold bool) { f.mu.Lock(); f.hold = hold; f.mu.Unlock() }

// release lets each held request answer.
func (f *speechFarm) release() { close(f.released) }

func (f *speechFarm) counts() (starts, active, most, held, services int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.starts, f.active, f.most, f.held, f.services
}

// fakeSpeech is the speech worker of one speech slot, in the test process.
// It answers like the fake speech worker program, without a process: a
// handler test does not import an adapter (go test ./internal/archtest). It
// writes a short WAV file at the out path and answers with the text as the
// transcript. In the mode hold, it writes the file and then waits, as the
// real worker writes the file and then reads it back. When the context of a
// request ends before the answer, the process ends, as the adapter kills it.
type fakeSpeech struct {
	farm    *speechFarm
	mu      sync.Mutex
	running bool
}

func (w *fakeSpeech) Speak(ctx context.Context, t speak.Text) (speak.Speech, error) {
	w.mu.Lock()
	started := !w.running
	w.running = true
	w.mu.Unlock()
	f := w.farm
	f.mu.Lock()
	if started {
		f.starts++
	}
	f.active++
	f.most = max(f.most, f.active)
	hold, fail := f.hold, f.fail
	f.mu.Unlock()
	defer func() { f.mu.Lock(); f.active--; f.mu.Unlock() }()
	if fail != nil {
		return speak.Speech{}, fail
	}

	if err := os.MkdirAll(filepath.Dir(t.Out), 0o755); err != nil {
		return speak.Speech{}, err
	}
	data := []byte("RIFF....WAVEfmt fake speech")
	if err := os.WriteFile(t.Out, data, 0o644); err != nil {
		return speak.Speech{}, err
	}
	if hold {
		f.mu.Lock()
		f.held++
		f.mu.Unlock()
		select {
		case <-f.released:
		case <-ctx.Done():
		}
		f.mu.Lock()
		f.held--
		f.mu.Unlock()
		if ctx.Err() != nil {
			w.mu.Lock()
			w.running = false
			w.mu.Unlock()
			return speak.Speech{}, ctx.Err()
		}
	}
	return speak.Speech{Path: t.Out, Bytes: int64(len(data)), Format: t.Format, AudioSeconds: 0.5, Transcript: t.Text, Started: started}, nil
}

func (w *fakeSpeech) Running() bool { w.mu.Lock(); defer w.mu.Unlock(); return w.running }

func (w *fakeSpeech) Close() error { w.mu.Lock(); defer w.mu.Unlock(); w.running = false; return nil }

// allPrograms finds each program: ffmpeg and ffprobe are there.
type allPrograms struct{}

func (allPrograms) LookPath(name string) (string, error) { return "/bin/" + name, nil }

// speechEnv gives the test a workflows folder with the image workflow
// it-illustration and the stand-in speech workflow (no model file), and a
// speech folder with the Python of the speech venv. It gives the farm of the
// fake speech workers.
func speechEnv(t *testing.T) *speechFarm {
	t.Helper()
	root := t.TempDir()
	flows := filepath.Join(root, "workflows")
	src := filepath.Join("..", "..", "workflows", "it-illustration")
	entries, err := os.ReadDir(src)
	if err != nil {
		t.Fatal(err)
	}
	copyFile := func(from, to string) {
		t.Helper()
		data, err := os.ReadFile(from)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(to, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, e := range entries {
		if e.Type().IsRegular() {
			copyFile(filepath.Join(src, e.Name()), filepath.Join(flows, "it-illustration", e.Name()))
		}
	}
	copyFile(filepath.Join("..", "..", "internal", "catalog", "testdata", "stand-in-speech", "manifest.json"),
		filepath.Join(flows, "stand-in-speech", "manifest.json"))
	place := speechsetup.At(filepath.Join(root, "speech"))
	if err := os.MkdirAll(filepath.Dir(place.Python), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(place.Python, []byte("python"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HORUS_WORKFLOWS_DIR", flows)
	t.Setenv("HORUS_SPEECH_DIR", place.Dir)
	settings.Reset()
	return newFarm()
}

// submitSpeech checks a speech request with the speak service, as an API
// process does, and submits its speech job to jobs.speech. out, when it is
// not "", replaces the path of the plan: the caller gives no path (ADR 0054),
// so a test sets the path that the plan would have.
func (e *env) submitSpeech(t *testing.T, f *speechFarm, out string) (jobdata.Job, speak.Plan) {
	t.Helper()
	p, err := speak.New(nil, allPrograms{}).Check(speak.Request{Workflow: "stand-in-speech", Text: speechText})
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if out != "" {
		p.Path = out
	}
	raw, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	j, err := e.jobs.Submit(context.Background(), jobdata.Job{Tool: jobdata.ToolSpeech, Workflow: p.Workflow,
		Backend: jobdata.BackendSpeech, Payload: raw, Caller: "test"})
	if err != nil {
		t.Fatalf("Submit: %v", err)
	}
	if j.WorkQueue != "jobs.speech" {
		t.Fatalf("the work queue of the speech job: %q, want jobs.speech", j.WorkQueue)
	}
	return j, p
}

// speechConfig is a worker with 1 image slot and n speech slots on the farm f.
func (e *env) speechConfig(f *speechFarm, n int) worker.Config {
	c := e.config("worker-1", 1, nil)
	c.SpeechSlots = n
	c.Speech = f.service
	return c
}

// endedWithin waits until the job ends, for at most d, and gives its state.
func (e *env) endedWithin(t *testing.T, id string, d time.Duration) jobdata.State {
	t.Helper()
	deadline := time.Now().Add(d)
	for {
		if s := e.state(t, id); s.Ended() || time.Now().After(deadline) {
			return s
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// TestSpeechBesideImage is the unit level of the goal row
// speech-beside-image: an image job holds the only image slot in ComfyUI,
// and a speech job still runs and succeeds while the image job runs. The
// speech job gets its own speech slot (HORUS_SPEECH_CONCURRENCY), not the
// image slot (HORUS_WORKER_CONCURRENCY).
func TestSpeechBesideImage(t *testing.T) {
	e := setup(t, options{})
	farm := speechEnv(t)
	e.fake.setMode(modeHold)
	img, _ := e.submit(t, 1)
	e.start(t, e.speechConfig(farm, 1))
	waitFor(t, "the image job holds the only image slot", func() bool {
		return len(e.fake.held()) == 1 && e.state(t, img.ID) == jobdata.Running
	})

	sp, plan := e.submitSpeech(t, farm, "")
	state := e.endedWithin(t, sp.ID, 5*time.Second)
	imageState := e.state(t, img.ID)
	ran := 0
	if state == jobdata.Succeeded && imageState == jobdata.Running {
		ran = 1
	}
	t.Logf("speech-beside-image: speech jobs that the worker ran while an image job ran: %d (the speech job %s, the image job %s)", ran, state, imageState)
	if state != jobdata.Succeeded {
		t.Fatalf("the speech job is %s 5 s after its submit while the image job holds the image slot, want succeeded", state)
	}
	if imageState != jobdata.Running {
		t.Fatalf("the image job is %s, want running: the speech job must end while the image job runs", imageState)
	}
	j := e.get(t, sp.ID)
	var res speak.Result
	if err := json.Unmarshal(j.Result, &res); err != nil {
		t.Fatalf("the result of the speech job %s: %v", j.Result, err)
	}
	if res.Path != plan.Path || res.Transcript != speechText || res.Voice != "alpha" || res.Format != "wav" || !res.StartedWorker || res.Bytes == 0 {
		t.Errorf("the result of the speech job: %+v, want the path of the plan %s, the text as the transcript, and started_worker", res, plan.Path)
	}
	if _, err := os.Stat(plan.Path); err != nil {
		t.Errorf("no audio file at %s: %v", plan.Path, err)
	}
	if j.WorkerID != "worker-1" || j.Attempt != 1 || count(e.store.Events(sp.ID), "job.succeeded") != 1 {
		t.Errorf("the speech job: worker %q, attempt %d, events %v", j.WorkerID, j.Attempt, e.store.Events(sp.ID))
	}
	e.fake.release()
	waitFor(t, "the image job succeeded", func() bool { return e.state(t, img.ID) == jobdata.Succeeded })
}

// TestTwoSpeechJobsInOneSpeechSlot: with HORUS_SPEECH_CONCURRENCY=1, two
// speech jobs run one after the other, and they start one speech worker: the
// slot keeps its speech worker for the next job.
func TestTwoSpeechJobsInOneSpeechSlot(t *testing.T) {
	e := setup(t, options{})
	farm := speechEnv(t)
	farm.setHold(true)
	a, _ := e.submitSpeech(t, farm, "")
	b, _ := e.submitSpeech(t, farm, "")
	e.start(t, e.speechConfig(farm, 1))
	waitFor(t, "one speech job runs", func() bool { _, _, _, held, _ := farm.counts(); return held == 1 })
	// A worker that runs the second job in this time has more than 1 speech slot.
	time.Sleep(100 * time.Millisecond)
	if _, active, _, _, _ := farm.counts(); active != 1 {
		t.Fatalf("%d speech jobs run at the same time with 1 speech slot, want 1", active)
	}
	if sa, sb := e.state(t, a.ID), e.state(t, b.ID); sa != jobdata.Running || sb != jobdata.Queued {
		t.Fatalf("the speech jobs: %s and %s, want running and queued", sa, sb)
	}
	farm.release()
	waitFor(t, "the 2 speech jobs succeeded", func() bool {
		return e.state(t, a.ID) == jobdata.Succeeded && e.state(t, b.ID) == jobdata.Succeeded
	})
	starts, _, most, _, services := farm.counts()
	var first, second speak.Result
	_ = json.Unmarshal(e.get(t, a.ID).Result, &first)
	_ = json.Unmarshal(e.get(t, b.ID).Result, &second)
	t.Logf("speech-slots: HORUS_SPEECH_CONCURRENCY=1: %d speech worker started, most speech jobs at one time %d, %d speak services", starts, most, services)
	if starts != 1 || most != 1 || services != 1 {
		t.Errorf("%d speech workers started, %d jobs at one time, %d speak services; want 1, 1 and 1", starts, most, services)
	}
	if !first.StartedWorker || second.StartedWorker {
		t.Errorf("started_worker %v then %v, want true then false", first.StartedWorker, second.StartedWorker)
	}
	if p := e.broker.prefetches(); !containsAll(p, 1, 1) {
		t.Errorf("the prefetch of each Consume: %v, want 1 for jobs.comfyui and 1 for jobs.speech", p)
	}
}

// TestEachSpeechSlotHasItsOwnSpeechWorker: with HORUS_SPEECH_CONCURRENCY=2,
// two speech jobs run at the same time, each with its own speech worker, and
// a third job waits.
func TestEachSpeechSlotHasItsOwnSpeechWorker(t *testing.T) {
	e := setup(t, options{})
	farm := speechEnv(t)
	farm.setHold(true)
	var ids []string
	for range 3 {
		j, _ := e.submitSpeech(t, farm, "")
		ids = append(ids, j.ID)
	}
	e.start(t, e.speechConfig(farm, 2))
	waitFor(t, "two speech jobs run", func() bool { _, _, _, held, _ := farm.counts(); return held == 2 })
	time.Sleep(100 * time.Millisecond)
	if _, active, _, _, _ := farm.counts(); active != 2 {
		t.Fatalf("%d speech jobs run at the same time with 2 speech slots, want 2", active)
	}
	farm.release()
	waitFor(t, "the 3 speech jobs succeeded", func() bool {
		for _, id := range ids {
			if e.state(t, id) != jobdata.Succeeded {
				return false
			}
		}
		return true
	})
	starts, _, most, _, services := farm.counts()
	t.Logf("speech-slots: HORUS_SPEECH_CONCURRENCY=2: %d speech workers started, most speech jobs at one time %d, %d speak services", starts, most, services)
	if starts != 2 || most != 2 || services != 2 {
		t.Errorf("%d speech workers started, %d jobs at one time, %d speak services; want 2, 2 and 2", starts, most, services)
	}
}

// TestCancelOfARunningSpeechJob: a cancel of a running speech job ends the
// run. The job becomes cancelled, the delivery gets its ack, and no file
// stays at the path of the job, though the speech worker wrote it before the
// cancel. The next speech job starts a new speech worker in the slot.
func TestCancelOfARunningSpeechJob(t *testing.T) {
	e := setup(t, options{})
	farm := speechEnv(t)
	farm.setHold(true)
	j, plan := e.submitSpeech(t, farm, "")
	stop := e.start(t, e.speechConfig(farm, 1))
	waitFor(t, "the speech worker wrote the file and holds the job", func() bool { _, _, _, held, _ := farm.counts(); return held == 1 })
	if _, err := os.Stat(plan.Path); err != nil {
		t.Fatalf("the fake speech worker wrote no file before the cancel: %v", err)
	}
	st, err := e.jobs.Cancel(context.Background(), j.ID)
	if err != nil || st != jobdata.Running {
		t.Fatalf("Cancel: state %s, error %v, want running and no error", st, err)
	}
	waitFor(t, "the speech job is cancelled", func() bool { return e.state(t, j.ID) == jobdata.Cancelled })
	waitFor(t, "the ack of the delivery", func() bool { return e.broker.acks.Load() == 1 })
	if _, err := os.Stat(plan.Path); !os.IsNotExist(err) {
		t.Errorf("a file is at %s after the cancel (%v), want no file", plan.Path, err)
	}
	if ev := e.store.Events(j.ID); count(ev, "job.cancelled") != 1 || count(ev, "job.succeeded") != 0 {
		t.Errorf("events %v, want one job.cancelled and no job.succeeded", ev)
	}

	farm.setHold(false)
	next, nextPlan := e.submitSpeech(t, farm, "")
	waitFor(t, "the next speech job succeeded", func() bool { return e.state(t, next.ID) == jobdata.Succeeded })
	var res speak.Result
	_ = json.Unmarshal(e.get(t, next.ID).Result, &res)
	if _, err := os.Stat(nextPlan.Path); err != nil || !res.StartedWorker {
		t.Errorf("the next speech job: file %v, started_worker %v; want a file and a new speech worker", err, res.StartedWorker)
	}
	if err := stop(); err != nil {
		t.Fatalf("the worker: %v", err)
	}
}

// TestCancelKeepsAFileOfBefore: a cancelled speech job keeps the file that
// was at its path before the run, when the speech worker had not replaced it
// yet.
func TestCancelKeepsAFileOfBefore(t *testing.T) {
	e := setup(t, options{})
	farm := speechEnv(t)
	out := filepath.Join(t.TempDir(), "keep.wav")
	if err := os.WriteFile(out, []byte("the file of before"), 0o644); err != nil {
		t.Fatal(err)
	}
	p, err := speak.New(nil, allPrograms{}).Check(speak.Request{Workflow: "stand-in-speech", Text: speechText})
	if err != nil {
		t.Fatal(err)
	}
	p.Path = out // the path that the plan would have: a file of before is there
	raw, _ := json.Marshal(p)
	j, err := e.jobs.Submit(context.Background(), jobdata.Job{Tool: jobdata.ToolSpeech, Workflow: p.Workflow, Backend: jobdata.BackendSpeech, Payload: raw})
	if err != nil {
		t.Fatal(err)
	}
	// The run waits in the gate of the speech worker: the request never
	// reaches the speech worker before the cancel.
	gate := make(chan struct{})
	c := e.speechConfig(farm, 1)
	c.Speech = func() *speak.Service {
		return speak.New(func(speechsetup.Place) speak.Worker { return &gatedSpeech{gate: gate} }, allPrograms{})
	}
	e.start(t, c)
	waitFor(t, "the speech job runs", func() bool { return e.state(t, j.ID) == jobdata.Running })
	if _, err := e.jobs.Cancel(context.Background(), j.ID); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the speech job is cancelled", func() bool { return e.state(t, j.ID) == jobdata.Cancelled })
	if data, err := os.ReadFile(out); err != nil || string(data) != "the file of before" {
		t.Errorf("the file of before after the cancel: %q, %v; want it kept", data, err)
	}
	close(gate)
}

// gatedSpeech is a speech worker that answers no request until its gate
// closes or the context of the request ends.
type gatedSpeech struct{ gate chan struct{} }

func (g *gatedSpeech) Speak(ctx context.Context, _ speak.Text) (speak.Speech, error) {
	select {
	case <-g.gate:
		return speak.Speech{}, fs.ErrClosed
	case <-ctx.Done():
		return speak.Speech{}, ctx.Err()
	}
}

func (g *gatedSpeech) Running() bool { return false }
func (g *gatedSpeech) Close() error  { return nil }

// TestSpeechWhileComfyUIDown: the gate of ComfyUI holds only the image jobs.
// While ComfyUI does not answer, a speech job runs and succeeds, and the
// image job stays queued.
func TestSpeechWhileComfyUIDown(t *testing.T) {
	e := setup(t, options{})
	farm := speechEnv(t)
	e.fake.setDown(true)
	img, _ := e.submit(t, 1)
	sp, _ := e.submitSpeech(t, farm, "")
	e.start(t, e.speechConfig(farm, 1))
	if s := e.endedWithin(t, sp.ID, 5*time.Second); s != jobdata.Succeeded {
		t.Fatalf("the speech job while ComfyUI is down: %s, want succeeded", s)
	}
	if s := e.state(t, img.ID); s != jobdata.Queued {
		t.Errorf("the image job while ComfyUI is down: %s, want queued", s)
	}
}

// TestASpeechJobKeepsTheCodeOfItsError: the error of a speech run keeps its
// code in the job row, for example GENERATION_FAILED with the message of the
// speech worker. Only a speech setup with a missing part (here the Python of
// the speech venv) gives BACKEND_NOT_INSTALLED, as the spec of speech in the
// stack says, with install_workflow in its next step.
func TestASpeechJobKeepsTheCodeOfItsError(t *testing.T) {
	e := setup(t, options{})
	farm := speechEnv(t)
	if err := os.Remove(speechsetup.Here().Python); err != nil {
		t.Fatal(err)
	}
	sp, _ := e.submitSpeech(t, farm, "")
	e.start(t, e.speechConfig(farm, 1))
	if s := e.endedWithin(t, sp.ID, 5*time.Second); s != jobdata.Failed {
		t.Fatalf("the speech job without a speech venv: %s, want failed", s)
	}
	j := e.get(t, sp.ID)
	if j.Error == nil || j.Error.Code != "BACKEND_NOT_INSTALLED" || !strings.Contains(fmt.Sprint(j.Error.Details["missing"]), "venv") {
		t.Errorf("the error of the speech job: %+v, want BACKEND_NOT_INSTALLED with the speech venv in details.missing", j.Error)
	}
	if ns := herr.New("BACKEND_NOT_INSTALLED", "", nil).Info().NextStep; !strings.Contains(ns, "install_workflow") {
		t.Errorf("the next step of BACKEND_NOT_INSTALLED is %q, want install_workflow", ns)
	}

	// An error of the speech worker keeps its code.
	farm.mu.Lock()
	farm.fail = &speak.WorkerError{Message: "fake"}
	farm.mu.Unlock()
	if err := os.WriteFile(speechsetup.Here().Python, []byte("python"), 0o755); err != nil {
		t.Fatal(err)
	}
	failed, _ := e.submitSpeech(t, farm, "")
	if s := e.endedWithin(t, failed.ID, 5*time.Second); s != jobdata.Failed {
		t.Fatalf("the speech job of a failing speech worker: %s, want failed", s)
	}
	if j := e.get(t, failed.ID); j.Error == nil || j.Error.Code != "GENERATION_FAILED" || j.Error.Details["worker_message"] != "fake" {
		t.Errorf("the error of the speech job: %+v, want GENERATION_FAILED with details.worker_message", j.Error)
	}
}

// containsAll tells if list holds each value of want, as many times.
func containsAll(list []int, want ...int) bool {
	left := append([]int(nil), list...)
	for _, w := range want {
		found := false
		for i, v := range left {
			if v == w {
				left = append(left[:i], left[i+1:]...)
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

// TestSpeakingProgress: the job row of a running speech job holds the
// progress text "speaking, N s", with the seconds since the start of the run.
// The first job of a speech slot also says that it starts the speech worker.
// The API process sends this text to the agent.
func TestSpeakingProgress(t *testing.T) {
	interval := speak.ReportInterval
	speak.ReportInterval = 600 * time.Millisecond // the first report after the start says 1 s
	t.Cleanup(func() { speak.ReportInterval = interval })
	e := setup(t, options{})
	farm := speechEnv(t)
	farm.setHold(true)
	sp, _ := e.submitSpeech(t, farm, "")
	e.start(t, e.speechConfig(farm, 1))
	text := func() string {
		if p := e.get(t, sp.ID).Progress; p != nil {
			return p.Message
		}
		return ""
	}
	waitFor(t, "the speech job runs", func() bool { _, _, _, held, _ := farm.counts(); return held == 1 })
	const starting = "speaking, 0 s, starting the speech worker: the first job of a speech slot loads the models (5 to 20 s)"
	if got := text(); got != starting {
		t.Errorf("the progress text at the start of the first speech job: %q, want %q", got, starting)
	}
	waitFor(t, "the progress text speaking, 1 s", func() bool { return text() == "speaking, 1 s" })
	farm.release()
	if s := e.endedWithin(t, sp.ID, 5*time.Second); s != jobdata.Succeeded {
		t.Fatalf("the speech job: %s, want succeeded", s)
	}
}
