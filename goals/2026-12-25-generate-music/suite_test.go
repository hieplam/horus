//go:build goal

// Package goal holds the goal rows of docs/specs/2026-12-25-generate-music.md: one test
// function for each row. Run it with
//
//	go test -tags goal -count=1 -timeout 60m -v ./goals/2026-12-25-generate-music
//
// The suite tests horus from the outside. A row that is not built yet fails.
package goal

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// root is the repo root. go test starts a test in the folder of its package.
var root = filepath.Join("..", "..")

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

// TestMusicByDescription is the row music-by-description.
func TestMusicByDescription(t *testing.T) {
	t.Fatal("not built: the kind music, the tool generate_music and the two music workflows")
}

// TestShortFileIsAnError is the row short-file-is-an-error.
func TestShortFileIsAnError(t *testing.T) {
	t.Fatal("not built: the check of the length of the result")
}

// TestTextAsWritten is the row text-as-written.
func TestTextAsWritten(t *testing.T) {
	t.Fatal("not built: the tool generate_music and its check in tests/mcp_contract.py")
}

// TestRefusalStopsBeforeWork is the row refusal-stops-before-work.
func TestRefusalStopsBeforeWork(t *testing.T) {
	t.Fatal("not built: the check of the arguments of generate_music")
}

// TestMusicInTheStack is the row music-in-the-stack.
func TestMusicInTheStack(t *testing.T) {
	t.Fatal("not built: generate_music in the job queue and the worker")
}

// TestDescribeSaysHowToWrite is the row describe-says-how-to-write.
func TestDescribeSaysHowToWrite(t *testing.T) {
	t.Fatal("not built: the manifest of a music workflow")
}

// TestEachToolRefusesInTheEnvelope is the row each-tool-refuses-in-the-envelope:
// the MCP calls of TestEachToolRefusesInTheEnvelope of cmd/horus, through the
// wiring of the program and against the fake ComfyUI. For each tool, an
// argument that the tool does not have, no arguments, an object as each
// argument and an idempotency_key of 201 characters give INVALID_ARGUMENT in
// the envelope, and ComfyUI gets no job. The stubs are a server that ignores
// an unknown argument, and a server that answers with a text and no envelope.
func TestEachToolRefusesInTheEnvelope(t *testing.T) {
	const pkg, name = "./cmd/horus", "TestEachToolRefusesInTheEnvelope"
	mustPass(t, pkg, name)
	mustFail(t, "a server that ignores an unknown argument", "internal/mcpserver/args.go",
		"if len(unknown) > 0 {", "if false {", pkg, name)
	mustFail(t, "a server that answers a wrong type with a text and no envelope", "internal/mcpserver/server.go",
		"a, e := parseArgs(req.Params.Arguments, t.args)\n\t\tif e != nil {\n\t\t\tlogf(\"INFO\", \"call %s failed: %s\", t.name, e)\n\t\t\treturn failResult(e), nil",
		"a, e := parseArgs(req.Params.Arguments, t.args)\n\t\tif e != nil {\n\t\t\treturn &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: e.Error()}}, IsError: true}, nil",
		pkg, name)
}
