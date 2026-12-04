package mcpserver

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hieplam/horus/internal/herr"
	"github.com/hieplam/horus/internal/jobs"
)

// TestQueueOutputExistsNamesTheHostPath: in the stack, OUTPUT_EXISTS of
// generate_image and of generate_speech names the out_path of the caller (the
// host path), not the container path. The container path differs from the
// host path in this test.
func TestQueueOutputExistsNamesTheHostPath(t *testing.T) {
	e := newStackEnv(t, jobs.Config{})
	speech := e.speechSession(t, &fakeSpeech{})
	for _, name := range []string{"there.png", "there.wav"} {
		if err := os.WriteFile(filepath.Join(e.container, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	image := e.call(t, context.Background(), map[string]any{"workflow": "it-illustration", "subject": testSubject, "out_path": hostShared + `\there.png`})
	audio := callSpeech(t, context.Background(), speech, map[string]any{"workflow": "vi-speech", "text": speechTestText, "out_path": hostShared + `\there.wav`})
	for _, c := range []struct {
		tool string
		env  map[string]any
		want string
	}{
		{"generate_image", image, hostShared + `\there.png`},
		{"generate_speech", audio, hostShared + `\there.wav`},
	} {
		er := queueError(t, c.env)
		d, _ := er["details"].(map[string]any)
		if er["code"] != "OUTPUT_EXISTS" || d["path"] != c.want || er["message"] != c.want+" exists" {
			t.Errorf("%s: error %v, want OUTPUT_EXISTS with details.path and message naming %s", c.tool, er, c.want)
		}
	}
}

// TestOutputExistsOnTheHostKeepsItsPath: outside the stack, OUTPUT_EXISTS
// keeps the path of the service as it is.
func TestOutputExistsOnTheHostKeepsItsPath(t *testing.T) {
	useRepoWorkflows(t)
	p := filepath.Join(t.TempDir(), "a.png")
	images := &fakeImages{err: herr.New("OUTPUT_EXISTS", p+" exists", map[string]any{"path": p})}
	cs := connect(t, New(images, nil, nil), nil)
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "generate_image",
		Arguments: map[string]any{"workflow": "it-illustration", "subject": testSubject, "out_path": p}})
	if err != nil {
		t.Fatal(err)
	}
	er := queueError(t, envelopeOf(t, res))
	d, _ := er["details"].(map[string]any)
	if d["path"] != p || er["message"] != p+" exists" {
		t.Errorf("error %v, want the path %s", er, p)
	}
}
