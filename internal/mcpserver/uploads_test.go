// Tests of the upload route POST /uploads (uploads.go) and of edit_image in
// the stack (queue_edit.go): the three forms of the argument image
// (ADR 0061). The server runs on the job queue of queue_test.go, and a fake
// worker reads the input image at the path of the plan, as horus worker does.
package mcpserver

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hieplam/horus/internal/generate"
	"github.com/hieplam/horus/internal/jobdata"
)

const editText = "The same harbour scene as <ref_image_0>,  as one clean picture.\nThe fold in the middle is gone."

// fixtureBytes is the public fixture of edit_image: a JPEG of 3872 x 1760.
func fixtureBytes(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "tests", "edit", "fixture", "fixture.jpg"))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func sumOf(data []byte) string {
	s := sha256.Sum256(data)
	return hex.EncodeToString(s[:])
}

// post sends POST <base>/uploads with the body and the bearer token ("" =
// none). edit changes the request before it goes.
func (f *filesEnv) post(t *testing.T, body []byte, token string, edit func(r *http.Request)) (*http.Response, []byte) {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, f.base+UploadsPath, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if edit != nil {
		edit(req)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	return resp, out
}

// callEdit calls edit_image with a progressToken and gives the envelope.
func (e *stackEnv) callEdit(t *testing.T, args map[string]any) map[string]any {
	t.Helper()
	params := &mcp.CallToolParams{Name: "edit_image", Arguments: args}
	params.SetProgressToken("tok")
	res, err := e.cs.CallTool(context.Background(), params)
	if err != nil {
		t.Fatal(err)
	}
	return envelopeOf(t, res)
}

// seenInputs is what the fake worker read as the input image of each edit
// job: the SHA-256 of the file at the path of its plan.
type seenInputs struct {
	mu   sync.Mutex
	sums []string
}

func (s *seenInputs) all() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.sums...)
}

// editWorker starts a fake worker that runs image jobs and edit jobs. For an
// edit job it reads the input image of the plan, as generate.RunEdit does
// before it gives the image to ComfyUI.
func (e *stackEnv) editWorker(t *testing.T) *seenInputs {
	t.Helper()
	seen := &seenInputs{}
	png := []byte("\x89PNG\r\n\x1a\n")
	e.worker(t, func(ctx context.Context, j jobdata.Job, progress func(jobdata.Progress)) (json.RawMessage, error) {
		write := func(p string) error {
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				return err
			}
			return os.WriteFile(p, png, 0o644)
		}
		if j.Tool != jobdata.ToolEdit {
			var p generate.Plan
			if err := json.Unmarshal(j.Payload, &p); err != nil {
				return nil, err
			}
			if err := write(p.Path); err != nil {
				return nil, err
			}
			return json.Marshal(generate.Result{Workflow: p.Workflow, Path: p.Path, Bytes: 8, Seed: p.Seed, JobID: "prompt-1", BackendJobID: "prompt-1"})
		}
		var p generate.EditPlan
		if err := json.Unmarshal(j.Payload, &p); err != nil {
			return nil, err
		}
		in, err := os.ReadFile(p.Image)
		if err != nil {
			return nil, err
		}
		seen.mu.Lock()
		seen.sums = append(seen.sums, sumOf(in))
		seen.mu.Unlock()
		if err := write(p.Path); err != nil {
			return nil, err
		}
		return json.Marshal(generate.EditResult{Result: generate.Result{Workflow: p.Workflow, Path: p.Path, Bytes: 8, Width: 3024, Height: 1376,
			Seed: p.Seed, JobID: "prompt-2", BackendJobID: "prompt-2"}, Megapixels: p.Megapixels})
	})
	return seen
}

