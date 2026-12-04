//go:build goal

// The parts of the oracles about speech: the sentences, the envelope of a
// tool result, the checks of an audio file on the host, the job rows in
// horus-db, the jobs of /api/summary, and the share of wrong words.
package goal

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode"
	"unicode/utf8"
)

// speechWorkflow is the speech workflow of the rows.
const speechWorkflow = "vi-speech"

// speechWithin is the longest wait for one call of generate_speech of one
// sentence. The first call also starts a speech worker (5 to 20 s).
const speechWithin = 5 * time.Minute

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
// give ok. The refusal of the stack today (BACKEND_UNAVAILABLE with
// details.stack true) is the outcome that is not built yet.
func failText(tool, way string, a toolAnswer) string {
	if a.Error == nil {
		return fmt.Sprintf("%s over %s: ok is false, and the envelope has no error", tool, way)
	}
	e := a.Error
	if e.Code == "BACKEND_UNAVAILABLE" && e.Details["stack"] == true {
		return fmt.Sprintf("not built: %s over %s answers BACKEND_UNAVAILABLE with details.stack true, so the stack does not run it: %s", tool, way, e.Message)
	}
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

// speak calls generate_speech of vi-speech with text and the default voice.
// The call gives no out_path, as most agents do: the file is a new .wav file
// in the output folder.
func speak(c mcpClient, text string) (toolAnswer, time.Duration, error) {
	return call(c, "generate_speech", map[string]any{"workflow": speechWorkflow, "text": text}, speechWithin)
}

// sentence gives the text of the sentence id of tests/speech/sentences.json:
// the sentences on which the limit of the share of wrong words was measured.
func sentence(t *testing.T, id string) string {
	t.Helper()
	var fixed struct {
		Sentences []struct{ ID, Text string } `json:"sentences"`
	}
	data, err := os.ReadFile(filepath.Join(suiteDir, "tests", "speech", "sentences.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &fixed); err != nil {
		t.Fatalf("tests/speech/sentences.json: %v", err)
	}
	for _, s := range fixed.Sentences {
		if s.ID == id {
			return s.Text
		}
	}
	t.Fatalf("tests/speech/sentences.json has no sentence %q", id)
	return ""
}

// needText ends the test when text is not inside text.min_chars and
// text.max_chars of describe_workflow of vi-speech, asked through c.
func needText(t *testing.T, c mcpClient, text string) {
	t.Helper()
	a, _, err := call(c, "describe_workflow", map[string]any{"workflow": speechWorkflow}, time.Minute)
	if err != nil {
		t.Fatalf("describe_workflow %s: %v", speechWorkflow, err)
	}
	if !a.OK {
		t.Fatal(failText("describe_workflow", "the stack", a))
	}
	limits, _ := a.Result["text"].(map[string]any)
	lo, okLo := limits["min_chars"].(float64)
	hi, okHi := limits["max_chars"].(float64)
	if !okLo || !okHi {
		t.Fatalf("describe_workflow %s has no text.min_chars and text.max_chars: %v", speechWorkflow, a.Result["text"])
	}
	if n := utf8.RuneCountInString(text); n < int(lo) || n > int(hi) {
		t.Fatalf("the sentence has %d characters, outside text.min_chars %d and text.max_chars %d of describe_workflow", n, int(lo), int(hi))
	}
}

// sharedHosts gives the host folders of HORUS_SHARED_DIRS of horus-api: the
// pairs <host folder>=<container folder>, separated by ";".
func sharedHosts(t *testing.T) []string {
	t.Helper()
	var out []string
	for _, pair := range strings.Split(stackSetting(t, "HORUS_SHARED_DIRS"), ";") {
		if i := strings.LastIndex(pair, "="); i > 0 {
			out = append(out, strings.TrimSpace(pair[:i]))
		}
	}
	return out
}

// inFolder tells if the path p is in the folder dir, on a host with
// Windows or POSIX paths.
func inFolder(p, dir string) bool {
	slash := func(s string) string { return strings.TrimSuffix(strings.ReplaceAll(s, `\`, "/"), "/") }
	p, dir = slash(p), slash(dir)
	return dir != "" && len(p) > len(dir) && p[len(dir)] == '/' && strings.EqualFold(p[:len(dir)], dir)
}

// wavProblems gives what is wrong with the first bytes head of a WAV file:
// a WAV file starts with "RIFF", a length of 4 bytes, then "WAVE".
func wavProblems(head []byte) []string {
	if len(head) < 12 || string(head[0:4]) != "RIFF" || string(head[8:12]) != "WAVE" {
		return []string{fmt.Sprintf("the file is not a WAV file: its first 12 bytes are %q, want \"RIFF\", 4 bytes, \"WAVE\"", head)}
	}
	return nil
}

// audioFile checks the audio file of a result r of generate_speech on the
// host: path is an absolute host path in a shared folder of the stack, the
// file is there with the size of bytes, and it is a WAV file. It gives the
// path ("" when the result has none) and what is wrong.
func audioFile(t *testing.T, r map[string]any) (string, []string) {
	t.Helper()
	p, _ := r["path"].(string)
	if p == "" {
		return "", []string{fmt.Sprintf("the result has no path: %s", keysOf(r))}
	}
	var bad []string
	shared := false
	for _, dir := range sharedHosts(t) {
		shared = shared || inFolder(p, dir)
	}
	if !filepath.IsAbs(p) || !shared {
		bad = append(bad, fmt.Sprintf("the path %s is not a host path in a shared folder of HORUS_SHARED_DIRS", shown(p)))
	}
	if !strings.HasSuffix(strings.ToLower(p), ".wav") || r["format"] != "wav" {
		bad = append(bad, fmt.Sprintf("the file %s has the format %v, want wav", shown(p), r["format"]))
	}
	f, err := os.Open(p)
	if err != nil {
		return p, append(bad, fmt.Sprintf("the file is not at the host path of the result: %v", err))
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return p, append(bad, err.Error())
	}
	if n, ok := r["bytes"].(float64); !ok || int64(n) != info.Size() {
		bad = append(bad, fmt.Sprintf("the file has %d bytes, but the result says %v", info.Size(), r["bytes"]))
	}
	head := make([]byte, 12)
	n, _ := io.ReadFull(f, head)
	return p, append(bad, wavProblems(head[:n])...)
}

// keysOf gives the keys of m, for a message.
func keysOf(m map[string]any) string {
	var keys []string
	for k := range m {
		keys = append(keys, k)
	}
	return "the keys are " + strings.Join(keys, ", ")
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

// jobRow is the part of a row of horus.jobs that the rows check.
type jobRow struct {
	tool, workQueue, state string
}

// readJob reads the row of the job id in horus-db of the real stack, with
// psql in the container horus-db. The suite only reads the job store.
func readJob(t *testing.T, id string) (jobRow, error) {
	t.Helper()
	if !jobIDForm.MatchString(id) {
		return jobRow{}, fmt.Errorf("the job id %q is not a UUID", id)
	}
	code, out := runProgram(t, suiteDir, nil, "docker", "exec", dbContainer, "psql", "-U", "horus", "-d", "horus", "-At", "-F", "\t",
		"-c", "select coalesce(tool, ''), coalesce(work_queue, ''), state from horus.jobs where id = '"+id+"'")
	if code != 0 {
		return jobRow{}, fmt.Errorf("psql in %s: exit code %d: %s", dbContainer, code, strings.TrimSpace(out))
	}
	out = strings.TrimSpace(strings.ReplaceAll(out, "\r\n", "\n"))
	if out == "" {
		return jobRow{}, fmt.Errorf("horus.jobs has no row with the id %s", id)
	}
	f := strings.Split(out, "\t")
	if len(f) != 3 || strings.Contains(out, "\n") {
		return jobRow{}, fmt.Errorf("psql gave %q, want one row of 3 fields", out)
	}
	return jobRow{tool: f[0], workQueue: f[1], state: f[2]}, nil
}

// summaryJobs gives each job of /api/summary of the main listener of the
// real stack: the list (running_jobs, queue or recent) of each job id.
func summaryJobs(t *testing.T) map[string]string {
	t.Helper()
	port := portOf(t, "HORUS_API_PORT", "8190")
	resp, err := (&http.Client{Timeout: 30 * time.Second}).Get("http://127.0.0.1:" + port + "/api/summary")
	if err != nil {
		t.Fatalf("/api/summary of the main listener: %v", withoutAddress(err))
	}
	defer resp.Body.Close()
	type job struct {
		ID string `json:"id"`
	}
	var v struct {
		Running []job `json:"running_jobs"`
		Queue   []job `json:"queue"`
		Recent  []job `json:"recent"`
	}
	if resp.StatusCode != http.StatusOK || json.NewDecoder(resp.Body).Decode(&v) != nil {
		t.Fatalf("/api/summary of the main listener: HTTP %d, or not JSON", resp.StatusCode)
	}
	out := map[string]string{}
	for list, jobs := range map[string][]job{"recent": v.Recent, "queue": v.Queue, "running_jobs": v.Running} {
		for _, j := range jobs {
			out[j.ID] = list
		}
	}
	return out
}

// limitRe finds the limit of the share of wrong words in the row speech-real
// of the text-to-speech spec.
var limitRe = regexp.MustCompile(`(?m)^\| ` + "`speech-real`" + ` \|.*share of wrong words of each sentence is at most ([0-9.]+)`)

// wrongWordLimit reads the limit from the row speech-real of
// docs/specs/2026-11-20-text-to-speech.md, so that the two specs keep one
// limit (the spec, "Ratified goal").
func wrongWordLimit(t *testing.T) float64 {
	t.Helper()
	spec, err := os.ReadFile(filepath.Join(suiteDir, "docs", "specs", "2026-11-20-text-to-speech.md"))
	if err != nil {
		t.Fatal(err)
	}
	m := limitRe.FindSubmatch(spec)
	if m == nil {
		t.Fatal("the row speech-real of docs/specs/2026-11-20-text-to-speech.md has no \"share of wrong words of each sentence is at most <limit>\"")
	}
	v, err := strconv.ParseFloat(string(m[1]), 64)
	if err != nil || v <= 0 || v >= 1 {
		t.Fatalf("the limit %q of the row speech-real is not a number between 0 and 1", m[1])
	}
	return v
}

// compose gives the text in the form NFC for the Latin letters: a base letter
// and a mark become one letter. Python (baseline.py) does the same with
// unicodedata.normalize.
func compose(s string) string {
	table := map[[2]rune]rune{}
	for _, p := range composePairs {
		table[[2]rune{p[0], p[1]}] = p[2]
	}
	var out []rune
	for _, r := range s {
		if n := len(out); n > 0 && r >= 0x300 && r <= 0x36F {
			if c, ok := table[[2]rune{out[n-1], r}]; ok {
				out[n-1] = c
				continue
			}
		}
		out = append(out, r)
	}
	return string(out)
}

var tagRe = regexp.MustCompile(`\[[^\]]*\]`)

// words gives the words of a text: no tags, NFC, lower case, no punctuation.
// It is the function `words` of tests/speech/baseline.py.
func words(text string) []string {
	text = strings.ToLower(compose(tagRe.ReplaceAllString(text, " ")))
	return strings.FieldsFunc(text, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) })
}

// wrongShare is the words of the text that the transcript does not have,
// divided by the words of the text. It is `wrong_share` of
// tests/speech/baseline.py, rounded to 3 digits: the share of wrong words of
// the row speech-real.
func wrongShare(text, transcript string) float64 {
	want := words(text)
	if len(want) == 0 {
		return 1
	}
	have := map[string]int{}
	for _, w := range words(transcript) {
		have[w]++
	}
	wrong := 0
	for _, w := range want {
		if have[w] > 0 {
			have[w]--
		} else {
			wrong++
		}
	}
	v, _ := strconv.ParseFloat(fmt.Sprintf("%.3f", float64(wrong)/float64(len(want))), 64)
	return v
}

// checkWrongShare fixes wrongShare against the values that
// tests/speech/baseline.py gives for the same pairs.
func checkWrongShare(t *testing.T) {
	t.Helper()
	cases := []struct {
		text, transcript string
		want             float64
	}{
		{"Máy chủ nhận yêu cầu, xử lý.", "máy chủ nhận yêu cầu xử lý", 0},
		{"Máy chủ nhận yêu cầu, xử lý.", "Mấy chủ nhận yêu cầu xử lý", 0.143},
		{"[cười] Thật ra lỗi này", "Thật ra lối này", 0.25},
		{"Máy chủ", "Máy chủ", 0}, // NFD input
		{"Máy chủ", "", 1},
		{"Xin chào", "chào chào chào", 0.5},
	}
	for _, c := range cases {
		if got := wrongShare(c.text, c.transcript); got != c.want {
			t.Errorf("wrongShare(%q, %q) = %v, want %v", c.text, c.transcript, got, c.want)
		}
	}
}
