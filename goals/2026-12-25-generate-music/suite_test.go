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
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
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
	ok, out := goTest(t, dir, pkg, name)
	if strings.Contains(out, "[build failed]") || strings.Contains(out, "[setup failed]") {
		t.Fatalf("the stub %q does not build, so it proves nothing:\n%s", stub, tail(out, 15))
	}
	if ok {
		t.Errorf("the stub %q passes %s: the test proves nothing against it", stub, name)
	}
}

// musicFile is the service of generate_music. mainPkg has the tests of the
// tool through the wiring of the program, against the fake ComfyUI, and
// serverPkg those of the tool with a job queue in memory.
const (
	musicFile = "internal/generate/music.go"
	mainPkg   = "./cmd/horus"
	serverPkg = "./internal/mcpserver"
)

// buildHorus builds the program of this repo, and gives its path.
func buildHorus(t *testing.T) string {
	t.Helper()
	horus := filepath.Join(t.TempDir(), "horus")
	if code, out := run(t, root, nil, "go", "build", "-o", horus, "./cmd/horus"); code != 0 {
		t.Fatalf("go build: %s", tail(out, 15))
	}
	return horus
}

// checkPython gives a Python that has the packages of the contract test, as
// scripts/stack-contract.sh finds it.
func checkPython(t *testing.T) string {
	t.Helper()
	for _, c := range []string{os.Getenv("HORUS_CHECK_PYTHON"), filepath.Join(".scratch", "check-venv", "bin", "python"), "python3.12", "python3"} {
		if c == "" {
			continue
		}
		if filepath.Base(c) != c && !filepath.IsAbs(c) {
			c, _ = filepath.Abs(filepath.Join(root, c))
			if _, err := os.Stat(c); err != nil {
				continue
			}
		}
		if code, _ := run(t, root, nil, c, "-c", "import mcp, httpx2"); code == 0 {
			return c
		}
	}
	t.Fatal("no Python has the packages of tests/requirements.txt: run scripts/check.sh journey one time, or set HORUS_CHECK_PYTHON")
	return ""
}

// contractPasses runs tests/mcp_contract.py on the program of this repo. Each
// of lines must be the start of one PASS line.
func contractPasses(t *testing.T, lines ...string) {
	t.Helper()
	_, out := run(t, root, nil, checkPython(t), "tests/mcp_contract.py", "--server-cmd", buildHorus(t), "mcp")
	for _, line := range lines {
		if !strings.Contains(out, "\nPASS  "+line) {
			t.Errorf("tests/mcp_contract.py has no line %q\n%s", "PASS  "+line, tail(out, 12))
		}
	}
}

// stackContract runs scripts/stack-contract.sh one time for the suite: the
// contract test on a test stack in Docker, over stdio and then over HTTP.
var stackContract = sync.OnceValues(func() (string, error) {
	cmd := exec.Command("bash", "scripts/stack-contract.sh")
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	return string(out), err
})

// stackContractPasses reads the run on the test stack. Each of lines must be
// the start of a PASS line of both runs.
func stackContractPasses(t *testing.T, lines ...string) {
	t.Helper()
	out, err := stackContract()
	if err != nil {
		t.Fatalf("scripts/stack-contract.sh: %v\n%s", err, tail(out, 40))
	}
	for _, line := range lines {
		if n := strings.Count(out, "\nPASS  "+line); n != 2 {
			t.Errorf("the contract test on the stack has the line %q %d times, want 2 (stdio and HTTP)", "PASS  "+line, n)
		}
	}
}

// audioCheck runs tests/music/audio.py --check on a file, for a request of 60 seconds.
func audioCheck(t *testing.T, file string) (bool, string) {
	t.Helper()
	code, out := run(t, root, nil, "python3", "tests/music/audio.py", file, "--check", "60")
	if code == 2 {
		t.Fatalf("tests/music/audio.py read no audio in %s:\n%s", file, out)
	}
	return code == 0, out
}

