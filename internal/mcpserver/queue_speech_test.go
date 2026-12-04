// Tests of generate_speech through the job queue of the stack, with the real
// service internal/jobs on the in-memory broker and job store of
// internal/brokertest. A fake worker consumes the work queue jobs.speech and
// writes a WAV file at the container path of the plan. The speak service is
// the fake of tool_generate_speech_test.go with the real argument check: its
// Speak must never run, because the API process never starts a speech worker.
package mcpserver

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hieplam/horus/internal/herr"
	"github.com/hieplam/horus/internal/jobdata"
	"github.com/hieplam/horus/internal/jobs"
	"github.com/hieplam/horus/internal/speak"
)

// speechTestText is the text of the speech calls of the tests: a tag of
// vi-speech, and white space that the recipe joins.
const speechTestText = "Xin chào [cười]  các bạn."

// speechSession connects a client to a server of the stack with the speak
// service speech. Its progress messages go to e.progress.
func (e *stackEnv) speechSession(t *testing.T, speech Speech) *mcp.ClientSession {
	t.Helper()
	return connect(t, NewWith(e.images, noFilesSetup{}, speech, e.opts), &mcp.ClientOptions{
		ProgressNotificationHandler: func(_ context.Context, r *mcp.ProgressNotificationClientRequest) {
			select { // a full channel drops the message, so the client never blocks
			case e.progress <- r.Params.Message:
			default:
			}
		},
	})
}

// wavRun is the run of a fake speech worker: it reports "speaking, 3 s",
// waits for gate (nil: no wait), writes a WAV file at the container path of
// the plan, and gives the result with the container path.
func wavRun(gate <-chan struct{}) jobs.RunFunc {
	return func(ctx context.Context, j jobdata.Job, progress func(jobdata.Progress)) (json.RawMessage, error) {
		var p speak.Plan
		if err := json.Unmarshal(j.Payload, &p); err != nil {
			return nil, err
		}
		progress(jobdata.Progress{Value: 3, Message: "speaking, 3 s"})
		if gate != nil {
			select {
			case <-gate:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		data := []byte("RIFF\x24\x00\x00\x00WAVEfmt fake speech")
		if err := os.MkdirAll(filepath.Dir(p.Path), 0o755); err != nil {
			return nil, err
		}
		if err := os.WriteFile(p.Path, data, 0o644); err != nil {
			return nil, err
		}
		return json.Marshal(speak.Result{Workflow: p.Workflow, Voice: p.Voice, Path: p.Path, Bytes: int64(len(data)), Format: p.Format,
			AudioSeconds: 1.5, Transcript: p.Text, Seconds: 2, StartedWorker: true})
	}
}

// speechWorker starts a fake worker of the work queue jobs.speech with one
// speech slot and the run run.
func (e *stackEnv) speechWorker(t *testing.T, run jobs.RunFunc) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		_ = e.svc.Consume(ctx, jobs.Consumer{WorkerID: "w1", Queue: jobs.WorkQueue(jobdata.BackendSpeech), Slots: 1, Run: run})
	}()
	if err := e.store.Heartbeat(context.Background(), jobdata.Worker{ID: "w1", Slots: 1}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cancel(); wg.Wait() })
}

// callSpeech calls generate_speech through cs with a progressToken, and
// gives the envelope.
func callSpeech(t *testing.T, ctx context.Context, cs *mcp.ClientSession, args map[string]any) map[string]any {
	t.Helper()
	params := &mcp.CallToolParams{Name: "generate_speech", Arguments: args}
	params.SetProgressToken("tok-speech")
	res, err := cs.CallTool(ctx, params)
	if err != nil {
		t.Fatal(err)
	}
	return envelopeOf(t, res)
}

// waitProgress reads the progress messages of e until one is want, for at
// most 10 s, and gives each message that it read.
func (e *stackEnv) waitProgress(t *testing.T, want string) []string {
	t.Helper()
	var seen []string
	deadline := time.After(10 * time.Second)
	for {
		select {
		case m := <-e.progress:
			seen = append(seen, m)
			if m == want {
				return seen
			}
		case <-deadline:
			t.Fatalf("no progress message %q in 10 s; the messages: %q", want, seen)
			return seen
		}
	}
}

