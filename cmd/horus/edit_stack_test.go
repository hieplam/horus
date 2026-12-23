// The test of edit_image in the stack on Postgres: the upload route, the job
// queue, horus worker and the real ComfyUI adapter against the fake ComfyUI
// (spec docs/specs/2026-12-22-edit-image.md, the goal row image-gets-in). It
// needs HORUS_TEST_DATABASE_URL.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/hieplam/horus/internal/jobs"
	"github.com/hieplam/horus/internal/mcpserver"
	"github.com/hieplam/horus/internal/postgres"
	"github.com/hieplam/horus/internal/postgres/pgtest"
	"github.com/hieplam/horus/internal/settings"
)

// TestStackEditOnPostgres: a caller uploads an image and calls edit_image
// with the id. horus worker runs the edit job, and ComfyUI gets the bytes of
// the caller. Then the job id of the result is the input of a second edit,
// and ComfyUI gets the PNG of the first one.
func TestStackEditOnPostgres(t *testing.T) {
	pgtest.Need(t)
	url := pgtest.URL(t)
	f := imageEnv(t)
	_, image := fixtureImage(t)
	container := os.Getenv("HORUS_OUTPUT_DIR") // the container folder of the shared folder
	if err := os.MkdirAll(container, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HORUS_DATABASE_URL", url)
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

	const host = `C:\Users\you\Pictures\horus`
	paths := jobs.PathsOf([]settings.SharedDir{{Host: host, Container: container}}, "windows")
	server := mcpserver.NewWith(stackImages(), nil, nil, mcpserver.Options{Queue: &mcpserver.Queue{Jobs: queue, Paths: paths}})
	cs := connect(t, server, nil)

	// The upload route of the main listener, as horus api serves it.
	srv := httptest.NewUnstartedServer(nil)
	srv.Config.Handler = mcpserver.NewUploads(mcpserver.HTTPConfig{Ports: []int{srv.Listener.Addr().(*net.TCPAddr).Port}})
	srv.Start()
	defer srv.Close()
	resp, err := http.Post(srv.URL+mcpserver.UploadsPath, "application/octet-stream", bytes.NewReader(image))
	if err != nil {
		t.Fatal(err)
	}
	var up struct{ ID string }
	_ = json.NewDecoder(resp.Body).Decode(&up)
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated || up.ID == "" {
		t.Fatalf("POST /uploads: %d", resp.StatusCode)
	}

	edit := func(image string) map[string]any {
		env := envelopeOf(t, callTool(t, cs, "edit_image", map[string]any{"workflow": "image-edit", "image": image, "instruction": editInstruction, "seed": 7}))
		if env["ok"] != true {
			t.Fatalf("edit_image in the stack with image=%s: %v\nthe log of the worker:\n%s", image, env, log.String())
		}
		return env["result"].(map[string]any)
	}
	r := edit(up.ID)
	job1, _ := r["backend_job_id"].(string)
	name, _ := nodeInputs(t, f, job1, "LoadImage")["image"].(string)
	if got, want := sha256.Sum256(f.Upload(name)), sha256.Sum256(image); got != want {
		t.Errorf("ComfyUI got %d bytes as %q, want the %d bytes of the upload", len(f.Upload(name)), name, len(image))
	}
	if got := nodeInputs(t, f, job1, "CLIPTextEncode")["text"]; got != editInstruction {
		t.Errorf("the prompt in the stack is not the instruction as written: %q", got)
	}
	hostPath, _ := r["path"].(string)
	id, _ := r["job_id"].(string)
	if !strings.HasPrefix(hostPath, host+`\image-edit\`) || r["megapixels"] != 4.0 || !strings.HasSuffix(r["download_url"].(string), "/files/"+id) {
		t.Errorf("the result: %v", r)
	}
	row, err := store.Get(context.Background(), id)
	if err != nil || row.Tool != "edit_image" || row.WorkQueue != "jobs.comfyui" || row.State != "succeeded" || !strings.HasPrefix(row.IdempotencyKey, "f1:") {
		t.Errorf("the job row: tool %q, work queue %q, state %q, key %q, %v", row.Tool, row.WorkQueue, row.State, row.IdempotencyKey, err)
	}

	// The chain: the job id of the first edit is the input of the second.
	png, err := os.ReadFile(strings.ReplaceAll(container+strings.TrimPrefix(hostPath, host), `\`, "/"))
	if err != nil {
		t.Fatalf("the PNG of the first edit at the container path: %v", err)
	}
	r2 := edit(id)
	job2, _ := r2["backend_job_id"].(string)
	name2, _ := nodeInputs(t, f, job2, "LoadImage")["image"].(string)
	if got, want := sha256.Sum256(f.Upload(name2)), sha256.Sum256(png); got != want || name2 == name {
		t.Errorf("the second edit gave ComfyUI %d bytes as %q, want the %d bytes of the PNG of the job %s", len(f.Upload(name2)), name2, len(png), id)
	}
	t.Logf("image-gets-in: on Postgres, an upload and a job id each reached ComfyUI as the input image: %s, then %s", name, name2)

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
