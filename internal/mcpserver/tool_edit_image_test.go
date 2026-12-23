package mcpserver

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hieplam/horus/internal/generate"
)

// TestEditImageGivesTheArgumentsToTheService: megapixels is a number or
// absent, and the result has the keys of the service, megapixels and
// download_url.
func TestEditImageGivesTheArgumentsToTheService(t *testing.T) {
	useRepoWorkflows(t)
	images := &fakeImages{editResult: &generate.EditResult{Result: generate.Result{Workflow: "image-edit", Path: "/out/a.png", Width: 3024, Height: 1376, Seed: 7, JobID: "job-1"}, Megapixels: 2.5}}
	cs := connect(t, New(images, nil, nil), nil)
	env := envelopeOf(t, callTool(t, cs, "edit_image", map[string]any{"workflow": "image-edit", "image": "/in/a.png", "instruction": "x", "megapixels": 2.5}))
	r, _ := env["result"].(map[string]any)
	if env["ok"] != true || r["megapixels"] != 2.5 || r["width"] != 3024.0 || r["download_url"] != nil || r["path"] != "/out/a.png" {
		t.Fatalf("envelope %v", env)
	}
	_ = envelopeOf(t, callTool(t, cs, "edit_image", map[string]any{"workflow": "image-edit", "image": "/in/a.png", "instruction": "x"}))
	if len(images.edits) != 2 || images.edits[0].Megapixels != json.Number("2.5") || images.edits[1].Megapixels != nil ||
		images.edits[0].Image != "/in/a.png" || images.edits[0].Instruction != "x" {
		t.Fatalf("requests %+v", images.edits)
	}
	res := callTool(t, cs, "edit_image", map[string]any{"workflow": "image-edit", "image": "/in/a.png", "instruction": "x", "megapixels": "big"})
	if text := res.Content[0].(*mcp.TextContent).Text; !res.IsError || !strings.Contains(text, "megapixels\n  Input should be a valid number") {
		t.Fatalf("megapixels that is no number: %s", text)
	}
}

// TestEditImageInTheStackSaysWhereItRuns: in the stack the tool answers
// BACKEND_UNAVAILABLE, not retryable, and calls no service.
func TestEditImageInTheStackSaysWhereItRuns(t *testing.T) {
	useRepoWorkflows(t)
	images := &fakeImages{}
	cs := connect(t, NewWith(images, nil, nil, Options{Queue: &Queue{}}), nil)
	env := envelopeOf(t, callTool(t, cs, "edit_image", map[string]any{"workflow": "image-edit", "image": "/in/a.png", "instruction": "x"}))
	e, _ := env["error"].(map[string]any)
	next, _ := e["next_step"].(string)
	if env["ok"] != false || e["code"] != "BACKEND_UNAVAILABLE" || e["retryable"] != false || !strings.Contains(next, "direct path") || len(images.edits) != 0 {
		t.Fatalf("envelope %v, %d calls of the service", env, len(images.edits))
	}
}
