// Tests of the regions of edit_image through the wiring of cmd/horus, with a
// fake reader in the place of the agent program (ADR 0062, ADR 0063).
package main

import (
	"context"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/hieplam/horus/internal/mcpserver"
)

// fakeReader answers each read with the next list of texts, and keeps the
// count of the files of each read.
type fakeReader struct {
	mu      sync.Mutex
	answers [][]string
	reads   []int
}

func (f *fakeReader) Name() string { return "the fake reader" }

func (f *fakeReader) Read(_ context.Context, files []string) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, p := range files {
		if filepath.Ext(p) != ".png" {
			panic("the reader gets PNG files, not " + p)
		}
	}
	f.reads = append(f.reads, len(files))
	out := f.answers[0]
	f.answers = f.answers[1:]
	return out, nil
}

// The regions of two lines of the fixture (tests/edit/fixture/fixture.json),
// and their layout table for the image of 3872 x 1760 pixels. The table is
// the output of the formula of the ComfyUI node Flux3LayoutPrompt.
var (
	fixtureRegions = []any{
		map[string]any{"box": []any{2547, 400, 2708, 472}, "text": "Số 27", "description": "printed black text"},
		map[string]any{"box": []any{545, 1000, 918, 1104}, "text": "QUÁN NHỎ"},
	}
	fixtureTable = `[{"id": "obj_1", "bbox": [227, 658, 268, 699], "desc": "printed black text \"Số 27\""}, ` +
		`{"id": "obj_2", "bbox": [568, 141, 627, 237], "desc": "\"QUÁN NHỎ\""}]`
)

// TestEditImageWithRegions: the prompt is the instruction as written, one
// space and the layout table, and nothing else. The reader reads the 2
// regions of the result one time, and text_check names the one word that it
// read differently. horus gives no verdict: ok stays true.
func TestEditImageWithRegions(t *testing.T) {
	f := imageEnv(t)
	image, _ := fixtureImage(t)
	reader := &fakeReader{answers: [][]string{{"Số 21", "QUÁN  NHỎ"}}}
	cs := connect(t, mcpserver.New(newImages("").WithReader(reader), nil, nil), nil)

	env := envelopeOf(t, callTool(t, cs, "edit_image", map[string]any{"workflow": "image-edit", "image": image, "instruction": editInstruction, "regions": fixtureRegions}))
	if env["ok"] != true {
		t.Fatalf("edit_image with regions: %v", env)
	}
	if got, want := nodeInputs(t, f, "job-1", "CLIPTextEncode")["text"], editInstruction+" "+fixtureTable; got != want {
		t.Errorf("the prompt:\n got  %q\n want %q", got, want)
	}
	r := env["result"].(map[string]any)
	check, _ := r["text_check"].(map[string]any)
	regions, _ := check["regions"].([]any)
	if check["reader"] != "the fake reader" || check["words"] != 4.0 || check["words_that_differ"] != 1.0 || len(regions) != 2 || r["text_check_note"] != nil {
		t.Fatalf("text_check: %v, note %v", check, r["text_check_note"])
	}
	first, second := regions[0].(map[string]any), regions[1].(map[string]any)
	pairs, _ := first["differ"].([]any)
	if first["text"] != "Số 27" || first["read"] != "Số 21" || len(pairs) != 1 || pairs[0].(map[string]any)["want"] != "27" || pairs[0].(map[string]any)["got"] != "21" {
		t.Errorf("the region with the changed digit: %v", first)
	}
	if d, _ := second["differ"].([]any); len(d) != 0 || second["read"] != "QUÁN NHỎ" {
		t.Errorf("the region that the reader read right: %v", second)
	}
	if len(reader.reads) != 1 || reader.reads[0] != 2 {
		t.Errorf("the reader read %v files, want one read of 2 files", reader.reads)
	}
}

