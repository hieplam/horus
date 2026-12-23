//go:build goal

// Package goal holds the goal rows of docs/specs/2026-12-22-edit-image.md: one test
// function for each row. Run it with
//
//	go test -tags goal -count=1 -timeout 60m -v ./goals/2026-12-22-edit-image
//
// The suite tests horus from the outside: it builds the program, starts it,
// starts go test and the Python tools, and changes files only in a copy of
// the repo. It needs go, git and python3 with Pillow (tests/edit/pixels.py).
// The row instruction-as-written also needs a Python with the packages of
// tests/requirements.txt: HORUS_CHECK_PYTHON, or .scratch/check-venv, which
// scripts/check.sh journey makes. The row image-gets-in needs Docker with
// compose: it runs scripts/stack-contract.sh on a test stack.
//
// The real part of edit-by-instruction runs only with HORUS_EDIT_REAL=1, on
// the GPU machine with ComfyUI up and the 3 model files of it-illustration.
// The rows region-text-drawn and text-check-names-the-words also need the
// reader of ADR 0063 for their real part.
package goal

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// root is the repo root. go test starts a test in the folder of its package.
var root = filepath.Join("..", "..")

const (
	fixtureJSON  = "tests/edit/fixture/fixture.json"
	fixtureImage = "tests/edit/fixture/fixture.jpg"
	instruction  = "tests/edit/fixture/instruction.txt"
	pixels       = "tests/edit/pixels.py"
	editFile     = "internal/generate/edit.go"
	manifestFile = "workflows/image-edit/manifest.json"
)

// run starts a program in the folder dir. It returns the exit code and the
// output. A program that does not start fails the row.
func run(t *testing.T, dir string, env []string, name string, args ...string) (int, string) {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exit.ExitCode(), out.String()
	}
	if err != nil {
		t.Fatalf("%s did not start: %v", name, err)
	}
	return 0, out.String()
}

// tail gives the last n lines of an output, for the text of a failure.
func tail(out string, n int) string {
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}

