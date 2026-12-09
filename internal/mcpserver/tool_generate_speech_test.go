// Tests of the tool generate_speech as a handler, with a fake of the speak
// service. The service itself is tested in internal/speak. The whole path
// with the fake speech worker is tested in cmd/horus (speech_test.go) and
// in tests/mcp_contract.py.
package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hieplam/horus/internal/herr"
	"github.com/hieplam/horus/internal/speak"
)

// fakeSpeech is a fake of the speak service. Speak records the request,
// sends one progress report and returns result or err.
type fakeSpeech struct {
	mu     sync.Mutex
	reqs   []speak.Request
	result *speak.Result
	err    error
	stops  int // the calls of StopWorkers
}

func (f *fakeSpeech) StopWorkers() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.stops++
}

func (f *fakeSpeech) Speak(ctx context.Context, r speak.Request, o speak.Options) (*speak.Result, error) {
	f.mu.Lock()
	f.reqs = append(f.reqs, r)
	f.mu.Unlock()
	if f.err != nil {
		return nil, f.err
	}
	o.Report(ctx, 0, 0, "making the speech file")
	return f.result, nil
}

func TestGenerateSpeechToolCallsTheService(t *testing.T) {
	useRepoWorkflows(t)
	speech := &fakeSpeech{result: &speak.Result{Workflow: "vi-speech", Voice: "Mai Anh", Path: "/x/a.mp3", Bytes: 9, Format: "mp3",
		AudioSeconds: 3.2, Transcript: "Xin chào.", Seconds: 6.1, StartedWorker: true}}
	got := make(chan string, 16)
	cs := connect(t, New(&fakeImages{}, nil, speech), &mcp.ClientOptions{ProgressNotificationHandler: func(_ context.Context, r *mcp.ProgressNotificationClientRequest) {
		got <- r.Params.Message
	}})
	params := &mcp.CallToolParams{Name: "generate_speech", Arguments: json.RawMessage(
		`{"workflow": "vi-speech", "text": "Xin chào [cười] bạn.", "voice": "Mai Anh"}`)}
	params.SetProgressToken("tok-speech")
	res, err := cs.CallTool(context.Background(), params)
	if err != nil {
		t.Fatal(err)
	}
	env := envelopeOf(t, res)
	r, _ := env["result"].(map[string]any)
	if res.IsError || r["transcript"] != "Xin chào." || r["path"] != "/x/a.mp3" || r["started_worker"] != true || r["audio_seconds"] != 3.2 {
		t.Fatalf("got %v", env)
	}
	text := res.Content[0].(*mcp.TextContent).Text
	order := []string{`"workflow"`, `"voice"`, `"path"`, `"bytes"`, `"format"`, `"audio_seconds"`, `"transcript"`, `"seconds"`, `"started_worker"`}
	last := -1
	for _, k := range order {
		i := strings.Index(text, k)
		if i < last {
			t.Fatalf("the key %s is not in the order of the spec: %s", k, text)
		}
		last = i
	}
	if len(speech.reqs) != 1 {
		t.Fatalf("requests %v", speech.reqs)
	}
	q := speech.reqs[0]
	if q.Workflow != "vi-speech" || q.Text != "Xin chào [cười] bạn." || q.Voice == nil || *q.Voice != "Mai Anh" {
		t.Fatalf("request %+v", q)
	}
	if m := nextProgress(t, got); m != "making the speech file" {
		t.Fatalf("progress: %q", m)
	}

	// The optional arguments are nil without a value, and a horus error is the envelope.
	speech.err = herr.New("WORKFLOW_NOT_INSTALLED", "parts of the speech setup are missing: ffmpeg", map[string]any{"missing": []string{"ffmpeg"}})
	env = envelopeOf(t, callTool(t, cs, "generate_speech", map[string]any{"workflow": "vi-speech", "text": "Xin chào."}))
	if e, _ := env["error"].(map[string]any); env["ok"] != false || e["code"] != "WORKFLOW_NOT_INSTALLED" {
		t.Fatalf("got %v", env)
	}
	if q := speech.reqs[1]; q.Voice != nil {
		t.Fatalf("request without the optional arguments %+v", q)
	}
}

// TestGenerateSpeechArgumentsNameNoSpeechSetup: the caller gives a text and a
// voice. No argument names an engine, Python, ffmpeg or the loudness (the
// goal row speech-hidden).
func TestGenerateSpeechArgumentsNameNoSpeechSetup(t *testing.T) {
	tl := generateSpeech(nil, nil)
	names := []string{}
	for _, a := range tl.args {
		names = append(names, a.name)
		text := strings.ToLower(a.name + " " + a.desc)
		for _, word := range []string{"engine", "python", "ffmpeg", "ffprobe", "loudness", "lufs", "venv", "vieneu", "whisper"} {
			if strings.Contains(text, word) {
				t.Errorf("the argument %s names %q: %s", a.name, word, a.desc)
			}
		}
	}
	if strings.Join(names, ",") != "workflow,text,voice" {
		t.Fatalf("arguments %v", names)
	}
}

// Check is the argument check of the real speak service: it reads the
// manifest of the workflow and starts no speech worker.
func (f *fakeSpeech) Check(r speak.Request) (speak.Plan, error) {
	return speak.New(nil, nil).Check(r)
}

// TestGenerateSpeechToolRefusesOutPath: a call with out_path or overwrite gets
// INVALID_ARGUMENT that names the argument, and the service makes no file
// (ADR 0054).
func TestGenerateSpeechToolRefusesOutPath(t *testing.T) {
	useRepoWorkflows(t)
	speech := &fakeSpeech{result: &speak.Result{Workflow: "vi-speech", Path: "/x/a.wav"}}
	cs := connect(t, New(&fakeImages{}, nil, speech), nil)
	for _, name := range []string{"out_path", "overwrite"} {
		env := envelopeOf(t, callTool(t, cs, "generate_speech", map[string]any{"workflow": "vi-speech", "text": "Xin chào.", name: "/x/a.wav"}))
		er, _ := env["error"].(map[string]any)
		if env["ok"] != false || er["code"] != "INVALID_ARGUMENT" || !strings.Contains(fmt.Sprint(er["message"]), name) {
			t.Errorf("%s: envelope %v, want INVALID_ARGUMENT that names %s", name, env, name)
		}
	}
	if n := len(speech.reqs); n != 0 {
		t.Errorf("the speech service ran %d times, want 0", n)
	}
}