// TestMusicByDescription is the row music-by-description: a real song of 60
// seconds with each of the 2 workflows, then the audio check on the file. The
// stubs are files that a wrong tool would return: one with no sound and one
// of 2 seconds. The audio check must refuse both, and take a good file. The
// real part runs only with HORUS_MUSIC_REAL=1.
func TestMusicByDescription(t *testing.T) {
	if code, out := run(t, root, nil, "python3", "tests/music/audio.py", "--selftest"); code != 0 {
		t.Fatalf("the limits of tests/music/audio.py are not those of the spec:\n%s", out)
	}
	dir := t.TempDir()
	for _, c := range []struct {
		name, source string
		pass         bool
	}{
		{"a file of 60 seconds with sound", "anoisesrc=d=60:a=0.3", true},
		{"the stub: a silent file", "anullsrc=d=60", false},
		{"the stub: a file of 2 seconds", "anoisesrc=d=2:a=0.3", false},
	} {
		file := filepath.Join(dir, "audio.flac")
		if code, out := run(t, root, nil, "ffmpeg", "-y", "-f", "lavfi", "-i", c.source, file); code != 0 {
			t.Fatalf("ffmpeg: %s", tail(out, 5))
		}
		if ok, out := audioCheck(t, file); ok != c.pass {
			t.Errorf("%s: pass %v, want %v\n%s", c.name, ok, c.pass, out)
		}
	}
	if t.Failed() {
		return
	}
	if os.Getenv("HORUS_MUSIC_REAL") != "1" {
		t.Skip("the real part needs the GPU machine with ComfyUI and the model files of music-fast and music-clear-voice, and HORUS_MUSIC_REAL=1")
	}
	horus := buildHorus(t)
	for _, workflow := range []string{"music-fast", "music-clear-voice"} {
		code, out := run(t, root, nil, horus, "generate-music", "-workflow", workflow, "-style-file", "tests/music/song/style.txt",
			"-theme-file", "tests/music/song/theme.txt", "-lyrics-file", "tests/music/song/lyrics.txt",
			"-duration-seconds", "60", "-bpm", "96", "-key", "G major", "-seed", "7")
		line := out[strings.LastIndex(strings.TrimSpace(out), "\n")+1:]
		var env struct {
			OK     bool
			Result struct {
				Path    string
				Seconds float64
			}
		}
		if err := json.Unmarshal([]byte(line), &env); err != nil || code != 0 || !env.OK {
			t.Errorf("horus generate-music with %s: exit code %d\n%s", workflow, code, tail(out, 15))
			continue
		}
		ok, report := audioCheck(t, env.Result.Path)
		t.Logf("%s took %.0f s:\n%s", workflow, env.Result.Seconds, report)
		if !ok {
			t.Errorf("the song of %s fails the audio check", workflow)
		}
	}
}

// TestShortFileIsAnError is the row short-file-is-an-error: a fake ComfyUI
// gives a file of 2 seconds for a request of 60. The stub is a tool that
// returns the short file with ok true.
func TestShortFileIsAnError(t *testing.T) {
	const name = "TestShortMusicIsAnError"
	mustPass(t, mainPkg, name)
	mustPass(t, "./internal/generate", "TestCheckLengthLimit")
	mustFail(t, "a tool that returns the short file with ok true", musicFile,
		"return checkLength(length, p.DurationSeconds, jobID)", "return nil", mainPkg, name)
}

// TestTextAsWritten is the row text-as-written: the checks of
// tests/mcp_contract.py on the inputs that the fake ComfyUI gets, and on the
// committed graphs. The stubs are a tool that adds a word and a tool that
// drops the theme.
func TestTextAsWritten(t *testing.T) {
	const sent = ": horus sends the style, the theme and the lyrics as written, byte for byte, and adds only the fixed labels of the model (0 other characters)"
	const graph = ": the graph holds no style, no theme and no lyrics, and each label is a label of the model"
	contractPasses(t, "music-fast"+sent, "music-clear-voice"+sent, "music-fast"+graph, "music-clear-voice"+graph,
		"music-fast: manifest has no theme and no caption style file", "music-clear-voice: manifest has no theme and no caption style file")
	const name = "TestMusicTextAsWritten"
	mustPass(t, mainPkg, name)
	mustFail(t, "a tool that adds a word", musicFile, "return b.String()\n}", "return b.String() + \" epic\"\n}", mainPkg, name)
	mustFail(t, "a tool that drops the theme", musicFile, `"theme": p.Theme}`, `"theme": ""}`, mainPkg, name)
}

