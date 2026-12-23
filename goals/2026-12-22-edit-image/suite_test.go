//go:build goal

// Package goal holds the goal rows of docs/specs/2026-12-22-edit-image.md: one test
// function for each row. Run it with
//
//	go test -tags goal -count=1 -timeout 60m -v ./goals/2026-12-22-edit-image
//
// The rows edit-by-instruction and region-text-drawn need the GPU machine
// with ComfyUI and the 3 model files of it-illustration. The rows
// region-text-drawn and text-check-names-the-words need the reader of
// ADR 0063 for their real part.
package goal

import "testing"

// TestEditByInstruction is the row edit-by-instruction: horus edit-image on
// tests/edit/fixture/fixture.jpg, then tests/edit/pixels.py on the PNG.
func TestEditByInstruction(t *testing.T) {
	t.Fatal("not built: the kind image-edit, the tool edit_image and the command horus edit-image")
}

// TestImageGetsIn is the row image-gets-in: an upload id, a job id and a
// file path each give the fake ComfyUI the bytes of the caller.
func TestImageGetsIn(t *testing.T) {
	t.Fatal("not built: the upload route POST /uploads, and the 3 forms of the argument image")
}

// TestWrongKindNamesTheTool is the row wrong-kind-names-the-tool.
func TestWrongKindNamesTheTool(t *testing.T) {
	t.Fatal("not built: edit_image, and the next_step of generate_image for a workflow of the kind image-edit")
}

// TestRegionTextDrawn is the row region-text-drawn: the layout table in the
// prompt, then one real run that the reader reads one time.
func TestRegionTextDrawn(t *testing.T) {
	t.Fatal("not built: the argument regions and the layout table")
}

// TestTextCheckNamesTheWords is the row text-check-names-the-words: the
// compare function, the fake reader and the 16 controls.
func TestTextCheckNamesTheWords(t *testing.T) {
	t.Fatal("not built: text_check, the package internal/textread and the controls")
}

// TestInstructionAsWritten is the row instruction-as-written.
func TestInstructionAsWritten(t *testing.T) {
	t.Fatal("not built: the manifest of the image-edit workflow and its checks in tests/mcp_contract.py")
}
