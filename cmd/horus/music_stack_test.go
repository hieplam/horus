// The test of generate_music in the stack on Postgres: the job queue, horus
// worker and the real ComfyUI adapter against the fake ComfyUI, and the
// download route (spec docs/specs/2026-12-25-generate-music.md, the goal row
// music-in-the-stack). It needs HORUS_TEST_DATABASE_URL.
package main

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/hieplam/horus/internal/comfy/comfytest"
	"github.com/hieplam/horus/internal/jobs"
	"github.com/hieplam/horus/internal/mcpserver"
	"github.com/hieplam/horus/internal/postgres"
	"github.com/hieplam/horus/internal/postgres/pgtest"
	"github.com/hieplam/horus/internal/settings"
)

// TestStackMusicOnPostgres: horus worker runs a job of each music workflow.
// ComfyUI gets the texts of the caller byte for byte, the job row ends as
// succeeded, and the download route sends the FLAC file. A short song is an
// error with the next step of a song and leaves no file. A refused call makes
// no job row, no file and no request to ComfyUI.
func TestStackMusicOnPostgres(t *testing.T) {
	pgtest.Need(t)
	url := pgtest.URL(t)
	f := imageEnv(t)
	container := os.Getenv("HORUS_OUTPUT_DIR") // the container folder of the shared folder
	if err := os.MkdirAll(container, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HORUS_DATABASE_URL", url)
	settings.Reset()

	db := pgtest.Open(t, url)
	if err := db.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	store := postgres.NewStore(db)
	queue := &mcpserver.Queue{Jobs: jobs.New(store, postgres.NewBroker(db, postgres.BrokerOptions{}), jobs.Config{}),
		Paths: jobs.PathsOf([]settings.SharedDir{{Host: `C:\Users\you\Music\horus`, Container: container}}, "windows")}
	cs := connect(t, mcpserver.NewWith(stackImages(), nil, nil, mcpserver.Options{Queue: queue}), nil)
	rows := func() (n int) {
		t.Helper()
		sum, err := store.Summary(context.Background(), time.Time{})
		if err != nil {
			t.Fatal(err)
		}
		return len(sum.QueuedJobs) + len(sum.RunningJobs) + len(sum.Recent)
	}

	// The refused calls come first, with no worker: its gate asks ComfyUI.
	for _, more := range []map[string]any{{"duration_seconds": 301}, {"style": ""}, {"seed": -1}, {"duration": 60}} {
		args := map[string]any{"workflow": "music-fast", "style": musicStyle}
		for k, v := range more {
			args[k] = v
		}
		if e, _ := envelopeOf(t, callTool(t, cs, "generate_music", args))["error"].(map[string]any); e["code"] != "INVALID_ARGUMENT" {
			t.Errorf("%v: %v, want INVALID_ARGUMENT", more, e)
		}
	}
	if n, r, files := rows(), f.Requests(), outputFiles(t); n != 0 || r != 0 || len(files) != 0 {
		t.Fatalf("the refused calls did work: %d job rows, %d requests to ComfyUI, files %v; want none", n, r, files)
	}

	var log lockedBuffer
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- runWorker(ctx, &log) }()

	srv := httptest.NewUnstartedServer(nil)
	srv.Config.Handler = mcpserver.NewFiles(queue, mcpserver.HTTPConfig{Ports: []int{srv.Listener.Addr().(*net.TCPAddr).Port}})
	srv.Start()
	defer srv.Close()

	for _, c := range []struct {
		workflow, class string
		texts           map[string]any
	}{
		{"music-fast", "TextEncodeAceStepAudio1.5", map[string]any{"tags": musicStyle + "\n" + musicTheme, "lyrics": musicLyrics}},
		{"music-clear-voice", "MiniMaxMusic3TextEncode", map[string]any{"lyrics": musicLyrics}},
	} {
		env := envelopeOf(t, callTool(t, cs, "generate_music", map[string]any{"workflow": c.workflow, "style": musicStyle, "theme": musicTheme, "lyrics": musicLyrics,
			"duration_seconds": 60, "seed": 7}))
		r, _ := env["result"].(map[string]any)
		if env["ok"] != true || r["duration_seconds"] != 60.0 {
			t.Fatalf("%s in the stack: %v\nthe log of the worker:\n%s", c.workflow, env, log.String())
		}
		job, _ := r["backend_job_id"].(string)
		in := nodeInputs(t, f, job, c.class)
		for k, want := range c.texts {
			if in[k] != want {
				t.Errorf("%s: ComfyUI got %s = %q, want %q", c.workflow, k, in[k], want)
			}
		}
		id, _ := r["job_id"].(string)
		row, err := store.Get(context.Background(), id)
		if err != nil || row.Tool != "generate_music" || row.WorkQueue != "jobs.comfyui" || row.State != "succeeded" || !strings.HasPrefix(row.IdempotencyKey, "f1:") {
			t.Errorf("%s, the job row: tool %q, work queue %q, state %q, key %q, %v", c.workflow, row.Tool, row.WorkQueue, row.State, row.IdempotencyKey, err)
		}
		resp, err := http.Get(srv.URL + "/files/" + id)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "audio/flac" || !bytes.Equal(body, comfytest.FLAC(60)) {
			t.Errorf("%s, the download route: %d %q, %d bytes", c.workflow, resp.StatusCode, resp.Header.Get("Content-Type"), len(body))
		}
	}

	f.SetMode(comfytest.Short)
	before := len(outputFiles(t))
	e, _ := envelopeOf(t, callTool(t, cs, "generate_music", map[string]any{"workflow": "music-fast", "style": musicStyle, "duration_seconds": 60}))["error"].(map[string]any)
	next, _ := e["next_step"].(string)
	if e["code"] != "GENERATION_FAILED" || e["action_by"] != "retry" || !strings.HasPrefix(next, "Call generate_music again with no seed or with another seed") {
		t.Errorf("a short song in the stack: %v", e)
	}
	if n := len(outputFiles(t)); n != before {
		t.Errorf("the short song left a file: %d files, want %d", n, before)
	}

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("the worker after its stop: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the worker did not stop in 10 s")
	}
}
