// Tests of the speech slots of horus worker through the wiring of cmd/horus:
// the Postgres job store and broker of a test database, the fake ComfyUI of
// comfytest over HTTP, and the speak service with the adapter
// internal/speechworker and the fake speech worker program
// (internal/speechworker/fakeworker) as the Python of the speech venv. The
// loop has its own tests with the in-memory broker (internal/worker).
package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hieplam/horus/internal/comfy/comfytest"
	"github.com/hieplam/horus/internal/generate"
	"github.com/hieplam/horus/internal/jobdata"
	"github.com/hieplam/horus/internal/jobs"
	"github.com/hieplam/horus/internal/postgres"
	"github.com/hieplam/horus/internal/postgres/pgtest"
	"github.com/hieplam/horus/internal/settings"
	"github.com/hieplam/horus/internal/speak"
)

// TestWorkerRunsASpeechJobBesideAnImageJob: horus worker on a new database,
// with the default settings of the slots (1 image slot, 1 speech slot). An
// image job runs for ever in the fake ComfyUI and holds the image slot. A
// speech job on jobs.speech still runs: the worker starts the fake speech
// worker program, the audio file is at the path of the plan, and the job
// row has the result of the speak service. A second speech job uses the same
// speech worker. When the worker stops, the speech worker ends.
func TestWorkerRunsASpeechJobBesideAnImageJob(t *testing.T) {
	pgtest.Need(t)
	url := pgtest.URL(t)
	f := imageEnv(t)
	_, record := speechEnv(t, "")
	flows := os.Getenv("HORUS_WORKFLOWS_DIR")
	src := filepath.Join("..", "..", "workflows", "it-illustration")
	entries, err := os.ReadDir(src)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if !e.Type().IsRegular() {
			continue
		}
		data, err := os.ReadFile(filepath.Join(src, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(flows, "it-illustration"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(flows, "it-illustration", e.Name()), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("HORUS_DATABASE_URL", url)
	t.Setenv("HORUS_WORKER_CONCURRENCY", "")
	t.Setenv("HORUS_SPEECH_CONCURRENCY", "")
	settings.Reset()
	f.SetMode(comfytest.Slow)

	var log lockedBuffer
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- runWorker(ctx, &log) }()

	db := pgtest.Open(t, url)
	eventually(t, "the worker applies the schema", 10*time.Second, func() bool { return db.CheckSchema(context.Background()) == nil })
	queue := jobs.New(postgres.NewStore(db), postgres.NewBroker(db, postgres.BrokerOptions{}), jobs.Config{})

	p, err := newImages("").Check(generate.Request{Workflow: "it-illustration", Subject: testSubject + " The picture contains no text.", Seed: 1})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(p)
	img, err := queue.Submit(context.Background(), jobdata.Job{Tool: jobdata.ToolImage, Workflow: p.Workflow, Backend: jobdata.BackendComfyUI, Payload: raw})
	if err != nil {
		t.Fatal(err)
	}
	state := func(id string) jobdata.State {
		j, err := queue.Progress(context.Background(), id)
		if err != nil {
			t.Fatalf("Progress %s: %v", id, err)
		}
		return j.State
	}
	eventually(t, "the image job holds the image slot in ComfyUI", 10*time.Second, func() bool {
		return state(img.ID) == jobdata.Running && len(f.Jobs()) == 1
	})

	speech := speak.New(nil, nil)
	submitSpeech := func(text string) (jobdata.Job, speak.Plan) {
		t.Helper()
		sp, err := speech.Check(speak.Request{Workflow: "stand-in-speech", Text: text})
		if err != nil {
			t.Fatalf("Check: %v", err)
		}
		raw, _ := json.Marshal(sp)
		j, err := queue.Submit(context.Background(), jobdata.Job{Tool: jobdata.ToolSpeech, Workflow: sp.Workflow, Backend: jobdata.BackendSpeech, Payload: raw})
		if err != nil {
			t.Fatalf("Submit: %v", err)
		}
		return j, sp
	}
	results := map[string]speak.Result{}
	for _, text := range []string{"Xin chào các bạn.", "Câu thứ hai."} {
		j, plan := submitSpeech(text)
		eventually(t, "the speech job ends while the image job runs", 30*time.Second, func() bool { return state(j.ID).Ended() })
		row, err := postgres.NewStore(db).Get(context.Background(), j.ID)
		if err != nil {
			t.Fatal(err)
		}
		if row.State != jobdata.Succeeded || row.WorkQueue != "jobs.speech" {
			t.Fatalf("the speech job %q: %s on %s with the error %+v, want succeeded on jobs.speech\nthe log of the worker:\n%s",
				text, row.State, row.WorkQueue, row.Error, log.String())
		}
		var res speak.Result
		if err := json.Unmarshal(row.Result, &res); err != nil {
			t.Fatalf("the result %s: %v", row.Result, err)
		}
		data, err := os.ReadFile(plan.Path)
		if err != nil || len(data) < 4 || string(data[:4]) != "RIFF" || res.Path != plan.Path || res.Transcript != text || int64(len(data)) != res.Bytes {
			t.Fatalf("the speech job %q: result %+v, file %s (%d bytes, %v)", text, res, plan.Path, len(data), err)
		}
		results[text] = res
	}
	if s := state(img.ID); s != jobdata.Running {
		t.Errorf("the image job after the 2 speech jobs: %s, want running", s)
	}
	if !results["Xin chào các bạn."].StartedWorker || results["Câu thứ hai."].StartedWorker {
		t.Errorf("started_worker: %v then %v, want true then false", results["Xin chào các bạn."].StartedWorker, results["Câu thứ hai."].StartedWorker)
	}
	if !strings.Contains(log.String(), "speech: 1 speech slots, work queue jobs.speech") {
		t.Errorf("the log has no line of the speech slots:\n%s", log.String())
	}
	t.Logf("speech-beside-image: on Postgres, 2 speech jobs succeeded while the image job ran")

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("the worker after its stop: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the worker did not stop in 10 s")
	}
	lines, _ := os.ReadFile(record)
	if n := strings.Count(string(lines), "start "); n != 1 {
		t.Errorf("the fake speech worker started %d times, want 1:\n%s", n, lines)
	}
}
