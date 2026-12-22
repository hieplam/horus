// The test of generate_speech in the stack through the wiring of cmd/horus:
// the speak service of an API process of the stack (stackSpeech), the job
// queue on the Postgres job store and broker of a test database, and horus
// worker with the adapter internal/speechworker and the fake speech worker
// program (internal/speechworker/fakeworker) as the Python of the speech
// venv.
package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hieplam/horus/internal/jobs"
	"github.com/hieplam/horus/internal/mcpserver"
	"github.com/hieplam/horus/internal/postgres"
	"github.com/hieplam/horus/internal/postgres/pgtest"
	"github.com/hieplam/horus/internal/settings"
)

// TestStackSpeechOnPostgres: a call of generate_speech to horus mcp in the
// stack makes one speech job on jobs.speech of a new database. horus worker
// runs it with the fake speech worker program, which writes the audio file
// at the container path. The result gives the host path, the transcript and
// the horus job id. The speech worker starts one time, in horus worker: the
// API process starts none.
func TestStackSpeechOnPostgres(t *testing.T) {
	pgtest.Need(t)
	url := pgtest.URL(t)
	_, record := speechEnv(t, "")
	container := os.Getenv("HORUS_OUTPUT_DIR") // the container folder of the shared folder
	if err := os.MkdirAll(container, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HORUS_DATABASE_URL", url)
	t.Setenv("HORUS_COMFYUI_URL", "http://127.0.0.1:9") // no ComfyUI: a speech job does not wait for it
	settings.Reset()

	var log lockedBuffer
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- runWorker(ctx, &log) }()
	db := pgtest.Open(t, url)
	eventually(t, "the worker applies the schema", 10*time.Second, func() bool { return db.CheckSchema(context.Background()) == nil })
	store := postgres.NewStore(db)
	queue := jobs.New(store, postgres.NewBroker(db, postgres.BrokerOptions{}), jobs.Config{})

	const host = `C:\Users\you\Music\horus`
	paths := jobs.PathsOf([]settings.SharedDir{{Host: host, Container: container}}, "windows")
	server := mcpserver.NewWith(stackImages(), nil, stackSpeech(), mcpserver.Options{Queue: &mcpserver.Queue{Jobs: queue, Paths: paths}})
	cs := connect(t, server, nil)
	text := "Xin chào  [laugh] các bạn."
	env := envelopeOf(t, callTool(t, cs, "generate_speech", map[string]any{"workflow": "stand-in-speech", "text": text}))
	r, _ := env["result"].(map[string]any)
	if env["ok"] != true || !strings.HasPrefix(fmt.Sprint(r["path"]), host+`\stand-in-speech\`) || r["transcript"] != text || r["format"] != "wav" || r["started_worker"] != true {
		t.Fatalf("generate_speech in the stack: %v\nthe log of the worker:\n%s", env, log.String())
	}
	// The host path has the form of Windows on each system, so its file name is the part after the last backslash.
	hostPath := fmt.Sprint(r["path"])
	data, err := os.ReadFile(filepath.Join(container, "stand-in-speech", hostPath[strings.LastIndex(hostPath, `\`)+1:]))
	if err != nil || len(data) < 4 || string(data[:4]) != "RIFF" || r["bytes"] != float64(len(data)) {
		t.Fatalf("the audio file at the container path: %d bytes, %v; the result says %v", len(data), err, r["bytes"])
	}
	id, _ := r["job_id"].(string)
	row, err := store.Get(context.Background(), id)
	if err != nil {
		t.Fatalf("the job row of job_id %q: %v", id, err)
	}
	if row.Tool != "generate_speech" || row.WorkQueue != "jobs.speech" || row.State != "succeeded" || row.RequestHash == "" || row.IdempotencyKey != "" {
		t.Errorf("the job row: tool %q, work queue %q, state %q, request_hash %q, idempotency_key %q",
			row.Tool, row.WorkQueue, row.State, row.RequestHash, row.IdempotencyKey)
	}
	t.Logf("speech-in-stack: on Postgres, generate_speech made the job %s on %s, and the file is at the host path %s", id, row.WorkQueue, r["path"])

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
		t.Errorf("the fake speech worker started %d times, want 1 (in horus worker):\n%s", n, lines)
	}
}
