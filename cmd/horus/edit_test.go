// Tests of edit_image through the wiring of cmd/horus: the MCP server, the
// image service and the real ComfyUI adapter, against the fake ComfyUI of
// comfytest (spec docs/specs/2026-12-22-edit-image.md).
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/hieplam/horus/internal/comfy/comfytest"
	"github.com/hieplam/horus/internal/mcpserver"
)

// fixtureImage is the public fixture of edit_image.
func fixtureImage(t *testing.T) (path string, data []byte) {
	t.Helper()
	path, _ = filepath.Abs(filepath.Join("..", "..", "tests", "edit", "fixture", "fixture.jpg"))
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return path, data
}

// editInstruction has two spaces, a line end and Vietnamese marks: horus
// must send each of them.
const editInstruction = "The same harbour scene as <ref_image_0>,  as one clean picture.\nThe sign reads \"QUÁN NHỎ\". The fold in the middle is gone."

// nodeInputs gives the inputs of the one node of the class in the graph of
// the job.
func nodeInputs(t *testing.T, f *comfytest.Fake, job, class string) map[string]any {
	t.Helper()
	j := f.Job(job)
	if j == nil {
		t.Fatalf("the fake ComfyUI has no %s", job)
	}
	for _, n := range j.Graph {
		node := n.(map[string]any)
		if node["class_type"] == class {
			return node["inputs"].(map[string]any)
		}
	}
	t.Fatalf("%s has no %s node", job, class)
	return nil
}

// TestEditImageThroughTheAdapter: the instruction goes to the model byte for
// byte, the megapixels have the default 4.0 of the manifest (source: the
// decision of the owner on issue #365), and ComfyUI gets the bytes of the
// image of the caller.
func TestEditImageThroughTheAdapter(t *testing.T) {
	f := imageEnv(t)
	image, data := fixtureImage(t)
	cs := connect(t, mcpserver.New(newImages(""), nil, nil), nil)

	env := envelopeOf(t, callTool(t, cs, "edit_image", map[string]any{"workflow": "image-edit", "image": image, "instruction": editInstruction, "seed": 7}))
	if env["ok"] != true {
		t.Fatalf("edit_image: %v", env)
	}
	if got := nodeInputs(t, f, "job-1", "CLIPTextEncode")["text"]; got != editInstruction {
		t.Errorf("the prompt is not the instruction as written:\n got  %q\n want %q", got, editInstruction)
	}
	if got := nodeInputs(t, f, "job-1", "ReferenceMultiLatent"); got["resolution"] != "resize" || got["resolution.megapixels"] != 4.0 {
		t.Errorf("megapixels of a call with none: %v, want resize and 4.0", got)
	}
	if got := nodeInputs(t, f, "job-1", "KSampler")["seed"]; got != 7.0 {
		t.Errorf("seed: %v", got)
	}
	name, _ := nodeInputs(t, f, "job-1", "LoadImage")["image"].(string)
	want := sha256.Sum256(data)
	if got := sha256.Sum256(f.Upload(name)); got != want || len(f.Upload(name)) == 0 {
		t.Errorf("ComfyUI got %d bytes as %q with the SHA-256 %s, want the %d bytes of the caller with %s",
			len(f.Upload(name)), name, hex.EncodeToString(got[:]), len(data), hex.EncodeToString(want[:]))
	}
	r := env["result"].(map[string]any)
	out, _ := r["path"].(string)
	if png, err := os.ReadFile(out); err != nil || !strings.HasPrefix(string(png), "\x89PNG\r\n\x1a\n") {
		t.Errorf("no PNG at result.path %q: %v", out, err)
	}
	if filepath.Base(filepath.Dir(out)) != "image-edit" || r["megapixels"] != 4.0 || r["seed"] != 7.0 || r["workflow"] != "image-edit" || r["download_url"] != nil {
		t.Errorf("result: %v", r)
	}
	// The fake ComfyUI gives a PNG of 1 x 1 pixels: the result has the size of the file, not a size of the call.
	if r["width"] != 1.0 || r["height"] != 1.0 {
		t.Errorf("width and height %v x %v, want those of the PNG: 1 x 1", r["width"], r["height"])
	}

	// A caller may ask for less megapixels.
	env = envelopeOf(t, callTool(t, cs, "edit_image", map[string]any{"workflow": "image-edit", "image": image, "instruction": editInstruction, "megapixels": 2.0}))
	if env["ok"] != true || nodeInputs(t, f, "job-2", "ReferenceMultiLatent")["resolution.megapixels"] != 2.0 {
		t.Errorf("megapixels 2.0: %v", env)
	}
}

