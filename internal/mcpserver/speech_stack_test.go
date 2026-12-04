// The setup of a speech workflow in the stack (spec
// docs/specs/2026-12-04-speech-in-the-stack.md, "The setup of a speech
// workflow in the stack"; ADR 0047). horus-api lists, installs and removes
// the model files of the speech workflow in the speech models folder, and
// changes no other folder.
package mcpserver

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"sync/atomic"
	"testing"

	"github.com/hieplam/horus/internal/provision"
	"github.com/hieplam/horus/internal/settings"
)

// zeroBody gives n bytes of zero, one block at a time.
type zeroBody struct{ left int64 }

func (z *zeroBody) Read(p []byte) (int, error) {
	if z.left <= 0 {
		return 0, io.EOF
	}
	n := int64(len(p))
	if n > z.left {
		n = z.left
	}
	clear(p[:n])
	z.left -= n
	return int(n), nil
}

// fakeHub is the fake download server: it serves the body of the size that
// the request names. Its client is the Downloader of the test: it fetches
// the URL of each file through the server, writes the body to <dest>.part,
// checks the size, and renames the file, as internal/download does. It cannot
// check the SHA-256: the bodies are not the real model files.
type fakeHub struct {
	srv  *httptest.Server
	hits atomic.Int64
}

func newFakeHub(t *testing.T) *fakeHub {
	t.Helper()
	h := &fakeHub{}
	h.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n, err := strconv.ParseInt(r.URL.Query().Get("bytes"), 10, 64)
		if err != nil {
			http.Error(w, "no bytes", http.StatusBadRequest)
			return
		}
		h.hits.Add(1)
		w.Header().Set("Content-Length", strconv.FormatInt(n, 10))
		io.Copy(w, &zeroBody{left: n})
	}))
	t.Cleanup(h.srv.Close)
	return h
}

func (h *fakeHub) Download(ctx context.Context, f provision.Fetch, out io.Writer) (bool, error) {
	if err := os.MkdirAll(filepath.Dir(f.Dest), 0o755); err != nil {
		return false, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		fmt.Sprintf("%s/file?bytes=%d&u=%s", h.srv.URL, f.Bytes, url.QueryEscape(f.URL)), nil)
	if err != nil {
		return false, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	part, err := os.Create(f.Dest + ".part")
	if err != nil {
		return false, err
	}
	n, err := io.Copy(part, resp.Body)
	if cerr := part.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return false, err
	}
	if n != f.Bytes {
		return false, fmt.Errorf("%s has %d bytes, want %d", f.Dest, n, f.Bytes)
	}
	return false, os.Rename(f.Dest+".part", f.Dest)
}

// speechStack is a stack of the test: the workflows folder with vi-speech,
// a speech folder with a venv and a worker file, a models folder with one
// ComfyUI file, an output folder, and the MCP client of horus-api.
type speechStack struct {
	hub                                       *fakeHub
	speechDir, models, outputs, workflowsRoot string
}

// others are the folders that install_workflow of a speech workflow must not
// change: the models folder of the stack, the output folder, the workflows
// folder and the speech folder outside models/.
func (s *speechStack) others() map[string]string {
	return map[string]string{"models": s.models, "outputs": s.outputs, "workflows": s.workflowsRoot, "speech folder": s.speechDir}
}

// snapshot gives path -> "size modtime" of each file in each other folder,
// without models/ of the speech folder.
func (s *speechStack) snapshot(t *testing.T) map[string]string {
	t.Helper()
	skip := filepath.Join(s.speechDir, "models")
	out := map[string]string{}
	for name, root := range s.others() {
		filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if p == skip {
					return filepath.SkipDir
				}
				return nil
			}
			fi, err := d.Info()
			if err != nil {
				return err
			}
			out[name+": "+p] = fmt.Sprintf("%d %d", fi.Size(), fi.ModTime().UnixNano())
			return nil
		})
	}
	return out
}

// changed counts the files that a call made, changed or deleted: the paths
// whose entry is not the same in before and after.
func changed(before, after map[string]string) int {
	n := 0
	for p, v := range after {
		if before[p] != v {
			n++
		}
	}
	for p := range before {
		if _, ok := after[p]; !ok {
			n++
		}
	}
	return n
}

// speechFiles gives each file that is now in the speech models folder, as a
// path relative to it with "/", and its size.
func speechFiles(t *testing.T, dir string) map[string]int64 {
	t.Helper()
	out := map[string]int64{}
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		fi, err := d.Info()
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		out[filepath.ToSlash(rel)] = fi.Size()
		return nil
	})
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return out
}

