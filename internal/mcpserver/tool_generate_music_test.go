package mcpserver

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/hieplam/horus/internal/generate"
)

// TestGenerateMusicGivesTheArgumentsToTheService: each argument goes to the
// service as the caller wrote it, and an absent one stays absent.
func TestGenerateMusicGivesTheArgumentsToTheService(t *testing.T) {
	useRepoWorkflows(t)
	images := &fakeImages{songResult: &generate.MusicResult{Workflow: "music-fast", Path: "/out/a.flac", DurationSeconds: 60, RequestedSeconds: 60, Seed: 7, JobID: "job-1"}}
	cs := connect(t, New(images, nil, nil), nil)
	env := envelopeOf(t, callTool(t, cs, "generate_music", map[string]any{"workflow": "music-fast", "style": " s ", "theme": "t\n", "lyrics": "l",
		"duration_seconds": 60.5, "language": "vi", "bpm": 96, "key": "G major", "seed": 7}))
	r, _ := env["result"].(map[string]any)
	if env["ok"] != true || r["path"] != "/out/a.flac" || r["duration_seconds"] != 60.0 || r["seed"] != 7.0 {
		t.Fatalf("envelope %v", env)
	}
	if u, has := r["download_url"]; !has || u != nil {
		t.Errorf("download_url %v, want null", u)
	}
	_ = envelopeOf(t, callTool(t, cs, "generate_music", map[string]any{"workflow": "music-fast", "style": "s"}))
	if len(images.songs) != 2 {
		t.Fatalf("%d requests, want 2", len(images.songs))
	}
	a, b := images.songs[0], images.songs[1]
	if a.Style != " s " || a.Theme != "t\n" || a.Lyrics != "l" || a.DurationSeconds != json.Number("60.5") || *a.Language != "vi" || a.BPM != int64(96) || *a.Key != "G major" || a.Seed != int64(7) {
		t.Errorf("the request %+v", a)
	}
	if b.Theme != "" || b.Lyrics != "" || b.DurationSeconds != nil || b.Language != nil || b.BPM != nil || b.Key != nil || b.Seed != nil {
		t.Errorf("the request of a call with a style alone %+v", b)
	}
}

// TestGenerateMusicInTheStackIsRefused: with a queue, the tool checks the
// arguments, then says that it runs on the direct path only. It makes no job.
func TestGenerateMusicInTheStackIsRefused(t *testing.T) {
	useRepoWorkflows(t)
	images := &fakeImages{}
	cs := connect(t, NewWith(images, nil, nil, Options{Queue: &Queue{}}), nil)
	for _, c := range []struct {
		seconds    int
		code, next string
	}{{301, "INVALID_ARGUMENT", "Give duration_seconds from 10 to 300."}, {60, "BACKEND_UNAVAILABLE", "Tell the user that generate_music works with horus on the direct path"}} {
		e, _ := envelopeOf(t, callTool(t, cs, "generate_music", map[string]any{"workflow": "music-fast", "style": "s", "duration_seconds": c.seconds}))["error"].(map[string]any)
		next, _ := e["next_step"].(string)
		if e["code"] != c.code || e["retryable"] != false || !strings.HasPrefix(next, c.next) {
			t.Errorf("%d seconds: %v, want %s and the next step %q", c.seconds, e, c.code, c.next)
		}
	}
	if len(images.songs) != 0 {
		t.Errorf("the service got %d requests, want 0", len(images.songs))
	}
}

// TestDescribeShowsTheMusicFields: describe_workflow shows the fields of a
// music workflow, and an image workflow has none of them.
func TestDescribeShowsTheMusicFields(t *testing.T) {
	useRepoWorkflows(t)
	cs := connect(t, New(&fakeImages{}, noFilesSetup{}, nil), nil)
	describe := func(name string) map[string]any {
		t.Helper()
		env := envelopeOf(t, callTool(t, cs, "describe_workflow", map[string]any{"workflow": name}))
		if env["ok"] != true {
			t.Fatalf("%s: %v", name, env)
		}
		return env["result"].(map[string]any)
	}
	music, image := describe("music-fast"), describe("it-illustration")
	for _, k := range []string{"style", "theme", "lyrics", "languages", "default_language", "language_note", "bpm", "keys", "default_key", "examples"} {
		if music[k] == nil {
			t.Errorf("music-fast shows no %s", k)
		}
		if _, has := image[k]; has {
			t.Errorf("it-illustration shows %s", k)
		}
	}
	if music["subject"] != nil || music["kind"] != "music" {
		t.Errorf("kind %v, subject %v", music["kind"], music["subject"])
	}
}