// TestQueueGenerateSpeech: in the stack, a call of generate_speech with a
// host path in the shared folder goes through the job queue. The first
// progress message is the place in the queue, then the run text of the
// worker comes. The job row has the tool generate_speech, the work queue
// jobs.speech, the plan with the container path, and the fingerprint of the
// recipe of generate_speech with no key. The result gives the host path and
// the horus job id. The API process never calls Speak: it starts no speech
// worker.
func TestQueueGenerateSpeech(t *testing.T) {
	e := newStackEnv(t, jobs.Config{DefaultRun: 4 * time.Minute})
	speech := &fakeSpeech{}
	cs := e.speechSession(t, speech)
	host := `c:\users\you\pictures\HORUS\talk\one.wav`
	envc := make(chan map[string]any, 1)
	go func() {
		envc <- callSpeech(t, context.Background(), cs, map[string]any{"workflow": "vi-speech", "text": speechTestText, "voice": "Mai Anh", "out_path": host})
	}()
	// No worker yet: the first progress is the place in the queue.
	if first := nextProgress(t, e.progress); first != "waiting in the horus queue, position 1 of 1, start in less than 1 min" {
		t.Errorf("first progress %q", first)
	}
	gate := make(chan struct{})
	e.speechWorker(t, wavRun(gate))
	e.waitProgress(t, "speaking, 3 s")
	close(gate)
	env := <-envc
	r, ok := env["result"].(map[string]any)
	if !ok || env["ok"] != true {
		t.Fatalf("envelope %v", env)
	}
	// The result gives the cleaned host path: the drive letter in upper case.
	if r["path"] != `C:\users\you\pictures\HORUS\talk\one.wav` || r["transcript"] != speechTestText || r["voice"] != "Mai Anh" ||
		r["format"] != "wav" || r["started_worker"] != true || r["audio_seconds"] != 1.5 || r["workflow"] != "vi-speech" {
		t.Errorf("result %v", r)
	}
	id, _ := r["job_id"].(string)
	if !uuidV7.MatchString(id) {
		t.Errorf("job_id %q is not a UUIDv7 of horus", id)
	}
	if s, ok := r["seconds"].(float64); !ok || s < 0 {
		t.Errorf("seconds %v", r["seconds"])
	}
	info, err := os.Stat(e.container + "/talk/one.wav")
	if err != nil {
		t.Fatalf("the audio file is not at the container path: %v", err)
	}
	if r["bytes"] != float64(info.Size()) {
		t.Errorf("bytes %v, the file has %d", r["bytes"], info.Size())
	}
	if len(speech.reqs) != 0 {
		t.Errorf("the API process called Speak %d times, want 0: it never starts a speech worker", len(speech.reqs))
	}

	j := e.onlyJob(t)
	if j.ID != id || j.Tool != "generate_speech" || j.Backend != "speech" || j.WorkQueue != "jobs.speech" || j.Caller != "test" || j.State != jobdata.Succeeded {
		t.Errorf("job row %+v", j)
	}
	var plan speak.Plan
	if err := json.Unmarshal(j.Payload, &plan); err != nil || filepath.ToSlash(plan.Path) != e.container+"/talk/one.wav" ||
		plan.Text != speechTestText || plan.Voice != "Mai Anh" || plan.Format != "wav" || plan.Overwrite {
		t.Errorf("payload %s %v", j.Payload, err)
	}
	hex64 := regexp.MustCompile(`^[0-9a-f]{64}$`)
	if !hex64.MatchString(j.RequestHash) || j.IdempotencyKey != "" || !hex64.MatchString(j.ResourceKey) {
		t.Errorf("request_hash %q, idempotency_key %q, resource_key %q: want a fingerprint, no key and a resource key", j.RequestHash, j.IdempotencyKey, j.ResourceKey)
	}
	// The recipe of the call: the cleaned host path in lower case, the text
	// as written, the voice, and the revision of the manifest of vi-speech.
	manifest, err := os.ReadFile(filepath.Join("..", "..", "workflows", "vi-speech", "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	want, err := jobs.SpeechRecipe(jobs.SpeechRequest{Workflow: "vi-speech", WorkflowRev: jobs.WorkflowRev(manifest, nil),
		Text: speechTestText, Voice: "Mai Anh", OutPath: host, PathStyle: jobs.PathWindows})
	if err != nil || want.Hash != j.RequestHash {
		t.Errorf("request_hash %s, want %s of %s", j.RequestHash, want.Hash, want.Text)
	}
}