// TestWrongKindNamesTheTool: a tool that gets a workflow of another kind
// answers INVALID_ARGUMENT, and next_step names the tool of that kind.
func TestWrongKindNamesTheTool(t *testing.T) {
	f := imageEnv(t)
	image, _ := fixtureImage(t)
	cs := connect(t, mcpserver.New(newImages(""), nil, nil), nil)
	for _, c := range []struct {
		tool string
		args map[string]any
		want string
	}{
		{"edit_image", map[string]any{"workflow": "it-illustration", "image": image, "instruction": editInstruction}, "Call generate_image with workflow='it-illustration'"},
		{"edit_image", map[string]any{"workflow": "vi-speech", "image": image, "instruction": editInstruction}, "Call generate_speech with workflow='vi-speech'"},
		{"generate_image", map[string]any{"workflow": "image-edit", "subject": testSubject}, "Call edit_image with workflow='image-edit'"},
	} {
		env := envelopeOf(t, callTool(t, cs, c.tool, c.args))
		e, _ := env["error"].(map[string]any)
		next, _ := e["next_step"].(string)
		if env["ok"] != false || e["code"] != "INVALID_ARGUMENT" || !strings.HasPrefix(next, c.want) {
			t.Errorf("%s with %v:\n got  %v\n want INVALID_ARGUMENT and a next_step that starts with %q", c.tool, c.args["workflow"], env, c.want)
		}
	}
	if n := len(f.Jobs()); n != 0 {
		t.Errorf("ComfyUI got %d jobs, want 0", n)
	}
}

// TestEditImageLimits: the last value that passes and the first that fails,
// at each limit of the manifest of image-edit (source: its output and its
// instruction: 1.0 to 4.0 megapixels, 40 to 6000 characters).
func TestEditImageLimits(t *testing.T) {
	imageEnv(t)
	image, _ := fixtureImage(t)
	cs := connect(t, mcpserver.New(newImages(""), nil, nil), nil)
	forty := strings.Repeat("a", 40)
	for _, c := range []struct {
		name  string
		args  map[string]any
		field string // "" passes
	}{
		{"megapixels 1.0", map[string]any{"megapixels": 1.0}, ""},
		{"megapixels 0.99", map[string]any{"megapixels": 0.99}, "megapixels"},
		{"megapixels 4.0", map[string]any{"megapixels": 4.0}, ""},
		{"megapixels 4.01", map[string]any{"megapixels": 4.01}, "megapixels"},
		{"an instruction of 40 characters", map[string]any{"instruction": forty}, ""},
		{"an instruction of 39 characters", map[string]any{"instruction": forty[:39]}, "instruction"},
		{"an instruction of 6000 characters", map[string]any{"instruction": strings.Repeat("ạ", 6000)}, ""},
		{"an instruction of 6001 characters", map[string]any{"instruction": strings.Repeat("ạ", 6001)}, "instruction"},
		{"seed -1", map[string]any{"seed": -1}, "seed"},
	} {
		args := map[string]any{"workflow": "image-edit", "image": image, "instruction": editInstruction}
		for k, v := range c.args {
			args[k] = v
		}
		env := envelopeOf(t, callTool(t, cs, "edit_image", args))
		e, _ := env["error"].(map[string]any)
		d, _ := e["details"].(map[string]any)
		if c.field == "" && env["ok"] != true {
			t.Errorf("%s: %v, want ok", c.name, env)
		}
		if c.field != "" && (e["code"] != "INVALID_ARGUMENT" || d["field"] != c.field) {
			t.Errorf("%s: %v, want INVALID_ARGUMENT with the field %s", c.name, env, c.field)
		}
	}
}

// TestEditImageRefusesTheImage: each image that horus cannot use gets
// INVALID_ARGUMENT with the field image, and ComfyUI gets nothing.
func TestEditImageRefusesTheImage(t *testing.T) {
	f := imageEnv(t)
	image, data := fixtureImage(t)
	dir := t.TempDir()
	text := filepath.Join(dir, "notes.png")
	if err := os.WriteFile(text, []byte("this is text with the name of an image"), 0o644); err != nil {
		t.Fatal(err)
	}
	cs := connect(t, mcpserver.New(newImages(""), nil, nil), nil)
	call := func(img string) map[string]any {
		return envelopeOf(t, callTool(t, cs, "edit_image", map[string]any{"workflow": "image-edit", "image": img, "instruction": editInstruction}))
	}
	for name, img := range map[string]string{
		"a relative path":              "fixture.jpg",
		"a file that is not there":     filepath.Join(dir, "gone.png"),
		"a folder":                     dir,
		"a text file named like a PNG": text,
	} {
		env := call(img)
		e, _ := env["error"].(map[string]any)
		d, _ := e["details"].(map[string]any)
		if env["ok"] != false || e["code"] != "INVALID_ARGUMENT" || d["field"] != "image" {
			t.Errorf("%s: %v", name, env)
		}
	}
	// The size limit: the last size that passes and the first that fails
	// (source: HORUS_UPLOAD_MAX_BYTES is the most bytes, ADR 0061).
	for _, c := range []struct {
		limit int
		ok    bool
	}{{len(data), true}, {len(data) - 1, false}} {
		t.Setenv("HORUS_UPLOAD_MAX_BYTES", strconv.Itoa(c.limit))
		if env := call(image); (env["ok"] == true) != c.ok {
			t.Errorf("an image of %d bytes with the limit %d: ok=%v, want %v", len(data), c.limit, env["ok"], c.ok)
		}
	}
	if n := len(f.Jobs()); n != 1 {
		t.Errorf("ComfyUI got %d jobs, want 1: the one image at the size limit", n)
	}
}
