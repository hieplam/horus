package provision

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/hieplam/horus/internal/platform"
)

// fakeClaudeMain is the fake claude or codex program (the same code). It appends its folder and its
// arguments to the record file. "mcp get" exits 0 when HORUS_FAKE_KNOWN is
// set, and 1 if not. "mcp add" exits with HORUS_FAKE_ADD_EXIT.
func fakeClaudeMain(rec string) int {
	wd, _ := os.Getwd()
	f, err := os.OpenFile(rec, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err == nil {
		f.WriteString("dir " + wd + "\nargs " + strings.Join(os.Args[1:], " ") + "\n")
		f.Close()
	}
	// "mcp remove" leaves a file next to the record, so that the next
	// "mcp get" of the same client exits 1 (uninstall_test.go).
	removed := rec + "." + strings.TrimSuffix(filepath.Base(os.Args[0]), ".exe") + ".removed"
	if len(os.Args) > 2 && os.Args[2] == "remove" {
		os.WriteFile(removed, nil, 0o644)
		return 0
	}
	if len(os.Args) > 2 && os.Args[2] == "get" {
		if os.Getenv("HORUS_FAKE_KNOWN") != "" && !platform.IsFile(removed) {
			return 0
		}
		return 1
	}
	n, _ := strconv.Atoi(os.Getenv("HORUS_FAKE_ADD_EXIT"))
	return n
}

// fakeClaude copies the test binary to <dir>/claude and returns the dir and the path.
func fakeClaude(t *testing.T) (dir, path string) {
	t.Helper()
	return fakeClient(t, "claude")
}

// fakeClient copies the test binary to <dir>/<name> and returns the dir and the path.
func fakeClient(t *testing.T, name string) (dir, path string) {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	dir = t.TempDir()
	path = filepath.Join(dir, platform.ExeName(name))
	if err := os.WriteFile(path, data, 0o755); err != nil {
		t.Fatal(err)
	}
	return dir, path
}

func record(t *testing.T, env map[string]string) (string, func() string) {
	t.Helper()
	rec := filepath.Join(t.TempDir(), "record.txt")
	t.Setenv("HORUS_FAKE_CLAUDE", rec)
	for k, v := range env {
		t.Setenv(k, v)
	}
	return rec, func() string {
		data, _ := os.ReadFile(rec)
		return string(data)
	}
}

// repo makes a folder that looks like the repo (it has workflows/).
func repo(t *testing.T) string {
	t.Helper()
	d, err := filepath.Abs(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(d, "workflows"), 0o755); err != nil {
		t.Fatal(err)
	}
	return d
}

func register(o RegisterOptions) error {
	return Register(context.Background(), platform.Programs{}, o)
}

func TestRegisterClaudeRunsMCPAddWithTheArgumentsOfTheSpec(t *testing.T) {
	_, claude := fakeClaude(t)
	_, read := record(t, nil)
	root := repo(t)
	ask := t.TempDir()
	var out bytes.Buffer
	err := register(RegisterOptions{Program: claude, HorusPath: "/the/path/horus", Root: root, AskDir: ask, Stdout: &out, Stderr: io.Discard})
	if err != nil {
		t.Fatal(err)
	}
	got := read()
	ask, _ = filepath.EvalSymlinks(ask)
	if !strings.Contains(got, "args mcp get horus\n") {
		t.Fatalf("no question to claude:\n%s", got)
	}
	if !strings.Contains(got, "args mcp add --scope user horus -e HORUS_ROOT="+root+" -- /the/path/horus mcp\n") {
		t.Fatalf("no add command:\n%s", got)
	}
	if !strings.HasPrefix(got, "dir ") || !strings.Contains(strings.SplitN(got, "\n", 2)[0], filepath.Base(ask)) {
		t.Fatalf("the question did not run in the ask folder %s:\n%s", ask, got)
	}
	if !strings.HasPrefix(out.String(), "OK: registered for Claude Code in user scope.") {
		t.Fatalf("output: %q", out.String())
	}
}

func TestRegisterClaudeSkipsOnASecondRun(t *testing.T) {
	_, claude := fakeClaude(t)
	_, read := record(t, map[string]string{"HORUS_FAKE_KNOWN": "1"})
	var out bytes.Buffer
	if err := register(RegisterOptions{Program: claude, HorusPath: "/p/horus", Root: repo(t), AskDir: t.TempDir(), Stdout: &out}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(read(), "mcp add") {
		t.Fatalf("added a known server:\n%s", read())
	}
	if !strings.HasPrefix(out.String(), "SKIP: Claude Code already knows a server named horus") {
		t.Fatalf("output: %q", out.String())
	}
}

func TestRegisterReportsAFailedAdd(t *testing.T) {
	_, claude := fakeClaude(t)
	record(t, map[string]string{"HORUS_FAKE_ADD_EXIT": "3"})
	var out bytes.Buffer
	err := register(RegisterOptions{Program: claude, HorusPath: "/p/horus", Root: repo(t), AskDir: t.TempDir(), Stdout: &out})
	if err == nil || err.Error() != "claude mcp add failed (exit code 3)." {
		t.Fatalf("err: %v", err)
	}
	if out.Len() != 0 {
		t.Fatalf("printed OK after a failure: %q", out.String())
	}
}

func TestRegisterRefusesARootWithoutWorkflows(t *testing.T) {
	_, claude := fakeClaude(t)
	_, read := record(t, nil)
	err := register(RegisterOptions{Program: claude, HorusPath: "/p/horus", Root: t.TempDir(), AskDir: t.TempDir()})
	if err == nil || !strings.Contains(err.Error(), "has no workflows folder") {
		t.Fatalf("err: %v", err)
	}
	if read() != "" {
		t.Fatalf("called claude with a bad root: %s", read())
	}
}

// noPath is a PATH with no program on it.
type noPath struct{ platform.Programs }

func (noPath) LookPath(string) (string, error) { return "", errors.New("not found") }

// TestRegisterFindsClaudeOnThePath: without a path of claude, Register asks
// the PATH, and refuses when claude is not there.
func TestRegisterFindsClaudeOnThePath(t *testing.T) {
	dir, _ := fakeClaude(t)
	t.Setenv("PATH", dir)
	_, read := record(t, nil)
	root := repo(t)
	if err := register(RegisterOptions{HorusPath: "/x/horus", Root: root, AskDir: t.TempDir()}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(read(), "args mcp add --scope user horus -e HORUS_ROOT="+root+" -- /x/horus mcp\n") {
		t.Fatalf("record:\n%s", read())
	}
	err := Register(context.Background(), noPath{}, RegisterOptions{HorusPath: "/x/horus", Root: root})
	if err == nil || !strings.HasPrefix(err.Error(), "The claude command was not found.") {
		t.Fatalf("err: %v", err)
	}
}

// TestRegisterCodexRunsMCPAddWithTheArgumentsOfTheSpec: codex gets "mcp get\n// horus", then "mcp add horus --env HORUS_ROOT=<root> -- <horus> mcp".
func TestRegisterCodexRunsMCPAddWithTheArgumentsOfTheSpec(t *testing.T) {
	_, codex := fakeClient(t, "codex")
	_, read := record(t, nil)
	root := repo(t)
	var out bytes.Buffer
	err := register(RegisterOptions{Client: ClientCodex, Program: codex, HorusPath: "/the/path/horus", Root: root, AskDir: t.TempDir(), Stdout: &out, Stderr: io.Discard})
	if err != nil {
		t.Fatal(err)
	}
	got := read()
	if !strings.Contains(got, "args mcp get horus\n") {
		t.Fatalf("no question to codex:\n%s", got)
	}
	if !strings.Contains(got, "args mcp add horus --env HORUS_ROOT="+root+" -- /the/path/horus mcp\n") {
		t.Fatalf("no add command:\n%s", got)
	}
	if strings.Contains(got, "--scope") {
		t.Fatalf("codex got a claude flag:\n%s", got)
	}
	if !strings.HasPrefix(out.String(), "OK: registered for Codex.") {
		t.Fatalf("output: %q", out.String())
	}
}

// TestRegisterCodexSkipsWhenMCPGetExitsZero: a codex that knows the server
// gets no "mcp add".
func TestRegisterCodexSkipsWhenMCPGetExitsZero(t *testing.T) {
	_, codex := fakeClient(t, "codex")
	_, read := record(t, map[string]string{"HORUS_FAKE_KNOWN": "1"})
	var out bytes.Buffer
	if err := register(RegisterOptions{Client: ClientCodex, Program: codex, HorusPath: "/p/horus", Root: repo(t), AskDir: t.TempDir(), Stdout: &out}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(read(), "mcp add") {
		t.Fatalf("added a known server:\n%s", read())
	}
	if !strings.HasPrefix(out.String(), "SKIP: Codex already knows a server named horus") {
		t.Fatalf("output: %q", out.String())
	}
}

// TestRegisterPassesNoHorusRootWithoutARepoRoot: with an empty Root, both
// clients get an add command without HORUS_ROOT.
func TestRegisterPassesNoHorusRootWithoutARepoRoot(t *testing.T) {
	for client, want := range map[string]string{
		ClientClaude: "args mcp add --scope user horus -- /p/horus mcp\n",
		ClientCodex:  "args mcp add horus -- /p/horus mcp\n",
	} {
		_, prog := fakeClient(t, client)
		_, read := record(t, nil)
		if err := register(RegisterOptions{Client: client, Program: prog, HorusPath: "/p/horus", Root: "", AskDir: t.TempDir()}); err != nil {
			t.Fatalf("%s: %v", client, err)
		}
		if !strings.Contains(read(), want) || strings.Contains(read(), "HORUS_ROOT") {
			t.Fatalf("%s:\n%s", client, read())
		}
	}
}

func TestRegisterRefusesAnotherClientName(t *testing.T) {
	err := register(RegisterOptions{Client: "vim", Program: "/x", HorusPath: "/p/horus"})
	if err == nil || !strings.Contains(err.Error(), "claude, codex") {
		t.Fatalf("err: %v", err)
	}
}

// TestCheckMCPURL: each refusal names the part that is wrong.
func TestCheckMCPURL(t *testing.T) {
	for _, c := range []struct{ url, part string }{
		{"http://192.168.1.20:8191/mcp", ""},
		{"https://horus.example:8191/mcp", ""},
		{"/mcp", "no scheme"},
		{"192.168.1.20:8191/mcp", "no scheme"},
		{"ftp://192.168.1.20/mcp", "scheme"},
		{"http:///mcp", "no host"},
		{"http://u@192.168.1.20:8191/mcp", "user part"},
		{"http://u:p@192.168.1.20:8191/mcp", "user part"},
		{"http://192.168.1.20:8191/mcp?t=x", "query"},
		{"http://192.168.1.20:8191/mcp?", "query"},
		{"http://192.168.1.20:8191/mcp#x", "fragment"},
		{"http://192.168.1.20:8191/mcp#", "fragment"},
	} {
		err := CheckMCPURL(c.url)
		if c.part == "" && err != nil {
			t.Errorf("%q refused: %v", c.url, err)
		}
		if c.part != "" && (err == nil || !strings.Contains(err.Error(), c.part)) {
			t.Errorf("%q: error %v, want a mention of %q", c.url, err, c.part)
		}
	}
}