// TestQueueSpeechDefaultPath: a call without out_path and voice writes a new
// .wav file in <output folder>/vi-speech/ of the shared folder, with the
// default voice, and the result gives its host path.
func TestQueueSpeechDefaultPath(t *testing.T) {
	e := newStackEnv(t, jobs.Config{})
	e.speechWorker(t, wavRun(nil))
	env := callSpeech(t, context.Background(), e.speechSession(t, &fakeSpeech{}), map[string]any{"workflow": "vi-speech", "text": speechTestText})
	r, _ := env["result"].(map[string]any)
	path, _ := r["path"].(string)
	if env["ok"] != true || !strings.HasPrefix(path, hostShared+`\vi-speech\`) || !strings.HasSuffix(path, ".wav") || r["voice"] != "Hải Đăng" {
		t.Fatalf("the default path is not a new .wav file in the shared folder: %v", env)
	}
	var plan speak.Plan
	j := e.onlyJob(t)
	if err := json.Unmarshal(j.Payload, &plan); err != nil || !strings.HasPrefix(filepath.ToSlash(plan.Path), e.container+"/vi-speech/") {
		t.Errorf("payload %s %v", j.Payload, err)
	}
	if _, err := os.Stat(plan.Path); err != nil {
		t.Errorf("no audio file at the container path: %v", err)
	}
}

// TestQueueSpeechRefusals: a bad call gets its error before any job exists:
// an out_path outside the shared folders (with the list of the shared
// folders), a voice that the workflow does not have, an image workflow, an
// out_path that exists, and a stack without a shared folder.
func TestQueueSpeechRefusals(t *testing.T) {
	e := newStackEnv(t, jobs.Config{})
	cs := e.speechSession(t, &fakeSpeech{})
	exists := filepath.Join(e.container, "there.wav")
	if err := os.WriteFile(exists, []byte("RIFF"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name  string
		args  map[string]any
		code  string
		field string
	}{
		{"out_path outside", map[string]any{"workflow": "vi-speech", "text": speechTestText, "out_path": `D:\elsewhere\a.wav`}, "INVALID_ARGUMENT", "out_path"},
		{"unknown voice", map[string]any{"workflow": "vi-speech", "text": speechTestText, "voice": "Nobody"}, "INVALID_ARGUMENT", "voice"},
		{"image workflow", map[string]any{"workflow": "it-illustration", "text": speechTestText}, "INVALID_ARGUMENT", "workflow"},
		{"out_path exists", map[string]any{"workflow": "vi-speech", "text": speechTestText, "out_path": hostShared + `\there.wav`}, "OUTPUT_EXISTS", ""},
	} {
		er := queueError(t, callSpeech(t, context.Background(), cs, c.args))
		d, _ := er["details"].(map[string]any)
		if er["code"] != c.code || c.field != "" && d["field"] != c.field {
			t.Errorf("%s: error %v, want %s with details.field %q", c.name, er, c.code, c.field)
		}
		if c.name == "out_path outside" {
			if dirs, _ := d["shared_dirs"].([]any); len(dirs) != 1 || dirs[0] != hostShared {
				t.Errorf("out_path outside: details.shared_dirs %v, want [%s]", d["shared_dirs"], hostShared)
			}
		}
	}
	if n, _ := e.store.Queued(context.Background()); n != 0 || len(e.jobsOf(t)) != 0 {
		t.Errorf("the refused calls made %d jobs, want 0", len(e.jobsOf(t)))
	}

	e.opts.Queue.Paths = jobs.Paths{}
	er := queueError(t, callSpeech(t, context.Background(), cs, map[string]any{"workflow": "vi-speech", "text": speechTestText}))
	if er["code"] != "BACKEND_NOT_INSTALLED" || !strings.Contains(er["message"].(string), "an audio file") || !strings.Contains(er["next_step"].(string), "horus stack-mounts") {
		t.Errorf("a stack without a shared folder: %v", er)
	}
}

// TestQueueSpeechCancel: a cancel of the call moves the queued speech job to
// cancelled at once. No worker ever sees it.
func TestQueueSpeechCancel(t *testing.T) {
	e := newStackEnv(t, jobs.Config{})
	cs := e.speechSession(t, &fakeSpeech{})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		params := &mcp.CallToolParams{Name: "generate_speech", Arguments: map[string]any{"workflow": "vi-speech", "text": speechTestText}}
		params.SetProgressToken("tok-speech")
		_, _ = cs.CallTool(ctx, params)
	}()
	nextProgress(t, e.progress)
	cancel()
	<-done
	deadline := time.Now().Add(5 * time.Second)
	for e.onlyJob(t).State != jobdata.Cancelled {
		if time.Now().After(deadline) {
			t.Fatalf("the speech job is %s 5 s after the cancel, want cancelled", e.onlyJob(t).State)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if j := e.onlyJob(t); j.Tool != "generate_speech" || !j.StartedAt.IsZero() {
		t.Errorf("the cancelled job %+v: want a speech job that never started", j)
	}
}

// TestQueueSpeechJobErrors: the error of a failed speech job reaches the
// caller with its code and details, and details.job_id is the horus job id.
func TestQueueSpeechJobErrors(t *testing.T) {
	e := newStackEnv(t, jobs.Config{})
	e.speechWorker(t, func(ctx context.Context, j jobdata.Job, _ func(jobdata.Progress)) (json.RawMessage, error) {
		e := herr.New("BACKEND_NOT_INSTALLED", "parts of the speech setup are missing: speech venv",
			map[string]any{"workflow": "vi-speech", "missing": []string{"speech venv"}})
		return nil, e
	})
	er := queueError(t, callSpeech(t, context.Background(), e.speechSession(t, &fakeSpeech{}), map[string]any{"workflow": "vi-speech", "text": speechTestText}))
	d, _ := er["details"].(map[string]any)
	missing, _ := d["missing"].([]any)
	if er["code"] != "BACKEND_NOT_INSTALLED" || len(missing) != 1 || missing[0] != "speech venv" || !uuidV7.MatchString(d["job_id"].(string)) ||
		!strings.Contains(er["next_step"].(string), "install_workflow") {
		t.Errorf("error %v", er)
	}
}

// TestQueueSpeechOverHTTP: over /mcp of horus api, generate_speech in the
// stack also makes one speech job on jobs.speech, and the result gives the
// host path and the horus job id. The handler gets its speak service from
// NewHTTP.
func TestQueueSpeechOverHTTP(t *testing.T) {
	e := newStackEnv(t, jobs.Config{})
	e.speechWorker(t, wavRun(nil))
	speech := &fakeSpeech{}
	token := rand.Text()
	srv := httptest.NewUnstartedServer(nil)
	port := srv.Listener.Addr().(*net.TCPAddr).Port
	srv.Config.Handler = NewHTTP(e.images, noFilesSetup{}, speech, e.opts, HTTPConfig{Token: token, Ports: []int{port}})
	srv.Start()
	t.Cleanup(func() {
		srv.CloseClientConnections()
		srv.Close()
	})
	tr := &mcp.StreamableClientTransport{Endpoint: srv.URL + "/mcp", HTTPClient: &http.Client{Transport: bearer{token}}, MaxRetries: -1}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "http-test", Version: "0"}, nil).Connect(context.Background(), tr, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	env := callSpeech(t, context.Background(), cs, map[string]any{"workflow": "vi-speech", "text": speechTestText, "out_path": hostShared + `\http.wav`})
	r, _ := env["result"].(map[string]any)
	if env["ok"] != true || r["path"] != hostShared+`\http.wav` {
		t.Fatalf("envelope %v", env)
	}
	j := e.onlyJob(t)
	if r["job_id"] != j.ID || j.Tool != "generate_speech" || j.WorkQueue != "jobs.speech" || j.Caller != "http-test" {
		t.Errorf("job row %+v, result %v", j, r)
	}
	if _, err := os.Stat(e.container + "/http.wav"); err != nil || len(speech.reqs) != 0 {
		t.Errorf("the audio file at the container path: %v; Speak calls %d, want 0", err, len(speech.reqs))
	}
}