// copyRepo copies each file of the repo that git does not ignore into a new
// folder, and returns the folder. A row plants a bug there.
func copyRepo(t *testing.T) string {
	t.Helper()
	code, out := run(t, root, nil, "git", "ls-files", "-z", "--cached", "--others", "--exclude-standard")
	if code != 0 {
		t.Fatalf("git ls-files: exit code %d\n%s", code, out)
	}
	dir := t.TempDir()
	for _, f := range strings.Split(strings.TrimRight(out, "\x00"), "\x00") {
		data, err := os.ReadFile(filepath.Join(root, f))
		if err != nil {
			continue // a file that git lists and the disk does not have
		}
		dst := filepath.Join(dir, f)
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dst, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// plant replaces old with new in the file of the copy dir, one time. A file
// without old fails the row: the stub no longer fits the code.
func plant(t *testing.T, dir, file, old, new string) {
	t.Helper()
	p := filepath.Join(dir, file)
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), old) {
		t.Fatalf("%s has no %q: the stub of this row no longer fits the code", file, old)
	}
	if err := os.WriteFile(p, []byte(strings.Replace(string(data), old, new, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
}

// goTest runs one Go test of horus in dir, and tells if it passed.
func goTest(t *testing.T, dir, pkg, name string) (bool, string) {
	t.Helper()
	code, out := run(t, dir, nil, "go", "test", "-count=1", "-run", "^"+name+"$", "-v", pkg)
	return code == 0 && strings.Contains(out, "--- PASS: "+name), out
}

// mustPass and mustFail are the Green and the Stub check of a Go test.
func mustPass(t *testing.T, pkg, name string) {
	t.Helper()
	if ok, out := goTest(t, root, pkg, name); !ok {
		t.Fatalf("%s of %s does not pass:\n%s", name, pkg, tail(out, 25))
	}
}

func mustFail(t *testing.T, stub, file, old, new, pkg, name string) {
	t.Helper()
	dir := copyRepo(t)
	plant(t, dir, file, old, new)
	if ok, _ := goTest(t, dir, pkg, name); ok {
		t.Errorf("the stub %q passes %s: the test proves nothing against it", stub, name)
	}
}

// pixelCheck runs tests/edit/pixels.py --check on an image, and tells if
// each check passed.
func pixelCheck(t *testing.T, image string) (bool, string) {
	t.Helper()
	code, out := run(t, root, nil, "python3", pixels, fixtureJSON, image, "--check")
	if !strings.Contains(out, "pixels: ") {
		t.Fatalf("%s did not run (it needs python3 with Pillow):\n%s", pixels, tail(out, 10))
	}
	return code == 0, out
}

// TestEditByInstruction is the row edit-by-instruction. The stubs first: the
// pixel check must fail the input image (a tool that returns its input) and
// a blank image. Then the real run: horus edit-image on the fixture, and the
// pixel check on its PNG.
func TestEditByInstruction(t *testing.T) {
	if ok, out := pixelCheck(t, fixtureImage); ok {
		t.Fatalf("the stub that returns the input image passes the pixel check:\n%s", out)
	}
	blank := filepath.Join(t.TempDir(), "blank.png")
	if code, out := run(t, root, nil, "python3", "-c",
		"import sys; from PIL import Image; Image.new('RGB', (3024, 1376), (190, 215, 230)).save(sys.argv[1])", blank); code != 0 {
		t.Fatalf("no blank image: %s", out)
	}
	if ok, out := pixelCheck(t, blank); ok {
		t.Fatalf("the stub that returns a blank image passes the pixel check:\n%s", out)
	}
	if os.Getenv("HORUS_EDIT_REAL") != "1" {
		t.Skip("the real run needs the GPU machine: ComfyUI up with the 3 model files of it-illustration, and HORUS_EDIT_REAL=1")
	}
	horus := buildHorus(t)
	code, out := run(t, root, nil, horus, "edit-image", "-workflow", "image-edit", "-image", fixtureImage, "-instruction-file", instruction, "-seed", "7")
	line := out[strings.LastIndex(strings.TrimSpace(out), "\n")+1:]
	var env struct {
		OK     bool
		Result struct {
			Path       string
			Megapixels float64
			Seconds    float64
		}
	}
	if err := json.Unmarshal([]byte(line), &env); err != nil || code != 0 || !env.OK {
		t.Fatalf("horus edit-image: exit code %d\n%s", code, tail(out, 15))
	}
	// 4.0 megapixels with no flag: the decision of the owner on issue #365.
	if env.Result.Megapixels != 4.0 {
		t.Errorf("megapixels of a call with none: %v, want 4.0", env.Result.Megapixels)
	}
	ok, report := pixelCheck(t, env.Result.Path)
	t.Logf("the edit took %.0f s: %s\n%s", env.Result.Seconds, env.Result.Path, report)
	if !ok {
		t.Fatalf("the edit fails the pixel check")
	}
}

// TestImageGetsIn is the row image-gets-in. On the direct path, a file path
// gives the fake ComfyUI the bytes of the caller (TestEditImageThroughTheAdapter
// of cmd/horus). On a test stack, scripts/stack-contract.sh runs the contract
// test over stdio and over HTTP: an upload id and a job id each give the fake
// ComfyUI the bytes, and a file path is refused. The stubs: a tool that loads
// one fixed file, and a tool that ignores the id of the upload. It needs
// Docker with compose.
func TestImageGetsIn(t *testing.T) {
	mustPass(t, "./cmd/horus", "TestEditImageThroughTheAdapter")
	mustFail(t, "a tool that loads one fixed file", editFile,
		`return map[string]any{"image": name,`, `return map[string]any{"image": "example.png",`, "./cmd/horus", "TestEditImageThroughTheAdapter")
	mustPass(t, "./internal/mcpserver", "TestUploadThenEditInTheStack")
	mustFail(t, "a tool that ignores the id of the upload", "internal/mcpserver/queue_edit.go",
		"generate.FindInput(id)", `generate.FindInput("01941f2a-0000-7000-8000-000000000000")`, "./internal/mcpserver", "TestUploadThenEditInTheStack")

	code, out := run(t, root, nil, "bash", "scripts/stack-contract.sh")
	if code != 0 {
		t.Fatalf("scripts/stack-contract.sh: exit code %d\n%s", code, tail(out, 25))
	}
	for _, line := range []string{
		"PASS  in the stack, an upload reaches ComfyUI: POST /uploads needs the token and gives an id, and edit_image with that id gives ComfyUI the bytes of the upload (the same SHA-256) and writes the PNG into the shared folder",
		"PASS  in the stack, the job_id of an edit is the image of the next edit: ComfyUI gets the PNG of that job",
		"PASS  in the stack, a file path as the image -> INVALID_ARGUMENT field=image, next_step names POST <address>/uploads, and no job",
	} {
		// One line for the run over stdio, one for the run over HTTP.
		if n := strings.Count(out, line+"\n"); n != 2 {
			t.Errorf("the 2 runs of the contract test on the stack have %d lines %q, want 2", n, line)
		}
	}
}

// TestWrongKindNamesTheTool is the row wrong-kind-names-the-tool: the MCP
// calls of TestWrongKindNamesTheTool of cmd/horus, through the wiring of the
// program. The stub is a tool with no check of the kind.
func TestWrongKindNamesTheTool(t *testing.T) {
	mustPass(t, "./cmd/horus", "TestWrongKindNamesTheTool")
	mustFail(t, "edit_image with no check of the kind", editFile,
		"if w.Kind() != catalog.KindImageEdit {", "if false {", "./cmd/horus", "TestWrongKindNamesTheTool")
	mustFail(t, "generate_image with no check of the kind", "internal/generate/generate.go",
		"if w.Kind() != catalog.KindImage {", "if false {", "./cmd/horus", "TestWrongKindNamesTheTool")
}

// buildHorus builds the program of this repo, and gives its path.
func buildHorus(t *testing.T) string {
	t.Helper()
	horus := filepath.Join(t.TempDir(), "horus")
	if code, out := run(t, root, nil, "go", "build", "-o", horus, "./cmd/horus"); code != 0 {
		t.Fatalf("go build: %s", tail(out, 15))
	}
	return horus
}

// controls runs tests/edit/controls.py: the 16 controls of the reader. With
// corrected, the reader is one that corrects each wrong word, and no
// program starts. It tells if the reader qualified.
func controls(t *testing.T, horus string, env []string, corrected bool) (bool, string) {
	t.Helper()
	args := []string{"tests/edit/controls.py", "--horus", horus, t.TempDir()}
	if corrected {
		args = append(args, "--corrected")
	}
	code, out := run(t, root, env, "python3", args...)
	if !strings.Contains(out, "reader: ") {
		t.Fatalf("tests/edit/controls.py did not run (it needs python3 with Pillow and the fonts of make_fixture.py):\n%s", tail(out, 12))
	}
	return code == 0, out
}

// TestRegionTextDrawn is the row region-text-drawn. The prompt that the fake
// ComfyUI gets is the instruction, one space and the layout table of the
// regions (TestEditImageWithRegions of cmd/horus), and the table has the
// form of the ComfyUI node (TestLayoutTableMatchesTheNodeOfComfyUI). The
// stub is a tool that drops the regions. The real run: the reader must
// qualify on the controls first, then horus edit-image edits the fixture
// with its 8 regions, and text_check of the result has at most 2 of the 44
// words that differ. The owner looks at the PNG: the row prints its path.
func TestRegionTextDrawn(t *testing.T) {
	mustPass(t, "./internal/generate", "TestLayoutTableMatchesTheNodeOfComfyUI")
	mustPass(t, "./cmd/horus", "TestEditImageWithRegions")
	mustFail(t, "a tool that drops the regions", editFile,
		`"caption": Caption(p.Instruction, regions, p.ImageWidth, p.ImageHeight)`, `"caption": p.Instruction`, "./cmd/horus", "TestEditImageWithRegions")
	if os.Getenv("HORUS_EDIT_REAL") != "1" {
		t.Skip("the real run needs the GPU machine and the reader: ComfyUI up with the 3 model files of it-illustration, the program claude with its sign-in, and HORUS_EDIT_REAL=1")
	}
	horus := buildHorus(t)
	reader := []string{"HORUS_READER=claude"}
	if ok, out := controls(t, horus, reader, false); !ok {
		t.Fatalf("the reader did not qualify on the controls, so the real run is invalid:\n%s", tail(out, 8))
	}
	code, out := run(t, root, reader, horus, "edit-image", "-workflow", "image-edit", "-image", fixtureImage,
		"-instruction-file", "tests/edit/fixture/instruction-regions.txt", "-regions-file", "tests/edit/fixture/regions.json", "-seed", "7")
	line := out[strings.LastIndex(strings.TrimSpace(out), "\n")+1:]
	var env struct {
		OK     bool
		Result struct {
			Path      string
			TextCheck *struct {
				Reader          string
				Words           int
				WordsThatDiffer int `json:"words_that_differ"`
				Regions         []struct {
					Text, Read string
					Differ     []struct{ Want, Got string }
				}
			} `json:"text_check"`
			TextCheckNote *string `json:"text_check_note"`
		}
	}
	if err := json.Unmarshal([]byte(line), &env); err != nil || code != 0 || !env.OK {
		t.Fatalf("horus edit-image with regions: exit code %d\n%s", code, tail(out, 15))
	}
	c := env.Result.TextCheck
	if c == nil {
		t.Fatalf("the result has no text_check: %v", env.Result.TextCheckNote)
	}
	for _, r := range c.Regions {
		if len(r.Differ) > 0 {
			t.Logf("the reader read %q as %q: %v", r.Text, r.Read, r.Differ)
		}
	}
	t.Logf("%s read the 8 regions: %d of %d words differ. The owner looks at %s", c.Reader, c.WordsThatDiffer, c.Words, env.Result.Path)
	// 44 words: the 8 kept texts of the fixture. At most 2 that differ: the limit of the spec.
	if c.Words != 44 || c.WordsThatDiffer > 2 {
		t.Fatalf("%d of %d words differ, want at most 2 of 44", c.WordsThatDiffer, c.Words)
	}
}

// TestTextCheckNamesTheWords is the row text-check-names-the-words. The
// compare function keeps its contract on generated texts. With a fake reader
// that changes one word, the result names that word and no other. The stubs:
// a check that always answers "no word differs", and a reader that corrects
// each wrong word, which must not qualify on the 16 controls. The real part:
// the reader of this machine qualifies on the controls.
func TestTextCheckNamesTheWords(t *testing.T) {
	mustPass(t, "./internal/generate", "TestDifferKeepsTheContract")
	mustPass(t, "./cmd/horus", "TestEditImageWithRegions")
	mustFail(t, "a check that always answers that no word differs", "internal/generate/regions.go",
		"d := Differ(r.Text, got)", "d := Differ(r.Text, r.Text)", "./cmd/horus", "TestEditImageWithRegions")
	horus := buildHorus(t)
	if ok, out := controls(t, horus, nil, true); ok {
		t.Fatalf("a reader that corrects each wrong word qualifies on the controls:\n%s", tail(out, 8))
	}
	if os.Getenv("HORUS_EDIT_REAL") != "1" {
		t.Skip("the real part needs the reader: the program claude with its sign-in, and HORUS_EDIT_REAL=1")
	}
	ok, out := controls(t, horus, []string{"HORUS_READER=claude"}, false)
	t.Logf("the 16 controls with the real reader:\n%s", tail(out, 6))
	if !ok {
		t.Fatalf("the reader of this machine does not qualify on the controls")
	}
}

// checkPython gives a Python that has the packages of the contract test, as
// scripts/stack-contract.sh finds it.
func checkPython(t *testing.T) string {
	t.Helper()
	for _, c := range []string{os.Getenv("HORUS_CHECK_PYTHON"), filepath.Join(".scratch", "check-venv", "bin", "python"), "python3.12", "python3"} {
		if c == "" {
			continue
		}
		if code, _ := run(t, root, nil, c, "-c", "import mcp, httpx2"); code == 0 {
			return c
		}
	}
	t.Fatal("no Python has the packages of tests/requirements.txt: run scripts/check.sh journey one time, or set HORUS_CHECK_PYTHON")
	return ""
}

// TestInstructionAsWritten is the row instruction-as-written: the checks of
// tests/mcp_contract.py on the program of this repo. The stubs: a tool that
// adds a word, and a manifest that does not say what the model does badly.
func TestInstructionAsWritten(t *testing.T) {
	horus := buildHorus(t)
	_, out := run(t, root, nil, checkPython(t), "tests/mcp_contract.py", "--server-cmd", horus, "mcp")
	for _, line := range []string{
		"PASS  horus sends the instruction to the model as written, byte for byte (0 characters added)",
		"PASS  describe_workflow of an image-edit workflow gives the default of 4.0 megapixels and the rules of the instruction, and says that the model draws kept text again",
		"PASS  image-edit: the graph holds no style words",
	} {
		if !strings.Contains(out, line+"\n") {
			t.Errorf("tests/mcp_contract.py has no line %q\n%s", line, tail(out, 12))
		}
	}
	mustFail(t, "a tool that adds a word to the instruction", editFile,
		`Caption(p.Instruction, regions,`, `Caption(p.Instruction+" Clean.", regions,`, "./cmd/horus", "TestEditImageThroughTheAdapter")
	mustFail(t, "a manifest that does not say that the model draws kept text again", manifestFile,
		"the model draws the whole picture again", "the model is exact", "./internal/catalog", "TestKindImageEditShowsTheMegapixelsAndTheInstruction")
}
