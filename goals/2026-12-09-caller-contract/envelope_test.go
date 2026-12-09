//go:build goal

// The parts of the oracles about one tool call: the envelope of a tool
// result, the arguments of each call, the download of the file of a job,
// and the files that a row deletes when it passes.
package goal

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// The arguments of the calls of the rows. The subject is short, so that one
// image takes the time of a cold start at most. The seed differs in each
// call, so that no call gets the job of an earlier call (the idempotency
// key, ADR 0027).
const (
	imageWorkflow  = "it-illustration"
	imageSubject   = "A flat vector illustration of a paper plane over a blue grid, white background"
	speechWorkflow = "vi-speech"
	speechText     = "Xin chào, đây là bài kiểm tra của horus."
	imageWithin    = 15 * time.Minute
	speechWithin   = 5 * time.Minute
)

// imageArgs gives the arguments of generate_image with the seed seed: no
// out_path, as each caller of the spec.
func imageArgs(seed int64) map[string]any {
	return map[string]any{"workflow": imageWorkflow, "subject": imageSubject, "seed": seed, "width": 512, "height": 512}
}

// seedOf gives a seed of this run: the clock, so that a second run of the
// suite does not get the job of the first run.
func seedOf(n int64) int64 { return time.Now().Unix()*10 + n }

// toolAnswer is the envelope of a tool result: structuredContent of the
// answer to tools/call.
type toolAnswer struct {
	OK     bool           `json:"ok"`
	Result map[string]any `json:"result"`
	Error  *struct {
		Code     string         `json:"code"`
		ActionBy string         `json:"action_by"`
		Message  string         `json:"message"`
		NextStep string         `json:"next_step"`
		Details  map[string]any `json:"details"`
	} `json:"error"`
}

// answerOf reads the envelope from the result of tools/call.
func answerOf(tool string, raw json.RawMessage) (toolAnswer, error) {
	var res struct {
		StructuredContent *toolAnswer `json:"structuredContent"`
	}
	if err := json.Unmarshal(raw, &res); err != nil || res.StructuredContent == nil {
		return toolAnswer{}, fmt.Errorf("the answer of %s is not a tool result with structuredContent: %.300s", tool, raw)
	}
	return *res.StructuredContent, nil
}

// failText gives the text of a call of tool over the way way that did not
// give ok.
func failText(tool, way string, a toolAnswer) string {
	if a.Error == nil {
		return fmt.Sprintf("%s over %s: ok is false, and the envelope has no error", tool, way)
	}
	e := a.Error
	return fmt.Sprintf("%s over %s failed: %s (action_by %s): %s. next_step: %s", tool, way, e.Code, e.ActionBy, e.Message, e.NextStep)
}

// call calls tool with args through c, and gives its envelope and the time
// of the call.
func call(c mcpClient, tool string, args map[string]any, within time.Duration) (toolAnswer, time.Duration, error) {
	ctx, cancel := context.WithTimeout(context.Background(), within)
	defer cancel()
	start := time.Now()
	raw, err := c.callTool(ctx, tool, args)
	took := time.Since(start)
	if err != nil {
		return toolAnswer{}, took, err
	}
	a, err := answerOf(tool, raw)
	return a, took, err
}

// keysOf gives the keys of m, for a failure text.
func keysOf(m map[string]any) string {
	var keys []string
	for k := range m {
		keys = append(keys, k)
	}
	return "the keys are " + strings.Join(keys, ", ")
}

// inFolder tells if the path p is in the folder dir, with no case on
// Windows.
func inFolder(p, dir string) bool {
	rel, err := filepath.Rel(dir, p)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

// shown gives the path p for the output of the suite: the home folder of the
// user is "~", so that the output can go into a pull request.
func shown(p string) string {
	if home, err := os.UserHomeDir(); err == nil && home != "" && inFolder(p, home) {
		return "~" + p[len(home):]
	}
	return p
}

// keepOnFailure deletes each file of paths at the end of the test, when the
// test passed. When a check failed, it keeps the files and prints their
// paths.
func keepOnFailure(t *testing.T, paths ...string) {
	t.Cleanup(func() {
		for _, p := range paths {
			if p == "" {
				continue
			}
			if t.Failed() {
				t.Logf("kept for the failed check: %s", shown(p))
				continue
			}
			_ = os.Remove(p)
		}
	})
}

// jobIDForm is the form of a job id of horus: a UUID in lower case.
var jobIDForm = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// fileKind is what the row expects of a file of a job: the Content-Type of
// the download route and the first bytes of the file.
type fileKind struct {
	contentType string
	magic       []byte
}

var (
	pngFile = fileKind{"image/png", []byte("\x89PNG\r\n\x1a\n")}
	wavFile = fileKind{"audio/wav", []byte("RIFF")}
)

// checkDownload checks the result r of a call over the way way that ended
// with ok: its job_id has the form of a horus job id; download_url is
// wantBase + "/files/" + job_id; GET download_url with the token gives HTTP
// 200, the Content-Type of kind, and the bytes of the file at the path of
// the result on the PC. It gives the problems, and the path of the result.
func checkDownload(t *testing.T, way string, r map[string]any, wantBase, token string, kind fileKind) (string, []string) {
	t.Helper()
	var bad []string
	path, _ := r["path"].(string)
	jobID, _ := r["job_id"].(string)
	if !jobIDForm.MatchString(jobID) {
		return path, append(bad, fmt.Sprintf("the result has no job_id in the form of a UUID: %v (%s)", r["job_id"], keysOf(r)))
	}
	raw, has := r["download_url"]
	if !has {
		return path, append(bad, "the result has no field download_url: "+keysOf(r))
	}
	got, _ := raw.(string)
	if want := wantBase + "/files/" + jobID; got != want {
		return path, append(bad, fmt.Sprintf("download_url is %v, want %q", raw, want))
	}
	req, err := http.NewRequest(http.MethodGet, got, nil)
	if err != nil {
		return path, append(bad, err.Error())
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := (&http.Client{Timeout: 2 * time.Minute}).Do(req)
	if err != nil {
		return path, append(bad, fmt.Sprintf("GET download_url: no HTTP answer: %v", withoutAddress(err)))
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return path, append(bad, fmt.Sprintf("GET download_url: %v", withoutAddress(err)))
	}
	if resp.StatusCode != http.StatusOK {
		return path, append(bad, fmt.Sprintf("GET download_url with the token: HTTP %d: %.300s", resp.StatusCode, strings.TrimSpace(string(body))))
	}
	if ct := resp.Header.Get("Content-Type"); ct != kind.contentType {
		bad = append(bad, fmt.Sprintf("the answer of download_url has Content-Type %q, want %q", ct, kind.contentType))
	}
	if !strings.HasPrefix(string(body), string(kind.magic)) {
		bad = append(bad, fmt.Sprintf("the body of the answer does not start with the bytes of a %s file", kind.contentType))
	}
	onPC, err := os.ReadFile(path)
	if err != nil {
		return path, append(bad, fmt.Sprintf("the file at the path of the result on the PC: %v", err))
	}
	a, b := sha256.Sum256(onPC), sha256.Sum256(body)
	if a != b {
		bad = append(bad, fmt.Sprintf("the download (SHA-256 %s, %d bytes) is not the file at the path of the result (SHA-256 %s, %d bytes)",
			hex.EncodeToString(b[:]), len(body), hex.EncodeToString(a[:]), len(onPC)))
	}
	t.Logf("%s: job_id %s, download_url %s, %d bytes, the same SHA-256 as %s: %v", way, jobID, got, len(body), shown(path), a == b)
	return path, bad
}
