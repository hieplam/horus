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
	// regions goes to the service as the list of the caller, and a value that is no list is refused.
	regions := []any{map[string]any{"box": []any{1.0, 2.0, 3.0, 4.0}, "text": "Số 27"}}
	_ = envelopeOf(t, callTool(t, cs, "edit_image", map[string]any{"workflow": "image-edit", "image": "/in/a.png", "instruction": "x", "regions": regions}))
	if got, _ := json.Marshal(images.edits[2].Regions); string(got) != `[{"box":[1,2,3,4],"text":"Số 27"}]` || images.edits[0].Regions != nil {
		t.Fatalf("regions of the request: %s; of a call with none: %v", got, images.edits[0].Regions)
	}
	bad := callTool(t, cs, "edit_image", map[string]any{"workflow": "image-edit", "image": "/in/a.png", "instruction": "x", "regions": "all"})
	if text := bad.Content[0].(*mcp.TextContent).Text; !bad.IsError || !strings.Contains(text, "regions\n  Input should be a valid list") {
		t.Fatalf("regions that is no list: %s", text)
	}
	res := callTool(t, cs, "edit_image", map[string]any{"workflow": "image-edit", "image": "/in/a.png", "instruction": "x", "megapixels": "big"})
	if text := res.Content[0].(*mcp.TextContent).Text; !res.IsError || !strings.Contains(text, "megapixels\n  Input should be a valid number") {
		t.Fatalf("megapixels that is no number: %s", text)
	}
}
