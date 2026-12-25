// Tests of the download route GET /files/<job id> (files.go) and of
// download_url in the result of generate_image. The server runs on the job
// queue of queue_test.go: the real service internal/jobs on the in-memory
// job store, and a fake worker that writes the PNG at the container path.
// Each test makes its token at run time.
package mcpserver

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hieplam/horus/internal/generate"
	"github.com/hieplam/horus/internal/jobdata"
	"github.com/hieplam/horus/internal/jobs"
)

// filesEnv is /mcp and the download route of one listener, in front of a
// server of the stack, as horus api serves them.
type filesEnv struct {
	*httpEnv
	base string // http://127.0.0.1:<port>
}

// newFilesEnv starts /mcp and the download route of the main listener, or of
// the LAN listener when hosts is not nil, with the token token. wrap wraps
// the job store.
func newFilesEnv(t *testing.T, token string, hosts []string, wrap ...func(jobs.Store) jobs.Store) *filesEnv {
	t.Helper()
	e := newStackEnv(t, jobs.Config{}, wrap...)
	srv := httptest.NewUnstartedServer(nil)
	port := srv.Listener.Addr().(*net.TCPAddr).Port
	c := HTTPConfig{Token: token, Ports: []int{port}}
	if hosts != nil {
		c = HTTPConfig{Token: token, LAN: &LANConfig{Hosts: hosts, Port: port}}
	}
	mux := http.NewServeMux()
	mux.Handle("/mcp", NewHTTP(e.images, noFilesSetup{}, nil, e.opts, c))
	mux.Handle(FilesPrefix, NewFiles(e.opts.Queue, c))
	mux.Handle(UploadsPath, NewUploads(c))
	srv.Config.Handler = mux
	srv.Start()
	t.Cleanup(func() {
		srv.CloseClientConnections()
		srv.Close()
	})
	return &filesEnv{httpEnv: &httpEnv{stackEnv: e, url: srv.URL + "/mcp", host: srv.Listener.Addr().String(), token: token}, base: srv.URL}
}

// get sends GET <base><path> with the bearer token ("" = none). edit changes
// the request before it goes.
func (f *filesEnv) get(t *testing.T, path, token string, edit func(r *http.Request)) (*http.Response, []byte) {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, f.base+path, nil)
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
	body, _ := io.ReadAll(resp.Body)
	return resp, body
}

