// Tests of generate_music through the wiring of cmd/horus: the MCP server, the
// service and the real ComfyUI adapter, against the fake ComfyUI of comfytest
// (spec docs/specs/2026-12-25-generate-music.md).
package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hieplam/horus/internal/comfy/comfytest"
	"github.com/hieplam/horus/internal/mcpserver"
	"github.com/hieplam/horus/internal/settings"
)

// The three texts have two spaces, a tab, line ends and Vietnamese marks:
// horus must send each of them.
const (
	musicStyle  = "Acoustic folk,  nylon guitar\tand sáo trúc.\nWarm female voice"
	musicTheme  = " A hopeful morning  on the river: bến sông quê "
	musicLyrics = "[Verse]\nTrời vừa hửng sáng  trên bến sông\n\n[Chorus]\nƠi con thuyền ra khơi\n"
)

// outputFiles gives each file under the output folder.
func outputFiles(t *testing.T) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(settings.OutputDir(), func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			out = append(out, p)
		}
		if os.IsNotExist(err) {
			return nil
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// TestMusicTextAsWritten: ComfyUI gets the three texts of the caller byte for
// byte, with only the fixed labels of the model, and each other value of the
// call. The file of the result has the length of the request.
func TestMusicTextAsWritten(t *testing.T) {
	f := imageEnv(t)
	cs := connect(t, mcpserver.New(newImages(""), nil, nil), nil)
	base := map[string]any{"style": musicStyle, "theme": musicTheme, "lyrics": musicLyrics, "duration_seconds": 60, "bpm": 96, "key": "G major", "seed": 7}
	call := func(workflow string, more map[string]any) map[string]any {
		t.Helper()
		args := map[string]any{"workflow": workflow}
		for _, m := range []map[string]any{base, more} {
			for k, v := range m {
				args[k] = v
			}
		}
		env := envelopeOf(t, callTool(t, cs, "generate_music", args))
		if env["ok"] != true {
			t.Fatalf("%s: %v", workflow, env)
		}
		return env["result"].(map[string]any)
	}
	inputs := func(job, class string, want map[string]any) {
		t.Helper()
		got := nodeInputs(t, f, job, class)
		for k, v := range want {
			if got[k] != v {
				t.Errorf("%s, %s.%s:\n got  %q\n want %q", job, class, k, fmt.Sprint(got[k]), fmt.Sprint(v))
			}
		}
	}

	r := call("music-fast", map[string]any{"language": "vi"})
	inputs("job-1", "TextEncodeAceStepAudio1.5", map[string]any{"tags": musicStyle + "\n" + musicTheme, "lyrics": musicLyrics,
		"bpm": 96.0, "keyscale": "G major", "language": "vi", "duration": 60.0, "seed": 7.0})
	inputs("job-1", "EmptyAceStep1.5LatentAudio", map[string]any{"seconds": 60.0})
	inputs("job-1", "KSampler", map[string]any{"seed": 7.0})
	path, _ := r["path"].(string)
	if data, err := os.ReadFile(path); err != nil || !strings.HasPrefix(string(data), "fLaC") || filepath.Ext(path) != ".flac" || filepath.Base(filepath.Dir(path)) != "music-fast" {
		t.Errorf("no FLAC file at result.path %q: %v", path, err)
	}
	if r["duration_seconds"] != 60.0 || r["requested_seconds"] != 60.0 || r["seed"] != 7.0 || r["bpm"] != 96.0 || r["key"] != "G major" || r["language"] != "vi" || r["download_url"] != nil {
		t.Errorf("result: %v", r)
	}

	r = call("music-clear-voice", nil)
	inputs("job-2", "MiniMaxMusic3TextEncode", map[string]any{"caption": "Global Metadata: 96 BPM. G major. " + musicTheme + "\n" + musicStyle,
		"lyrics": musicLyrics, "max_duration": 60.0, "seed": 7.0})
	inputs("job-2", "KSampler", map[string]any{"seed": 7.0})
	if r["language"] != nil || r["duration_seconds"] != 60.0 {
		t.Errorf("result: %v", r)
	}

	// No lyrics: the tag of each model for music with no voice.
	call("music-fast", map[string]any{"lyrics": ""})
	inputs("job-3", "TextEncodeAceStepAudio1.5", map[string]any{"lyrics": "[Instrumental]", "language": "unknown"})
	call("music-clear-voice", map[string]any{"lyrics": nil})
	inputs("job-4", "MiniMaxMusic3TextEncode", map[string]any{"lyrics": "[Instrumental]"})
}

// TestMusicRefusalsDoNoWork: each row of "What generate_music refuses" of the
// spec gives INVALID_ARGUMENT with the field, the value and the limit.
// ComfyUI gets no request of any kind, and the output folder has no new file.
func TestMusicRefusalsDoNoWork(t *testing.T) {
	f := imageEnv(t)
	cs := connect(t, mcpserver.New(newImages(""), nil, nil), nil)
	for _, workflow := range []string{"music-fast", "music-clear-voice"} {
		for _, c := range []struct {
			field string
			value any
			limit string // the key of the limit in details
		}{
			{"style", "", "max"},
			{"theme", strings.Repeat("t", 5000), "max"},
			{"lyrics", strings.Repeat("l", 20000), "max"},
			{"duration_seconds", 480, "max"},
			{"duration_seconds", 301, "max"},
			{"language", "xx", "allowed"},
			{"bpm", 900, "max"},
			{"key", "H minor", "allowed"},
			{"seed", -1, "min"},
			{"workflow", "it-illustration", "allowed"},
			{"duration", 120, "arguments"},
			{"duration_seconds", "two minutes", "problems"},
			{"bpm", 96.5, "problems"},
		} {
			args := map[string]any{"workflow": workflow, "style": musicStyle, c.field: c.value}
			res := callTool(t, cs, "generate_music", args)
			e, _ := envelopeOf(t, res)["error"].(map[string]any)
			details, _ := e["details"].(map[string]any)
			next, _ := e["next_step"].(string)
			_, limit := details[c.limit]
			_, got := details["got"]
			if !res.IsError || e["code"] != "INVALID_ARGUMENT" || e["action_by"] != "caller" || details["field"] != c.field || !limit || !got || next == "" {
				t.Errorf("%s with %s=%.20v:\n got  %v\n want INVALID_ARGUMENT with the field, got and %s", workflow, c.field, c.value, e, c.limit)
			}
			if c.field == "workflow" && !strings.HasPrefix(next, "Call generate_image with workflow='it-illustration'") {
				t.Errorf("a workflow of the kind image: next_step %q", next)
			}
		}
		res := callTool(t, cs, "generate_music", map[string]any{"workflow": workflow})
		if e, _ := envelopeOf(t, res)["error"].(map[string]any); e["code"] != "INVALID_ARGUMENT" || e["message"] != "style is required" {
			t.Errorf("a call with no style: %v", e)
		}
	}
	if n, files := f.Requests(), outputFiles(t); n != 0 || len(files) != 0 {
		t.Fatalf("the refused calls did work: %d requests to ComfyUI, files %v; want none", n, files)
	}
	// 300 seconds is the last length that passes: the limit is not lower.
	env := envelopeOf(t, callTool(t, cs, "generate_music", map[string]any{"workflow": "music-fast", "style": musicStyle, "duration_seconds": 300}))
	if r, _ := env["result"].(map[string]any); env["ok"] != true || r["duration_seconds"] != 300.0 {
		t.Errorf("300 seconds: %v", env)
	}
}

// TestShortMusicIsAnError: a file of 2 seconds for a request of 60 is
// GENERATION_FAILED with action_by retry and both lengths, and horus keeps no
// file. A file that is no FLAC file is an error too.
func TestShortMusicIsAnError(t *testing.T) {
	f := imageEnv(t)
	cs := connect(t, mcpserver.New(newImages(""), nil, nil), nil)
	for _, workflow := range []string{"music-fast", "music-clear-voice"} {
		for _, mode := range []string{comfytest.Short, comfytest.NotFLAC, comfytest.OOM} {
			f.SetMode(mode)
			res := callTool(t, cs, "generate_music", map[string]any{"workflow": workflow, "style": musicStyle, "lyrics": musicLyrics, "duration_seconds": 60})
			env := envelopeOf(t, res)
			e, _ := env["error"].(map[string]any)
			details, _ := e["details"].(map[string]any)
			next, _ := e["next_step"].(string)
			code := "GENERATION_FAILED"
			if mode == comfytest.OOM {
				code = "OUT_OF_MEMORY"
			}
			if !res.IsError || env["ok"] != false || env["result"] != nil || e["code"] != code || e["retryable"] != true || !strings.HasPrefix(next, "Call generate_music again") {
				t.Errorf("%s, %s: %v; want %s and a next_step that says to call again", workflow, mode, env, code)
			}
			if mode == comfytest.Short && (e["action_by"] != "retry" || details["duration_seconds"] != 2.0 || details["requested_seconds"] != 60.0) {
				t.Errorf("%s: %v; want action_by retry and the lengths 2 and 60", workflow, e)
			}
		}
	}
	if files := outputFiles(t); len(files) != 0 {
		t.Errorf("horus kept %v", files)
	}
}

// TestMusicFreesTheMemoryFirst: horus sends one POST /free before each job of
// music-clear-voice, whose manifest asks for it, and none for music-fast.
func TestMusicFreesTheMemoryFirst(t *testing.T) {
	f := imageEnv(t)
	cs := connect(t, mcpserver.New(newImages(""), nil, nil), nil)
	for i, c := range []struct {
		workflow string
		frees    int // the count before the job goes in
	}{{"music-fast", 0}, {"music-clear-voice", 1}, {"music-clear-voice", 2}, {"music-fast", 2}} {
		if env := envelopeOf(t, callTool(t, cs, "generate_music", map[string]any{"workflow": c.workflow, "style": musicStyle})); env["ok"] != true {
			t.Fatalf("%s: %v", c.workflow, env)
		}
		if got := f.Job(fmt.Sprintf("job-%d", i+1)).Frees; got != c.frees {
			t.Errorf("job %d, %s: %d POST /free before it, want %d", i+1, c.workflow, got, c.frees)
		}
	}
	if f.Frees() != 2 {
		t.Errorf("%d POST /free in all, want 2", f.Frees())
	}
}