// TestRefusalStopsBeforeWork is the row refusal-stops-before-work. On the
// direct path: each row of "What generate_music refuses" against a fake
// ComfyUI that counts each request, and against the output folder. In the
// stack: also the count of the rows in the table of jobs. There, the count of
// requests leaves out GET /system_stats, the readiness check of the stack.
func TestRefusalStopsBeforeWork(t *testing.T) {
	const name = "TestMusicRefusalsDoNoWork"
	contractPasses(t, "generate_music refuses each value over a limit -> INVALID_ARGUMENT with the field, the value and the limit",
		"the refused calls did no work: ComfyUI got 0 requests, and the output folder has no new file")
	mustPass(t, mainPkg, name)
	mustPass(t, "./internal/generate", "TestPlanMusicLimits")
	mustFail(t, "a tool that cuts 480 seconds to 300 and runs", musicFile,
		"	if !ok || secs < out.MinSeconds", "	secs = min(secs, out.MaxSeconds)\n	if !ok || secs < out.MinSeconds", mainPkg, name)
	mustFail(t, "a tool that checks after the run", musicFile,
		"(*MusicResult, error) {\n	t0 := time.Now()\n	w, p, err := checkMusic(r)",
		"(*MusicResult, error) {\n	t0 := time.Now()\n	if w, p, err := checkMusic(MusicRequest{Workflow: r.Workflow, Style: \"x\"}); err == nil {\n"+
			"		_, _ = s.runMusic(ctx, w, p, o, t0)\n	}\n	w, p, err := checkMusic(r)", mainPkg, name)
	mustFail(t, "a tool that ignores an unknown argument", "internal/mcpserver/args.go",
		"if len(unknown) > 0 {", "if false {", mainPkg, name)

	const inStack = "TestRefusedMusicMakesNoJob"
	mustPass(t, serverPkg, inStack)
	mustFail(t, "a tool that makes a job before the check", "internal/mcpserver/queue_music.go",
		"	plan, err := images.CheckMusic(r)\n",
		"	if early, err := images.CheckMusic(generate.MusicRequest{Workflow: r.Workflow, Style: \"x\"}); err == nil {\n"+
			"		job := jobdata.Job{Tool: jobdata.ToolMusic, Workflow: early.Workflow, Backend: jobdata.BackendComfyUI}\n"+
			"		if _, err := q.runPlan(ctx, c, job, early, jobs.Fingerprint{}); err != nil {\n			return nil, err\n		}\n"+
			"	}\n	plan, err := images.CheckMusic(r)\n", serverPkg, inStack)
	stackContractPasses(t, "in the stack, a refused call of generate_music does no work: INVALID_ARGUMENT, no new job row, no new file, and no request to ComfyUI")
}

// TestMusicInTheStack is the row music-in-the-stack: the contract test on a
// test stack, with a real Postgres, horus worker and horus api in Docker, and
// a fake ComfyUI. The stubs are a tool that works only on the direct path,
// and a download route that does not know the type of the file.
func TestMusicInTheStack(t *testing.T) {
	const name = "TestMusicThroughTheQueue"
	mustPass(t, serverPkg, name)
	mustFail(t, "a tool that works only on the direct path", "internal/mcpserver/tool_generate_music.go", "if q != nil {", "if false {", serverPkg, name)
	mustFail(t, "a download route with no type for a FLAC file", "internal/jobs/image.go", `, ".flac": "audio/flac"`, "", serverPkg, name)
	const job = " runs as a job of the queue: horus worker sends the three texts byte for byte, writes the FLAC file into the shared folder, and GET download_url gives the same bytes as audio/flac"
	stackContractPasses(t, "in the stack, generate_music with music-fast"+job, "in the stack, generate_music with music-clear-voice"+job,
		"in the stack, a file of 2 seconds for a request of 60 -> GENERATION_FAILED action_by=retry")
}

// TestDescribeSaysHowToWrite is the row describe-says-how-to-write: the check
// of tests/mcp_contract.py on the manifest of each music workflow. The stubs
// are a manifest with no rules and a manifest with no limits.
func TestDescribeSaysHowToWrite(t *testing.T) {
	const how = " gives the rules and the examples of the style, the theme and the lyrics, the languages, each limit, the measured time and a whole call with its audio"
	contractPasses(t, "describe_workflow of music-fast"+how, "describe_workflow of music-clear-voice"+how)
	const pkg, name = "./internal/catalog", "TestKindMusicSaysHowToWrite"
	mustPass(t, pkg, name)
	for _, workflow := range []string{"music-fast", "music-clear-voice"} {
		manifest := "workflows/" + workflow + "/manifest.json"
		mustFail(t, "a manifest with no rules", manifest, `"rules": [`, `"examples": [`, pkg, name)
		mustFail(t, "a manifest with no limits", manifest, `"max_seconds": 300,`, "", pkg, name)
	}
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