// insert puts a job of the test into the job store, and gives its id.
func (f *filesEnv) insert(t *testing.T, j jobdata.Job) string {
	t.Helper()
	id, err := jobs.NewID(time.Now(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	j.ID = id
	if err := f.store.Insert(context.Background(), j); err != nil {
		t.Fatal(err)
	}
	return id
}

// succeeded is a job of generate_image that succeeded with the PNG at the
// container path p.
func succeeded(p string) jobdata.Job {
	result, _ := json.Marshal(map[string]any{"path": p, "bytes": 8})
	return jobdata.Job{Tool: jobdata.ToolImage, Workflow: "it-illustration", Backend: jobdata.BackendComfyUI, State: jobdata.Succeeded,
		CreatedAt: time.Now(), Result: result}
}

// pngSig is the signature of a PNG file: the fake worker writes it.
var pngSig = []byte("\x89PNG\r\n\x1a\n")

// TestFilesDownload: a call of generate_image over HTTP gets download_url at
// the Host header of the call. GET download_url with the token sends the
// PNG at the container path of the job, with the headers of the spec. The 4
// bad downloads of the goal row png-to-client each get their status code
// and no byte of the PNG: no token, an unknown job id, a job id with path
// characters (the container path of the same PNG behind ../), and a job that
// has not succeeded.
func TestFilesDownload(t *testing.T) {
	f := newFilesEnv(t, rand.Text(), nil)
	f.worker(t, nil)
	cs, err := f.client(t)
	if err != nil {
		t.Fatal(err)
	}
	env := envelopeOf(t, callTool(t, cs, "generate_image", map[string]any{"workflow": "it-illustration", "subject": testSubject}))
	r, ok := env["result"].(map[string]any)
	if !ok || env["ok"] != true {
		t.Fatalf("generate_image over HTTP: %v", env)
	}
	id, _ := r["job_id"].(string)
	if want := "http://" + f.host + "/files/" + id; r["download_url"] != want {
		t.Fatalf("download_url %v, want %s", r["download_url"], want)
	}
	j, err := f.store.Get(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	var done struct {
		Path string `json:"path"`
	}
	if err := json.Unmarshal(j.Result, &done); err != nil {
		t.Fatal(err)
	}
	container := done.Path

	resp, body := f.get(t, "/files/"+id, f.token, nil)
	onDisk, err := os.ReadFile(container)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK || !bytes.Equal(body, onDisk) {
		t.Fatalf("GET download_url: %d %q, want 200 and the %d bytes of the PNG", resp.StatusCode, body, len(onDisk))
	}
	name := filepath.Base(container)
	for k, v := range map[string]string{"Content-Type": "image/png", "Content-Length": "8", "Cache-Control": "no-store",
		"Content-Disposition": `attachment; filename="` + name + `"`} {
		if got := resp.Header.Get(k); got != v {
			t.Errorf("the header %s: %q, want %q", k, got, v)
		}
	}

	// A job that has not succeeded: a call that waits, with no worker.
	waiting := newFilesEnv(t, f.token, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	waiting.start(ctx, map[string]any{"workflow": "it-illustration", "subject": testSubject})
	deadline := time.Now().Add(5 * time.Second)
	var queued jobdata.Job
	for {
		if sum, _ := waiting.store.Summary(context.Background(), time.Time{}); len(sum.QueuedJobs) == 1 {
			queued = sum.QueuedJobs[0]
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("no queued job after 5 s")
		}
		time.Sleep(10 * time.Millisecond)
	}

	traversal := strings.Repeat("../", 12) + strings.TrimPrefix(container, "/")
	for _, c := range []struct {
		name  string
		env   *filesEnv
		path  string
		token string
		want  int
		text  string
	}{
		{"no token", f, "/files/" + id, "", http.StatusUnauthorized, "needs the header Authorization"},
		{"an unknown job id", f, "/files/" + f.newID(t), f.token, http.StatusNotFound, "no job has the id"},
		{"a job id with path characters", f, "/files/" + url.PathEscape(traversal), f.token, http.StatusNotFound, "takes the id of a job of horus"},
		{"a job that has not succeeded", waiting, "/files/" + queued.ID, f.token, http.StatusNotFound, "is queued, not succeeded"},
	} {
		resp, body := c.env.get(t, c.path, c.token, nil)
		if resp.StatusCode != c.want || bytes.Contains(body, pngSig) || !strings.Contains(string(body), c.text) {
			t.Errorf("%s: %d %q, want %d that says %q, and no byte of the PNG", c.name, resp.StatusCode, body, c.want, c.text)
		}
		if c.want == http.StatusUnauthorized && !strings.HasPrefix(resp.Header.Get("WWW-Authenticate"), "Bearer") {
			t.Errorf("%s: 401 without WWW-Authenticate: Bearer", c.name)
		}
	}
}

// newID gives a new job id that no job has.
func (f *filesEnv) newID(t *testing.T) string {
	t.Helper()
	id, err := jobs.NewID(time.Now(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// TestFilesRefusals: each job that has no PNG for the route gets 404 with a
// text that says which check failed, and horus sends no byte of a file: a
// job of another tool, a job that failed, a result without a path, a path
// outside the shared folders (also after "..", and a folder whose name only
// starts with the name of the shared folder), the shared folder itself, and
// a PNG that is not on the disk. A route that is not GET /files/<job id>
// gets 404 or 405.
func TestFilesRefusals(t *testing.T) {
	f := newFilesEnv(t, rand.Text(), nil)
	outside := filepath.ToSlash(t.TempDir()) + "/secret.png"
	up, err := filepath.Rel(f.container, outside)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(outside, pngSig, 0o644); err != nil {
		t.Fatal(err)
	}
	inside := f.container + "/kept.png"
	if err := os.WriteFile(inside, pngSig, 0o644); err != nil {
		t.Fatal(err)
	}
	failed := succeeded(inside)
	failed.State, failed.Result = jobdata.Failed, nil
	speech := succeeded(inside)
	speech.Tool = "generate_other"
	noPath := succeeded(inside)
	noPath.Result = []byte(`{"bytes":8}`)
	for _, c := range []struct {
		name, text string
		job        jobdata.Job
	}{
		{"a job of another tool", "is a job of generate_other, not of generate_image, edit_image, generate_speech or generate_music", speech},
		{"a job that failed", "is failed, not succeeded", failed},
		{"a result without a path", "has no path of a PNG", noPath},
		{"a path outside the shared folders", "is not in a shared folder", succeeded(outside)},
		{"a path that leaves the shared folder with ..", "is not in a shared folder", succeeded(f.container + "/" + filepath.ToSlash(up))},
		{"a folder whose name starts with the name of the shared folder", "is not in a shared folder", succeeded(f.container + "-other/kept.png")},
		{"the shared folder itself", "is not in a shared folder", succeeded(f.container)},
		{"a PNG that is not on the disk", "is not on the disk", succeeded(f.container + "/gone.png")},
		{"a folder in the shared folder", "is not a file", succeeded(f.container)},
	} {
		if c.name == "a folder in the shared folder" {
			if err := os.MkdirAll(f.container+"/sub", 0o755); err != nil {
				t.Fatal(err)
			}
			c.job = succeeded(f.container + "/sub")
		}
		id := f.insert(t, c.job)
		resp, body := f.get(t, "/files/"+id, f.token, nil)
		if resp.StatusCode != http.StatusNotFound || bytes.Contains(body, pngSig) || !strings.Contains(string(body), c.text) {
			t.Errorf("%s: %d %q, want 404 that says %q, and no byte of a file", c.name, resp.StatusCode, body, c.text)
		}
	}
	// The same file through a job that succeeded: the checks, not the file,
	// refused the jobs above.
	if resp, body := f.get(t, "/files/"+f.insert(t, succeeded(inside)), f.token, nil); resp.StatusCode != http.StatusOK || !bytes.Equal(body, pngSig) {
		t.Errorf("a job that succeeded with the PNG in the shared folder: %d %q, want 200 and the PNG", resp.StatusCode, body)
	}

	id := f.insert(t, succeeded(inside))
	for _, c := range []struct {
		name, method, path string
		want               int
	}{
		{"a POST", http.MethodPost, "/files/" + id, http.StatusMethodNotAllowed},
		{"a path under the job id", http.MethodGet, "/files/" + id + "/x", http.StatusNotFound},
		{"no job id", http.MethodGet, "/files/", http.StatusNotFound},
		{"an id in upper case", http.MethodGet, "/files/" + strings.ToUpper(id), http.StatusNotFound},
	} {
		req, err := http.NewRequest(c.method, f.base+c.path, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+f.token)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != c.want || bytes.Contains(body, pngSig) {
			t.Errorf("%s: %d %q, want %d and no byte of the PNG", c.name, resp.StatusCode, body, c.want)
		}
	}
}

// downGet is a job store whose Get fails while down is true, as when
// horus-db does not answer.
type downGet struct {
	jobs.Store
	down *atomic.Bool
}

func (d downGet) Get(ctx context.Context, id string) (jobdata.Job, error) {
	if d.down.Load() {
		return jobdata.Job{}, errors.New("dial tcp horus-db:5432: connect: connection refused")
	}
	return d.Store.Get(ctx, id)
}

// TestFilesStoreDown: when the job store does not answer, the route gets
// 503, and its text does not have the error of the database.
func TestFilesStoreDown(t *testing.T) {
	var down atomic.Bool
	f := newFilesEnv(t, rand.Text(), nil, func(s jobs.Store) jobs.Store { return downGet{s, &down} })
	if err := os.WriteFile(f.container+"/kept.png", pngSig, 0o644); err != nil {
		t.Fatal(err)
	}
	id := f.insert(t, succeeded(f.container+"/kept.png"))
	down.Store(true)
	resp, body := f.get(t, "/files/"+id, f.token, nil)
	if resp.StatusCode != http.StatusServiceUnavailable || !strings.Contains(string(body), "horus-db does not answer") || strings.Contains(string(body), "5432") {
		t.Errorf("the job store is down: %d %q, want 503 that names horus-db, without the error of the database", resp.StatusCode, body)
	}
	down.Store(false)
	if resp, _ := f.get(t, "/files/"+id, f.token, nil); resp.StatusCode != http.StatusOK {
		t.Errorf("the job store is up again: %d, want 200", resp.StatusCode)
	}
}

// TestFilesGuard: the route runs the checks of /mcp of its listener first,
// in the same order: the Host header (403), the Origin header (403), then
// the token (401). On the LAN listener, only a listed host and the LAN port
// get in, and download_url names that host.
func TestFilesGuard(t *testing.T) {
	f := newFilesEnv(t, rand.Text(), nil)
	png := f.insert(t, succeeded(f.container+"/kept.png"))
	if err := os.WriteFile(f.container+"/kept.png", pngSig, 0o644); err != nil {
		t.Fatal(err)
	}
	port := strings.Split(f.host, ":")[1]
	for _, c := range []struct {
		name  string
		token string
		edit  func(r *http.Request)
		want  int
	}{
		{"the right request", f.token, nil, http.StatusOK},
		{"localhost", f.token, func(r *http.Request) { r.Host = "localhost:" + port }, http.StatusOK},
		{"a wrong token", rand.Text(), nil, http.StatusUnauthorized},
		{"a wrong Host and no token", "", func(r *http.Request) { r.Host = "evil.example:" + port }, http.StatusForbidden},
		{"a LAN Host on the main listener", f.token, func(r *http.Request) { r.Host = "192.168.1.20:" + port }, http.StatusForbidden},
		{"a foreign Origin and no token", "", func(r *http.Request) { r.Header.Set("Origin", "http://evil.example") }, http.StatusForbidden},
	} {
		if resp, body := f.get(t, "/files/"+png, c.token, c.edit); resp.StatusCode != c.want {
			t.Errorf("main listener, %s: %d %q, want %d", c.name, resp.StatusCode, body, c.want)
		}
	}

	lan := newFilesEnv(t, rand.Text(), []string{"192.168.1.20"})
	lan.worker(t, nil)
	lport := strings.Split(lan.host, ":")[1]
	listed := func(r *http.Request) { r.Host = "192.168.1.20:" + lport }
	cs, err := lanClient(t, lan, "192.168.1.20:"+lport)
	if err != nil {
		t.Fatal(err)
	}
	env := envelopeOf(t, callTool(t, cs, "generate_image", map[string]any{"workflow": "it-illustration", "subject": testSubject}))
	r, _ := env["result"].(map[string]any)
	id, _ := r["job_id"].(string)
	if want := "http://192.168.1.20:" + lport + "/files/" + id; r["download_url"] != want {
		t.Fatalf("download_url on the LAN listener: %v, want %s", r["download_url"], want)
	}
	for _, c := range []struct {
		name  string
		token string
		edit  func(r *http.Request)
		want  int
	}{
		{"a listed host", lan.token, listed, http.StatusOK},
		{"no token", "", listed, http.StatusUnauthorized},
		{"a host that is not listed", lan.token, func(r *http.Request) { r.Host = "evil.example:" + lport }, http.StatusForbidden},
		{"the Host of the main listener", lan.token, func(r *http.Request) { r.Host = "127.0.0.1:" + lport }, http.StatusForbidden},
	} {
		if resp, body := lan.get(t, "/files/"+id, c.token, c.edit); resp.StatusCode != c.want {
			t.Errorf("LAN listener, %s: %d %q, want %d", c.name, resp.StatusCode, body, c.want)
		}
	}
}

// hostAs is an http.RoundTripper that adds the bearer token and sends the
// Host header host.
type hostAs struct{ token, host string }

func (h hostAs) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+h.token)
	r.Host = h.host
	return http.DefaultTransport.RoundTrip(r)
}

// lanClient connects the Go MCP client to the LAN listener of f with the
// Host header host.
func lanClient(t *testing.T, f *filesEnv, host string) (*mcp.ClientSession, error) {
	t.Helper()
	tr := &mcp.StreamableClientTransport{Endpoint: f.url, HTTPClient: &http.Client{Transport: hostAs{f.token, host}}, MaxRetries: -1}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "files-test", Version: "0"}, nil).Connect(context.Background(), tr, nil)
	if err == nil {
		t.Cleanup(func() { _ = cs.Close() })
	}
	return cs, err
}

// TestDownloadURLNotOverHTTP: in the stack, over stdio (the in-memory
// transport of the tests), the result of generate_image has download_url at
// 127.0.0.1 of the port of horus api (ADR 0054). On the direct path, the field
// download_url is null.
func TestDownloadURLNotOverHTTP(t *testing.T) {
	e := newStackEnv(t, jobs.Config{})
	e.worker(t, nil)
	env := e.call(t, context.Background(), map[string]any{"workflow": "it-illustration", "subject": testSubject})
	r, ok := env["result"].(map[string]any)
	id, _ := r["job_id"].(string)
	if want := "http://127.0.0.1:8190/files/" + id; !ok || r["download_url"] != want {
		t.Errorf("the stack over stdio: download_url %v, want %s: %v", r["download_url"], want, env)
	}

	images := &fakeImages{result: &generate.Result{Workflow: "it-illustration", Path: "/x/a.png", Bytes: 8, JobID: "job-1"}}
	d := connect(t, New(images, nil, nil), nil)
	env = envelopeOf(t, callTool(t, d, "generate_image", map[string]any{"workflow": "it-illustration", "subject": testSubject}))
	r, ok = env["result"].(map[string]any)
	if v, has := r["download_url"]; !ok || !has || v != nil {
		t.Errorf("the direct path: download_url %v (present: %v), want null: %v", v, has, env)
	}
}

// TestDownloadURLAndFileName: the pure parts of the route.
func TestDownloadURLAndFileName(t *testing.T) {
	if u := downloadURL("192.168.1.20:8191", "01a1f866-0d00-7fff-bfff-ffffffffffff"); u == nil || *u != "http://192.168.1.20:8191/files/01a1f866-0d00-7fff-bfff-ffffffffffff" {
		t.Errorf("downloadURL: %v", u)
	}
	if u := downloadURL("", "01a1f866-0d00-7fff-bfff-ffffffffffff"); u != nil {
		t.Errorf("downloadURL without a host: %v, want nil", *u)
	}
	if got := fileName("a \"b\"\\c\r\n.png"); got != "a _b__c__.png" {
		t.Errorf("fileName: %q", got)
	}
}

// TestFilesDownloadAudio: a call of generate_speech over HTTP gets
// download_url at the Host header of the call, and GET download_url with the
// token sends the audio file byte for byte with the Content-Type of the end
// of its name (ADR 0049). A job of generate_speech whose file has another
// end gets 404, and the route sends no byte of the file. Over stdio,
// download_url is null.
func TestFilesDownloadAudio(t *testing.T) {
	f := newFilesEnv(t, rand.Text(), nil)
	f.speechWorker(t, wavRun(nil))
	speech := &fakeSpeech{}
	srv := httptest.NewUnstartedServer(nil)
	port := srv.Listener.Addr().(*net.TCPAddr).Port
	c := HTTPConfig{Token: f.token, Ports: []int{port}}
	mux := http.NewServeMux()
	mux.Handle("/mcp", NewHTTP(f.images, noFilesSetup{}, speech, f.opts, c))
	mux.Handle(FilesPrefix, NewFiles(f.opts.Queue, c))
	srv.Config.Handler = mux
	srv.Start()
	t.Cleanup(func() {
		srv.CloseClientConnections()
		srv.Close()
	})
	tr := &mcp.StreamableClientTransport{Endpoint: srv.URL + "/mcp", HTTPClient: &http.Client{Transport: bearer{f.token}}, MaxRetries: -1}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "files-test", Version: "0"}, nil).Connect(context.Background(), tr, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	env := callSpeech(t, context.Background(), cs, map[string]any{"workflow": "vi-speech", "text": speechTestText})
	r, _ := env["result"].(map[string]any)
	id, _ := r["job_id"].(string)
	want := "http://" + srv.Listener.Addr().String() + "/files/" + id
	if env["ok"] != true || r["download_url"] != want {
		t.Fatalf("download_url %v, want %s (%v)", r["download_url"], want, env)
	}
	onDisk, err := os.ReadFile(f.container + "/vi-speech/" + hostBase(fmt.Sprint(r["path"])))
	if err != nil {
		t.Fatal(err)
	}
	req, _ := http.NewRequest(http.MethodGet, want, nil)
	req.Header.Set("Authorization", "Bearer "+f.token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "audio/wav" || !bytes.Equal(body, onDisk) {
		t.Errorf("GET download_url: %d %q %q, want 200, audio/wav and the %d bytes of the file", resp.StatusCode, resp.Header.Get("Content-Type"), body, len(onDisk))
	}

	// The end of the name gives the type: .mp3 is audio/mpeg. Another end
	// gets 404 and no byte.
	mp3 := []byte("ID3 fake mp3")
	txt := []byte("SECRET-TEXT")
	for name, data := range map[string][]byte{"a.mp3": mp3, "note.txt": txt, "noend": txt} {
		if err := os.WriteFile(f.container+"/"+name, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	speechJob := func(name string) jobdata.Job {
		j := succeeded(f.container + "/" + name)
		j.Tool, j.Workflow, j.Backend = jobdata.ToolSpeech, "vi-speech", jobdata.BackendSpeech
		return j
	}
	resp, body = f.get(t, "/files/"+f.insert(t, speechJob("a.mp3")), f.token, nil)
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "audio/mpeg" || !bytes.Equal(body, mp3) {
		t.Errorf("an .mp3 file: %d %q %q, want 200, audio/mpeg and the file", resp.StatusCode, resp.Header.Get("Content-Type"), body)
	}
	for _, name := range []string{"note.txt", "noend"} {
		resp, body = f.get(t, "/files/"+f.insert(t, speechJob(name)), f.token, nil)
		if resp.StatusCode != http.StatusNotFound || bytes.Contains(body, txt) || !strings.Contains(string(body), "does not end with .png, .wav, .mp3 or .flac") {
			t.Errorf("the file %s: %d %q, want 404 that says the end is not allowed, and no byte of the file", name, resp.StatusCode, body)
		}
	}

	// Over stdio, download_url is at 127.0.0.1 of the port of horus api.
	stdio := f.speechSession(t, speech)
	env = callSpeech(t, context.Background(), stdio, map[string]any{"workflow": "vi-speech", "text": speechTestText})
	r, _ = env["result"].(map[string]any)
	id, _ = r["job_id"].(string)
	if want := "http://127.0.0.1:8190/files/" + id; env["ok"] != true || r["download_url"] != want {
		t.Errorf("over stdio: download_url %v, want %s: %v", r["download_url"], want, env)
	}
}

// TestFilesWithoutTokenServesTheFile: with no HORUS_API_TOKEN, the download
// route sends the file with no bearer token (ADR 0054). Its Host and Origin
// checks still run (TestFilesGuard).
func TestFilesWithoutTokenServesTheFile(t *testing.T) {
	f := newFilesEnv(t, "", nil)
	file := f.container + "/kept.png"
	if err := os.WriteFile(file, pngSig, 0o644); err != nil {
		t.Fatal(err)
	}
	resp, body := f.get(t, "/files/"+f.insert(t, succeeded(file)), "", nil)
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "image/png" || !bytes.Equal(body, pngSig) {
		t.Errorf("no token: %d %q %q, want 200, image/png and the file", resp.StatusCode, resp.Header.Get("Content-Type"), body)
	}
}