// TestEditImageReadsTheTextOfARegionWithNone: for a region with no text,
// the reader reads the box of the input image first, and that text goes into
// the layout table and into the check.
func TestEditImageReadsTheTextOfARegionWithNone(t *testing.T) {
	f := imageEnv(t)
	image, _ := fixtureImage(t)
	reader := &fakeReader{answers: [][]string{{"QUÁN NHỎ"}, {"Số 27", "QUÁN NHỎ"}}}
	cs := connect(t, mcpserver.New(newImages("").WithReader(reader), nil, nil), nil)
	regions := []any{fixtureRegions[0], map[string]any{"box": []any{545, 1000, 918, 1104}}}
	env := envelopeOf(t, callTool(t, cs, "edit_image", map[string]any{"workflow": "image-edit", "image": image, "instruction": editInstruction, "regions": regions}))
	if env["ok"] != true {
		t.Fatalf("edit_image: %v", env)
	}
	if got, want := nodeInputs(t, f, "job-1", "CLIPTextEncode")["text"], editInstruction+" "+fixtureTable; got != want {
		t.Errorf("the prompt:\n got  %q\n want %q", got, want)
	}
	check, _ := env["result"].(map[string]any)["text_check"].(map[string]any)
	if check["words_that_differ"] != 0.0 || len(reader.reads) != 2 || reader.reads[0] != 1 || reader.reads[1] != 2 {
		t.Errorf("text_check %v, reads %v; want no word that differs, and a read of 1 file then of 2", check, reader.reads)
	}
}

// TestEditImageWithRegionsAndNoReader: the edit runs, text_check is null and
// the note says why. A region with no text is refused before the run.
func TestEditImageWithRegionsAndNoReader(t *testing.T) {
	f := imageEnv(t)
	image, _ := fixtureImage(t)
	t.Setenv("HORUS_READER", "")
	cs := connect(t, mcpserver.New(newImages(""), nil, nil), nil)
	env := envelopeOf(t, callTool(t, cs, "edit_image", map[string]any{"workflow": "image-edit", "image": image, "instruction": editInstruction, "regions": fixtureRegions}))
	r, _ := env["result"].(map[string]any)
	note, _ := r["text_check_note"].(string)
	if env["ok"] != true || r["text_check"] != nil || !strings.Contains(note, "HORUS_READER") {
		t.Fatalf("regions with no reader: %v", env)
	}
	if got := nodeInputs(t, f, "job-1", "CLIPTextEncode")["text"]; got != editInstruction+" "+fixtureTable {
		t.Errorf("the prompt with no reader: %q", got)
	}
	// A call with no regions has no check and no note.
	env = envelopeOf(t, callTool(t, cs, "edit_image", map[string]any{"workflow": "image-edit", "image": image, "instruction": editInstruction}))
	if r := env["result"].(map[string]any); r["text_check"] != nil || r["text_check_note"] != nil {
		t.Errorf("no regions: text_check %v, note %v", r["text_check"], r["text_check_note"])
	}
	for name, regions := range map[string]any{
		"a region with no text":  []any{map[string]any{"box": []any{545, 1000, 918, 1104}}},
		"a box out of the image": []any{map[string]any{"box": []any{0, 0, 3873, 1760}, "text": "x"}},
		"a box of the size of the image is the last that passes, and one more pixel fails": []any{map[string]any{"box": []any{0, 0, 3872, 1761}, "text": "x"}},
	} {
		env := envelopeOf(t, callTool(t, cs, "edit_image", map[string]any{"workflow": "image-edit", "image": image, "instruction": editInstruction, "regions": regions}))
		e, _ := env["error"].(map[string]any)
		d, _ := e["details"].(map[string]any)
		if e["code"] != "INVALID_ARGUMENT" || d["field"] != "regions" {
			t.Errorf("%s: %v", name, env)
		}
	}
	if n := len(f.Jobs()); n != 2 {
		t.Errorf("ComfyUI got %d jobs, want 2", n)
	}
}