// TestInstallSpeechWorkflowInStack: the model tools of horus-api in the stack
// list, install and remove vi-speech, with the consent rules of an image
// workflow. install_workflow downloads only the model files of models.json,
// through the fake download server, into the speech models folder, and it
// changes no file in another folder. The log has the measurements that the goal
// suite of the spec reads: one line for each file that the test finds in the
// speech models folder after the call, and the count of the changed files
// outside it.
func TestInstallSpeechWorkflowInStack(t *testing.T) {
	root := t.TempDir()
	flows := filepath.Join(root, "workflows")
	if err := os.MkdirAll(filepath.Join(flows, "vi-speech"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"manifest.json", "models.json"} {
		data, err := os.ReadFile(filepath.Join("..", "..", "workflows", "vi-speech", name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(flows, "vi-speech", name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	s := &speechStack{hub: newFakeHub(t), speechDir: filepath.Join(root, "speech"), models: filepath.Join(root, "models"),
		outputs: filepath.Join(root, "outputs"), workflowsRoot: flows}
	for p, body := range map[string]string{
		filepath.Join(s.speechDir, "venv", "pyvenv.cfg"): "home = /usr/bin",
		filepath.Join(s.speechDir, "worker.py"):          "# the speech worker",
		filepath.Join(s.models, "vae", "flux2-vae.bin"):  "an image model file",
		filepath.Join(s.outputs, "vi-speech", "old.wav"): "an old audio file",
	} {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("HORUS_ROOT", root)
	t.Setenv("HORUS_WORKFLOWS_DIR", flows)
	t.Setenv("HORUS_SPEECH_DIR", s.speechDir)
	t.Setenv("HORUS_AUTOSTART", "0")
	settings.Reset()
	t.Cleanup(settings.Reset)

	svc := provision.New(diskFiles{s.models}, s.hub, downComfy{}, diskFiles{s.models}, "").SpeechModelsOnly()
	cs := connect(t, NewWith(&fakeImages{}, svc, nil, Options{Models: ModelsOf(s.models, hostModels, "windows")}), nil)
	modelsDir := filepath.Join(s.speechDir, "models")

	state := func() string {
		res, _ := envelopeOf(t, callTool(t, cs, "list_workflows", map[string]any{}))["result"].(map[string]any)
		rows, _ := res["workflows"].([]any)
		for _, r := range rows {
			if m := r.(map[string]any); m["name"] == "vi-speech" {
				if m["kind"] != "speech" {
					t.Errorf("list_workflows gives vi-speech the kind %v, want speech", m["kind"])
				}
				return m["install_state"].(string)
			}
		}
		return "no row"
	}
	if got := state(); got != "not_installed" {
		t.Fatalf("before the install: install_state %s, want not_installed", got)
	}

	// The consent rules stay: no setup step, and the license first.
	code, d, _ := errorOf(t, envelopeOf(t, callTool(t, cs, "install_workflow", map[string]any{"workflow": "vi-speech"})))
	steps, _ := d["steps"].([]any)
	if code != "LICENSE_CONFIRMATION_REQUIRED" || len(steps) == 0 {
		t.Fatalf("without consent: %s %v, want LICENSE_CONFIRMATION_REQUIRED with the steps", code, d)
	}
	for _, x := range steps {
		if st := x.(map[string]any); st["kind"] != "file" || st["command"] != nil {
			t.Errorf("the plan has the step %v, want only model files: no Python, no FFmpeg, no venv", st)
		}
	}
	if n := s.hub.hits.Load(); n != 0 {
		t.Fatalf("the tool downloaded %d file(s) before the license consent", n)
	}
	if files := speechFiles(t, modelsDir); len(files) != 0 {
		t.Fatalf("the speech models folder has %v before the consent", files)
	}

	before := s.snapshot(t)
	env := envelopeOf(t, callTool(t, cs, "install_workflow", map[string]any{"workflow": "vi-speech", "accept_license": true}))
	outside := changed(before, s.snapshot(t))
	r, _ := env["result"].(map[string]any)
	if env["ok"] != true || r["install_state"] != "installed" || r["already_installed"] != false {
		t.Fatalf("install: %v", env)
	}
	written := speechFiles(t, modelsDir)
	if n := int(s.hub.hits.Load()); n != len(written) || n != len(r["files"].([]any)) {
		t.Errorf("the server gave %d files, the folder has %d, the result lists %d", n, len(written), len(r["files"].([]any)))
	}
	var names []string
	for name := range written {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		t.Logf("speech model file: %s %d", name, written[name])
	}
	t.Logf("changed outside the speech models folder: %d", outside)
	if outside != 0 {
		t.Errorf("install_workflow changed %d file(s) outside the speech models folder", outside)
	}
	if got := state(); got != "installed" {
		t.Errorf("after the install: install_state %s, want installed", got)
	}

	// A second call keeps the files.
	hits := s.hub.hits.Load()
	env = envelopeOf(t, callTool(t, cs, "install_workflow", map[string]any{"workflow": "vi-speech", "accept_license": true}))
	if r, _ := env["result"].(map[string]any); env["ok"] != true || r["already_installed"] != true || s.hub.hits.Load() != hits {
		t.Errorf("second install: %v, %d new downloads", env, s.hub.hits.Load()-hits)
	}

	// uninstall_workflow removes only those model files.
	before = s.snapshot(t)
	code, d, _ = errorOf(t, envelopeOf(t, callTool(t, cs, "uninstall_workflow", map[string]any{"workflow": "vi-speech"})))
	if planned, _ := d["files"].([]any); code != "CONFIRMATION_REQUIRED" || len(planned) != len(written) {
		t.Fatalf("remove plan: %s with %d files, want CONFIRMATION_REQUIRED with %d", code, len(planned), len(written))
	}
	if left := speechFiles(t, modelsDir); len(left) != len(written) {
		t.Fatalf("the plan changed the speech models folder: %d files, want %d", len(left), len(written))
	}
	env = envelopeOf(t, callTool(t, cs, "uninstall_workflow", map[string]any{"workflow": "vi-speech", "confirm": true}))
	if env["ok"] != true {
		t.Fatalf("remove: %v", env)
	}
	if left := speechFiles(t, modelsDir); len(left) != 0 {
		t.Errorf("after the remove the speech models folder has %v", left)
	}
	if n := changed(before, s.snapshot(t)); n != 0 {
		t.Errorf("uninstall_workflow changed %d file(s) outside the speech models folder", n)
	}
	if got := state(); got != "not_installed" {
		t.Errorf("after the remove: install_state %s, want not_installed", got)
	}
}
