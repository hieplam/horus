// Tests of generate_music in the stack: the in-memory broker and job store, a
// fake worker, and the download route over HTTP (spec
// docs/specs/2026-12-25-generate-music.md, the goal row music-in-the-stack).
// The same path with horus worker and Postgres is in cmd/horus
// (music_stack_test.go).
package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hieplam/horus/internal/generate"
	"github.com/hieplam/horus/internal/herr"
	"github.com/hieplam/horus/internal/jobdata"
	"github.com/hieplam/horus/internal/jobs"
)

var fakeSong = []byte("fLaC fake song \x00\xff")

// gatedSong is songRun that reports a step first, and then waits for gate.
func gatedSong(gate <-chan struct{}) jobs.RunFunc {
	return func(ctx context.Context, j jobdata.Job, progress func(jobdata.Progress)) (json.RawMessage, error) {
		progress(jobdata.Progress{Value: 3, Total: 8, Message: "rendering, step 3 of 8, 2 s"})
		select {
		case <-gate:
			return songRun(ctx, j, progress)
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

// songRun is the run of a fake worker for a music job: it writes fakeSong at
// the container path of the plan.
func songRun(_ context.Context, j jobdata.Job, _ func(jobdata.Progress)) (json.RawMessage, error) {
	var p generate.MusicPlan
	if err := json.Unmarshal(j.Payload, &p); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(p.Path), 0o755); err != nil {
		return nil, err
	}
	if err := os.WriteFile(p.Path, fakeSong, 0o644); err != nil {
		return nil, err
	}
	bs := 2.5
	return json.Marshal(generate.MusicResult{Workflow: p.Workflow, Path: p.Path, Bytes: int64(len(fakeSong)), DurationSeconds: 59.9, RequestedSeconds: p.DurationSeconds,
		Language: p.Language, BPM: p.BPM, Key: p.Key, Seed: p.Seed, Seconds: 3, BackendSeconds: &bs, JobID: "prompt-1", BackendJobID: "prompt-1"})
}

// callMusic calls generate_music through cs with a progressToken, and gives
// the envelope.
func callMusic(t *testing.T, cs *mcp.ClientSession, args map[string]any) map[string]any {
	t.Helper()
	params := &mcp.CallToolParams{Name: "generate_music", Arguments: args}
	params.SetProgressToken("tok-music")
	res, err := cs.CallTool(context.Background(), params)
	if err != nil {
		t.Fatal(err)
	}
	return envelopeOf(t, res)
}

// TestMusicThroughTheQueue: in the stack, a call of generate_music goes
// through the job queue. The progress starts with the place in the queue,
// then the step of the worker comes. The job row has the work queue of
// ComfyUI, the texts of the caller byte for byte, the container path, and the
// fingerprint of MusicRecipe with the key of the caller. The result gives the
// host path and download_url, and the download route sends the same bytes as
// audio/flac. The direct path of the image service makes no song.
func TestMusicThroughTheQueue(t *testing.T) {
	const style, theme, lyrics = " Folk,  nylon guitar\tvà sáo trúc\n", "a river  at dawn ", "[Verse]\nTrời vừa hửng sáng  trên bến\n\n"
	f := newFilesEnv(t, "", nil)
	f.images.songResult = &generate.MusicResult{Workflow: "music-fast"} // what the direct path gives
	args := map[string]any{"workflow": "music-fast", "style": style, "theme": theme, "lyrics": lyrics, "duration_seconds": 60, "seed": 7, "idempotency_key": "my-song"}
	envc := make(chan map[string]any, 1)
	go func() { envc <- callMusic(t, f.cs, args) }()
	f.waitProgress(t, "waiting in the horus queue, position 1 of 1, start in less than 1 min")
	gate := make(chan struct{})
	f.worker(t, gatedSong(gate))
	f.waitProgress(t, "rendering, step 3 of 8, 2 s")
	close(gate)
	env := <-envc
	r, _ := env["result"].(map[string]any)
	path, _ := r["path"].(string)
	id, _ := r["job_id"].(string)
	if env["ok"] != true || !strings.HasPrefix(path, hostShared+`\music-fast\`) || !strings.HasSuffix(path, "-7.flac") || !uuidV7.MatchString(id) ||
		r["backend_job_id"] != "prompt-1" || r["duration_seconds"] != 59.9 || r["requested_seconds"] != 60.0 || r["queue_seconds"] == nil {
		t.Fatalf("the result: %v", env)
	}
	if want := "http://127.0.0.1:8190/files/" + id; r["download_url"] != want {
		t.Errorf("download_url %v, want %s", r["download_url"], want)
	}

	j := f.onlyJob(t)
	var plan generate.MusicPlan
	if err := json.Unmarshal(j.Payload, &plan); err != nil || plan.Style != style || plan.Theme != theme || plan.Lyrics != lyrics ||
		!strings.HasPrefix(filepath.ToSlash(plan.Path), f.container+"/music-fast/") {
		t.Errorf("the plan of the job: %+v, %v", plan, err)
	}
	seed := uint64(7)
	want, err := jobs.MusicRecipe(jobs.MusicRequest{Workflow: "music-fast", WorkflowRev: workflowRev(t, "music-fast"), Style: style, Theme: theme, Lyrics: lyrics,
		Seed: &seed, DurationSeconds: 60, Language: plan.Language, BPM: plan.BPM, Key: plan.Key, CallerKey: "my-song"})
	if err != nil {
		t.Fatal(err)
	}
	if j.ID != id || j.Tool != "generate_music" || j.WorkQueue != "jobs.comfyui" || j.State != jobdata.Succeeded || j.RequestHash != want.Hash || j.IdempotencyKey != want.Key {
		t.Errorf("the job row: %+v\n want the hash %s and the key %s", j, want.Hash, want.Key)
	}

	resp, body := f.get(t, "/files/"+id, "", nil)
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "audio/flac" || !bytes.Equal(body, fakeSong) {
		t.Errorf("GET download_url: %d %q %q, want 200, audio/flac and the bytes of the file", resp.StatusCode, resp.Header.Get("Content-Type"), body)
	}
	if n := len(f.images.songs); n != 0 {
		t.Errorf("the direct path made %d songs, want 0", n)
	}
}

// TestMusicErrorOfTheWorker: an error of the run reaches the caller with the
// next step and retryable that the worker gave, not those of its code. An
// error with no next step of its own gets the one of a song.
func TestMusicErrorOfTheWorker(t *testing.T) {
	retry := false
	own := herr.New("GENERATION_FAILED", "the model ended the song early", map[string]any{"duration_seconds": 2.0})
	own.NextStep, own.Retryable = "Call generate_music again with another seed.", &retry
	for _, c := range []struct {
		err       *herr.Error
		next      string
		retryable bool
	}{
		{own, own.NextStep, false},
		{herr.New("OUT_OF_MEMORY", "no memory", nil), "Call generate_music again", true},
	} {
		e := newStackEnv(t, jobs.Config{})
		e.worker(t, func(context.Context, jobdata.Job, func(jobdata.Progress)) (json.RawMessage, error) { return nil, c.err })
		er := queueError(t, callMusic(t, e.cs, map[string]any{"workflow": "music-fast", "style": "s"}))
		if next, _ := er["next_step"].(string); er["code"] != c.err.Code || !strings.HasPrefix(next, c.next) || er["retryable"] != c.retryable {
			t.Errorf("%s: %v, want the next step %q and retryable %v", c.err.Code, er, c.next, c.retryable)
		}
	}
}

// TestRefusedMusicMakesNoJob: in the stack, a call over a limit is refused
// before any work: no job row, no file, and no request to the image service.
func TestRefusedMusicMakesNoJob(t *testing.T) {
	e := newStackEnv(t, jobs.Config{})
	e.worker(t, songRun)
	for _, more := range []map[string]any{
		{"duration_seconds": 301}, {"style": ""}, {"lyrics": strings.Repeat("l", 20000)}, {"bpm": 900}, {"language": "xx"}, {"key": "H minor"}, {"seed": -1},
		{"workflow": "it-illustration"}, {"duration": 60}, {"duration_seconds": "sixty"}, {"idempotency_key": strings.Repeat("k", 201)},
	} {
		args := map[string]any{"workflow": "music-fast", "style": "s"}
		for k, v := range more {
			args[k] = v
		}
		if er := queueError(t, callMusic(t, e.cs, args)); er["code"] != "INVALID_ARGUMENT" || er["action_by"] != "caller" {
			t.Errorf("%.60v: %v, want INVALID_ARGUMENT", more, er)
		}
	}
	sum, err := e.store.Summary(context.Background(), time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if n := len(sum.QueuedJobs) + len(sum.RunningJobs) + len(sum.Recent); n != 0 {
		t.Errorf("the refused calls made %d jobs, want 0", n)
	}
	if files, _ := os.ReadDir(e.container); len(files) != 0 || len(e.images.songs) != 0 {
		t.Errorf("the refused calls did work: files %v, %d songs", files, len(e.images.songs))
	}
}
