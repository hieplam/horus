//go:build goal

package goal

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// pngSubject is the subject of the image of the row: a short flat vector
// scene in the form of the examples of describe_workflow of it-illustration.
const pngSubject = "A clean flat vector illustration with dark navy outlines and flat pastel fills. On the left, a mint-green " +
	"server box sends sun-yellow envelopes onto a lilac conveyor belt. On the right, a sky-blue laptop takes them off the belt. " +
	"The background is plain very pale blue. The picture contains no text of any kind: no letters, no digits, no symbols and no logos."

// pngSide is the width and the height of the image: the smallest side of
// it-illustration, so that the GPU of the PC makes it in the least time.
const pngSide = 512

// pngMagic is the first 8 bytes of each PNG file.
var pngMagic = []byte("\x89PNG\r\n\x1a\n")

// TestPngToClient is the oracle of the row png-to-client: an agent on
// another device gets the PNG on its own disk, byte for byte the file that
// horus wrote on the PC.
//
// The suite calls generate_image of it-illustration over the LAN listener of
// the real stack, at the LAN address of the PC, with the real ComfyUI. While
// the job waits or runs, it finds the job in /api/summary of the main
// listener, and asks the download route for it: a job that has not
// succeeded. When the call ends, it downloads download_url with the token
// into a scratch folder, and compares the SHA-256 of the download with the
// SHA-256 of the PNG at path on the PC. Then 3 more bad downloads: no token,
// an unknown job id, and a job id with path characters (the container path
// of the same PNG behind "../"). Each bad download gets its status code, and
// no byte of a PNG.
func TestPngToClient(t *testing.T) {
	needReady(t)
	token := stackToken(t)
	lan := lanAddress(t)
	mainPort := portOf(t, "HORUS_API_PORT", "8190")
	lanBase := "http://" + lan + ":" + portOf(t, "HORUS_API_LAN_PORT", "8191")
	hide := func(s string) string { return strings.ReplaceAll(s, lan, "<LAN address>") }

	sess, err := openSession(lanBase+"/mcp", token)
	if err != nil {
		t.Fatalf("the LAN listener at the LAN address of the PC gives no session: %v. The .env of the stack needs HORUS_API_LAN_BIND=0.0.0.0 and HORUS_API_HOSTS (docs/setup.md#serve-the-home-network)", err)
	}
	defer sess.close()

	// The call of generate_image, in the background.
	before := activeJobs(t, mainPort)
	type answer struct {
		raw json.RawMessage
		err error
	}
	answers := make(chan answer, 1)
	var ended atomic.Bool
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	started := time.Now()
	go func() {
		raw, err := sess.callTool(ctx, "generate_image", map[string]any{"workflow": "it-illustration", "subject": pngSubject,
			"width": pngSide, "height": pngSide})
		ended.Store(true)
		answers <- answer{raw, err}
	}()

	// Bad download 4: the job of the call while it waits or runs.
	jobID, state := newActiveJob(t, mainPort, before, &ended)
	notDone := badGet(t, lanBase+"/files/"+url.PathEscape(jobID), token)
	after := activeJobs(t, mainPort)
	if _, still := after[jobID]; !still {
		t.Errorf("the job of the call ended while the suite asked for its PNG, so the case does not test a job that has not succeeded: run the row again")
	}
	t.Logf("the job of the call is %s before and %s after its download", state, after[jobID])

	// The result of the call.
	a := <-answers
	if a.err != nil {
		t.Fatalf("generate_image over the LAN listener: %v", hide(a.err.Error()))
	}
	r := imageResult(t, a.raw)
	t.Logf("generate_image over the LAN listener: ok after %s, job_id %s, %v bytes", time.Since(started).Round(time.Second), r["job_id"], r["bytes"])
	pcPath, _ := r["path"].(string)
	if pcPath == "" {
		t.Fatalf("the result of generate_image has no path: %v", r)
	}
	t.Cleanup(func() {
		if !t.Failed() {
			_ = os.Remove(pcPath) // the PNG of the suite, in the shared folder of the owner
		}
	})
	if r["job_id"] != jobID {
		t.Errorf("the job_id of the result is %v, but the job of the call in /api/summary was %s", r["job_id"], jobID)
	}
	raw, has := r["download_url"]
	if !has {
		t.Fatalf("the result of generate_image has no field download_url: %s", keysOf(r))
	}
	downloadURL, _ := raw.(string)
	want := lanBase + "/files/" + jobID
	if downloadURL != want {
		t.Fatalf("download_url is %q, want %q", hide(fmt.Sprint(raw)), hide(want))
	}
	t.Logf("download_url: %s", hide(downloadURL))

	// The good download: the PNG on the disk of the client, then the SHA-256
	// of both files.
	reached := 0
	client := filepath.Join(t.TempDir(), "download.png")
	resp, body := get(t, downloadURL, token)
	switch {
	case resp.StatusCode != http.StatusOK:
		t.Errorf("GET download_url with the token: HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	default:
		name := pcPath[strings.LastIndexAny(pcPath, `/\`)+1:]
		for k, v := range map[string]string{"Content-Type": "image/png", "Cache-Control": "no-store",
			"Content-Length": fmt.Sprint(len(body)), "Content-Disposition": `attachment; filename="` + name + `"`} {
			if got := resp.Header.Get(k); got != v {
				t.Errorf("the download has the header %s: %q, want %q", k, got, v)
			}
		}
		if err := os.WriteFile(client, body, 0o644); err != nil {
			t.Fatal(err)
		}
		onPC, onClient := sha256Of(t, pcPath), sha256Of(t, client)
		t.Logf("the SHA-256 of the PNG that horus wrote on the PC: %s", onPC)
		t.Logf("the SHA-256 of the PNG on the disk of the client:  %s (%d bytes)", onClient, len(body))
		if onPC != onClient {
			t.Errorf("the download is not the PNG that horus wrote on the PC")
		} else {
			reached++
		}
	}
	t.Logf("PNG files that reached the client through the download route: %d", reached)

	// Bad downloads 1 to 3.
	traversal := strings.Repeat("../", 8) + strings.TrimPrefix(containerPath(t, pcPath), "/")
	refusals := []struct {
		fault string
		got   refusal
		want  int
	}{
		{"no token", badGet(t, downloadURL, ""), http.StatusUnauthorized},
		{"an unknown job id", badGet(t, lanBase+"/files/"+newJobID(t), token), http.StatusNotFound},
		{"a job id with path characters (the container path of the PNG behind ../)", badGet(t, lanBase+"/files/"+url.PathEscape(traversal), token), http.StatusNotFound},
		{"a job that has not succeeded (" + state + ")", notDone, http.StatusNotFound},
	}
	refused := 0
	for _, c := range refusals {
		switch {
		case c.got.status != c.want:
			t.Errorf("%s: HTTP %d, want %d", c.fault, c.got.status, c.want)
		case c.got.png:
			t.Errorf("%s: HTTP %d, but the answer has PNG bytes", c.fault, c.got.status)
		default:
			refused++
		}
		t.Logf("%s: HTTP %d, %d bytes, PNG bytes: %v: %s", c.fault, c.got.status, c.got.size, c.got.png, c.got.text)
	}
	t.Logf("bad downloads refused, with no byte of a PNG: %d of %d", refused, len(refusals))
}

// callTool calls the tool name with args, with a progress token, and gives
// the result of the call. It waits until ctx ends: a call of generate_image
// takes minutes.
func (s *mcpSession) callTool(ctx context.Context, name string, args map[string]any) (json.RawMessage, error) {
	s.next++
	params := map[string]any{"name": name, "arguments": args, "_meta": map[string]any{"progressToken": "png-to-client"}}
	req, err := mcpPost(s.url, s.token, s.id, map[string]any{"jsonrpc": "2.0", "id": s.next, "method": "tools/call", "params": params}, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req.WithContext(ctx))
	if err != nil {
		return nil, fmt.Errorf("tools/call %s: no HTTP answer: %w", name, withoutAddress(err))
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("tools/call %s: HTTP %d: %s", name, resp.StatusCode, strings.TrimSpace(string(b)))
	}
	return rpcResult(resp, s.next)
}

// imageResult gives the result of an envelope of generate_image with
// ok=true, or ends the test.
func imageResult(t *testing.T, raw json.RawMessage) map[string]any {
	t.Helper()
	var res struct {
		IsError           bool `json:"isError"`
		StructuredContent struct {
			OK     bool            `json:"ok"`
			Result map[string]any  `json:"result"`
			Error  json.RawMessage `json:"error"`
		} `json:"structuredContent"`
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		t.Fatalf("the answer of generate_image is not a tool result: %v", err)
	}
	if res.IsError || !res.StructuredContent.OK || res.StructuredContent.Result == nil {
		t.Fatalf("generate_image over the LAN listener failed: %s", res.StructuredContent.Error)
	}
	return res.StructuredContent.Result
}

// keysOf gives the keys of m, for a message.
func keysOf(m map[string]any) string {
	var keys []string
	for k := range m {
		keys = append(keys, k)
	}
	return "the keys are " + strings.Join(keys, ", ")
}

// summaryJob is one job of /api/summary of the Horus UI.
type summaryJob struct {
	ID     string `json:"id"`
	Caller string `json:"caller"`
}

// activeJobs gives the state (queued or running) of each job that waits or
// runs now, by its id, from /api/summary of the main listener of the real
// stack.
func activeJobs(t *testing.T, mainPort string) map[string]string {
	t.Helper()
	resp, err := (&http.Client{Timeout: 30 * time.Second}).Get("http://127.0.0.1:" + mainPort + "/api/summary")
	if err != nil {
		t.Fatalf("/api/summary of the main listener: %v", withoutAddress(err))
	}
	defer resp.Body.Close()
	var v struct {
		Running []summaryJob `json:"running_jobs"`
		Queue   []summaryJob `json:"queue"`
	}
	if resp.StatusCode != http.StatusOK || json.NewDecoder(resp.Body).Decode(&v) != nil {
		t.Fatalf("/api/summary of the main listener: HTTP %d, or not JSON", resp.StatusCode)
	}
	out := map[string]string{}
	for _, j := range v.Queue {
		out[j.ID] = "queued"
	}
	for _, j := range v.Running {
		out[j.ID] = "running"
	}
	return out
}

// newActiveJob waits until a job that was not in before waits or runs, and
// gives its id and its state. It ends the test when the call ended first, or
// after 2 minutes.
func newActiveJob(t *testing.T, mainPort string, before map[string]string, ended *atomic.Bool) (id, state string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Minute)
	for {
		var found []string
		now := activeJobs(t, mainPort)
		for id := range now {
			if _, old := before[id]; !old {
				found = append(found, id)
			}
		}
		switch {
		case len(found) == 1:
			return found[0], now[found[0]]
		case len(found) > 1:
			t.Fatalf("%d new jobs wait or run in the real stack: the row needs the stack without other calls", len(found))
		case ended.Load():
			t.Fatal("the call of generate_image ended before its job showed in /api/summary")
		case time.Now().After(deadline):
			t.Fatal("no job of the call of generate_image waits or runs in /api/summary after 2 minutes")
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// refusal is the answer to a bad download.
type refusal struct {
	status int
	size   int
	png    bool   // the body has the signature of a PNG
	text   string // the first line of the body
}

// get sends GET url with the bearer token ("" = no Authorization header),
// and gives the response and its body.
func get(t *testing.T, u, token string) (*http.Response, []byte) {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, u, nil)
	if err != nil {
		t.Fatal(err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := (&http.Client{Timeout: 2 * time.Minute}).Do(req)
	if err != nil {
		t.Fatalf("GET /files/: no HTTP answer: %v", withoutAddress(err))
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("GET /files/: %v", withoutAddress(err))
	}
	return resp, body
}

// badGet sends one bad download, and gives the answer.
func badGet(t *testing.T, u, token string) refusal {
	t.Helper()
	resp, body := get(t, u, token)
	first, _, _ := strings.Cut(strings.TrimSpace(string(body)), "\n")
	if resp.Header.Get("Content-Type") == "image/png" {
		first = "(PNG bytes)"
	}
	if len(first) > 160 {
		first = first[:160] + "..."
	}
	return refusal{status: resp.StatusCode, size: len(body), png: bytes.Contains(body, pngMagic), text: first}
}

// sha256Of gives the SHA-256 of the file at p as hex.
func sha256Of(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read %s: %v", filepath.Base(p), err)
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// containerPath gives the path in the containers of the stack of the host
// path p, by the pairs <host folder>=<container folder> of
// HORUS_SHARED_DIRS of horus-api.
func containerPath(t *testing.T, p string) string {
	t.Helper()
	slash := func(s string) string { return strings.TrimSuffix(strings.ReplaceAll(s, `\`, "/"), "/") }
	host := slash(p)
	for _, pair := range strings.Split(stackSetting(t, "HORUS_SHARED_DIRS"), ";") {
		i := strings.LastIndex(pair, "=")
		if i <= 0 {
			continue
		}
		dir := slash(strings.TrimSpace(pair[:i]))
		if len(host) > len(dir) && host[len(dir)] == '/' && strings.EqualFold(host[:len(dir)], dir) {
			return strings.TrimSuffix(strings.TrimSpace(pair[i+1:]), "/") + host[len(dir):]
		}
	}
	t.Fatalf("the path of the PNG is in no shared folder of HORUS_SHARED_DIRS of %s", apiContainer)
	return ""
}

// newJobID gives a job id in the form of the ids of horus (a UUIDv7) that no
// job has: the time now and 74 random bits.
func newJobID(t *testing.T) string {
	t.Helper()
	var b [16]byte
	if _, err := rand.Read(b[6:]); err != nil {
		t.Fatal(err)
	}
	ms := uint64(time.Now().UnixMilli())
	for i := 0; i < 6; i++ {
		b[i] = byte(ms >> (8 * (5 - i)))
	}
	b[6] = 0x70 | b[6]&0x0f
	b[8] = 0x80 | b[8]&0x3f
	h := hex.EncodeToString(b[:])
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:32]
}