// TestUploadThenEditInTheStack: the bytes that a caller uploads are the
// bytes that the worker reads as the input image, and the result gives the
// host path and download_url.
func TestUploadThenEditInTheStack(t *testing.T) {
	const token = "t0ken-of-the-test"
	f := newFilesEnv(t, token, nil)
	seen := f.editWorker(t)
	image := fixtureBytes(t)

	resp, body := f.post(t, image, token, nil)
	var up struct {
		ID            string
		Bytes         int64
		SHA256        string
		Width, Height int
		Path          *string
	}
	if err := json.Unmarshal(body, &up); err != nil || resp.StatusCode != http.StatusCreated || resp.Header.Get("Content-Type") != "application/json" {
		t.Fatalf("POST /uploads: %d %s", resp.StatusCode, body)
	}
	// 3872 x 1760: the size that tests/edit/make_fixture.py draws.
	if up.Bytes != int64(len(image)) || up.SHA256 != sumOf(image) || up.Width != 3872 || up.Height != 1760 || up.Path != nil || len(up.ID) != 36 {
		t.Fatalf("the answer of the upload: %s", body)
	}

	env := f.callEdit(t, map[string]any{"workflow": "image-edit", "image": up.ID, "instruction": editText, "seed": 7})
	r, _ := env["result"].(map[string]any)
	if env["ok"] != true || r["megapixels"] != 4.0 || r["width"] != 3024.0 || r["seed"] != 7.0 {
		t.Fatalf("edit_image with an upload id: %v", env)
	}
	if got := seen.all(); len(got) != 1 || got[0] != sumOf(image) {
		t.Fatalf("the worker read the input images %v, want the one upload %s", got, sumOf(image))
	}
	host, _ := r["path"].(string)
	id, _ := r["job_id"].(string)
	if !strings.HasPrefix(host, hostShared+`\image-edit\`) || !strings.HasSuffix(host, "-7.png") {
		t.Errorf("path %q is not a host path of the shared folder", host)
	}
	if url, _ := r["download_url"].(string); !strings.HasSuffix(url, FilesPrefix+id) || id == "" {
		t.Errorf("download_url %q, job_id %q", r["download_url"], id)
	}
	// The download route gives the PNG of an edit job.
	if resp, png := f.get(t, FilesPrefix+id, token, nil); resp.StatusCode != 200 || !bytes.HasPrefix(png, []byte("\x89PNG")) {
		t.Errorf("GET /files/<the edit job>: %d", resp.StatusCode)
	}
	// The job row: the tool, the work queue of ComfyUI, and a key from the fingerprint, because the caller gave a seed.
	j, err := f.store.Get(context.Background(), id)
	if err != nil || j.Tool != jobdata.ToolEdit || j.Backend != jobdata.BackendComfyUI || !strings.HasPrefix(j.IdempotencyKey, "f1:") {
		t.Errorf("the job row: %+v %v", j, err)
	}

	// The job id of a result is an input image too: the chain of two tools.
	env = f.callEdit(t, map[string]any{"workflow": "image-edit", "image": id, "instruction": editText})
	if env["ok"] != true {
		t.Fatalf("edit_image with the job id of an edit: %v", env)
	}
	if got := seen.all(); len(got) != 2 || got[1] != sumOf([]byte("\x89PNG\r\n\x1a\n")) {
		t.Errorf("the worker read %v as the second input, want the PNG of the first job", got)
	}
}

// TestEditInTheStackRefusesAnImageThatIsNoID: a file path, an id with no
// upload and no job, and the id of a job that did not succeed each get
// INVALID_ARGUMENT with the field image, and next_step names the upload route
// at the address of horus api.
func TestEditInTheStackRefusesAnImageThatIsNoID(t *testing.T) {
	f := newFilesEnv(t, "t0ken-of-the-test", nil)
	seen := f.editWorker(t)
	queued := f.insert(t, jobdata.Job{Tool: jobdata.ToolImage, Workflow: "it-illustration", State: jobdata.Queued})
	for name, image := range map[string]string{
		"a file path":                  `C:\Users\you\Pictures\page.jpg`,
		"an id that nobody has":        "01941f2a-0000-7000-8000-0000000000ff",
		"a job that has not succeeded": queued,
	} {
		env := f.callEdit(t, map[string]any{"workflow": "image-edit", "image": image, "instruction": editText})
		e, _ := env["error"].(map[string]any)
		d, _ := e["details"].(map[string]any)
		next, _ := e["next_step"].(string)
		if env["ok"] != false || e["code"] != "INVALID_ARGUMENT" || d["field"] != "image" || !strings.Contains(next, "POST http://127.0.0.1:") || !strings.Contains(next, UploadsPath+" ") {
			t.Errorf("%s: %v", name, env)
		}
	}
	if got := seen.all(); len(got) != 0 {
		t.Errorf("the worker ran %d edit jobs, want 0", len(got))
	}
}

// TestUploadRefusals: the checks of the upload route, in their order, and
// the last size that passes with the first that fails.
func TestUploadRefusals(t *testing.T) {
	const token = "t0ken-of-the-test"
	f := newFilesEnv(t, token, nil)
	image := fixtureBytes(t)
	var form bytes.Buffer
	mw := multipart.NewWriter(&form)
	part, _ := mw.CreateFormFile("image", "page.jpg")
	_, _ = part.Write(image)
	_ = mw.Close()
	uploads := func() int {
		entries, _ := os.ReadDir(filepath.Join(f.container, "uploads"))
		return len(entries)
	}
	for _, c := range []struct {
		name  string
		body  []byte
		token string
		edit  func(r *http.Request)
		limit int
		want  int
	}{
		{"another Host", image, token, func(r *http.Request) { r.Host = "evil.example:80" }, 0, 403},
		{"a web page of another origin", image, token, func(r *http.Request) { r.Header.Set("Origin", "http://evil.example") }, 0, 403},
		{"no token", image, "", nil, 0, 401},
		{"a wrong token", image, "another", nil, 0, 401},
		{"GET", image, token, func(r *http.Request) { r.Method = http.MethodGet }, 0, 405},
		{"text", []byte("this is text"), token, nil, 0, 415},
		{"a form, not the bytes of the image", form.Bytes(), token, nil, 0, 415},
		{"one byte above the limit", image, token, nil, len(image) - 1, 413},
		{"the limit", image, token, nil, len(image), 201},
	} {
		before := uploads()
		t.Setenv("HORUS_UPLOAD_MAX_BYTES", "")
		if c.limit > 0 {
			t.Setenv("HORUS_UPLOAD_MAX_BYTES", strconv.Itoa(c.limit))
		}
		resp, body := f.post(t, c.body, c.token, c.edit)
		if resp.StatusCode != c.want {
			t.Errorf("%s: %d %s, want %d", c.name, resp.StatusCode, body, c.want)
		}
		if saved := uploads() - before; saved != map[bool]int{true: 1, false: 0}[c.want == 201] {
			t.Errorf("%s: %d files saved", c.name, saved)
		}
		if strings.Contains(string(body), token) {
			t.Errorf("%s: the answer holds the token", c.name)
		}
	}
}

// TestUploadOnTheLANListener: a device of the home network uploads at the
// LAN address, and the listener refuses another Host.
func TestUploadOnTheLANListener(t *testing.T) {
	const token = "t0ken-of-the-test"
	f := newFilesEnv(t, token, []string{"192.168.1.20"})
	port := f.host[strings.LastIndex(f.host, ":"):]
	lan := func(r *http.Request) { r.Host = "192.168.1.20" + port }
	if resp, body := f.post(t, fixtureBytes(t), token, lan); resp.StatusCode != 201 {
		t.Fatalf("an upload at the LAN address: %d %s", resp.StatusCode, body)
	}
	if resp, _ := f.post(t, fixtureBytes(t), token, nil); resp.StatusCode != 403 {
		t.Errorf("an upload at 127.0.0.1 of the LAN listener: %d, want 403", resp.StatusCode)
	}
}
