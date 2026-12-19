//go:build goal

// Package goal holds the goal row of docs/specs/2026-12-19-idempotency-key-property.md:
// one test function for the row. Run it with
//
//	go test -tags goal -count=1 -timeout 30m -v ./goals/2026-12-19-idempotency-key-property
//
// It needs what scripts/check.sh fast needs: go, gofmt and python3.
package goal

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// root is the repo root. go test starts a test in the folder of its package.
var root = filepath.Join("..", "..")

const (
	// checkScript is the check command, from the repo root.
	checkScript = "scripts/check.sh"
	// propertyTest is the property test of the row, and propertyFile is its file.
	propertyTest = "TestIdempotencyKeyKeepsTheContract"
	propertyFile = "internal/jobs/idempotency_test.go"
	// recipeFile holds jobs.Recipe, which computes the key. submitFile holds
	// jobs.Service.SubmitStatus, which writes the job row.
	recipeFile = "internal/jobs/recipe.go"
	submitFile = "internal/jobs/api.go"
)

// run starts a program in the folder dir. It returns the exit code and the
// output. A program that does not start fails the row.
func run(t *testing.T, dir string, name string, args ...string) (int, string) {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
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

// lastLine gives the last line of an output that is not empty.
func lastLine(out string) string {
	lines := strings.Split(strings.TrimSpace(out), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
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
// folder, and makes the folder a git repo, because lint-public reads the file
// list of git. It returns the folder.
func copyRepo(t *testing.T) string {
	t.Helper()
	code, out := run(t, root, "git", "ls-files", "-z", "--cached", "--others", "--exclude-standard")
	if code != 0 {
		t.Fatalf("git ls-files: exit code %d\n%s", code, out)
	}
	dir := t.TempDir()
	for _, name := range strings.Split(out, "\x00") {
		if name == "" {
			continue
		}
		src := filepath.Join(root, filepath.FromSlash(name))
		info, err := os.Stat(src)
		if err != nil || info.IsDir() {
			continue // a file that the working tree removed
		}
		data, err := os.ReadFile(src)
		if err != nil {
			t.Fatal(err)
		}
		dst := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dst, data, info.Mode().Perm()); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"init", "-q"}, {"add", "-A"}} {
		if code, out := run(t, dir, "git", args...); code != 0 {
			t.Fatalf("git %s in the copy: exit code %d\n%s", args[0], code, out)
		}
	}
	return dir
}

// plant is one wrong version of horus: the file of the copy to change, the
// text of today in it, and the wrong text.
type plant struct {
	name           string
	file           string
	today, planted string
	// half is the text that the failure of the property test must hold, or "".
	half string
}

// The planted bug of the row, and the three stubs.
var (
	// keyNotRead: the recipe does not read the key of the caller.
	keyNotRead = plant{name: "the key is not read", file: recipeFile,
		today: "\tcase r.CallerKey != \"\":\n", planted: "\tcase false:\n"}
	stubs = []plant{
		// The stub of the row: a recipe that returns nothing.
		{name: "a recipe that returns nothing", file: recipeFile,
			today:   "func Recipe(r Request) (Fingerprint, error) {\n",
			planted: "func Recipe(r Request) (Fingerprint, error) {\n\tif true {\n\t\treturn Fingerprint{}, nil\n\t}\n"},
		// A queue that makes a new key for each call.
		{name: "a queue that makes a new key for each call", file: submitFile,
			today: "\tj.ID = id\n", planted: "\tj.ID = id\n\tj.IdempotencyKey = \"k1:\" + sha256Hex([]byte(id))\n", half: "first half"},
		// A recipe that gives the key of the first call to each call.
		{name: "a recipe that returns the first key for each call", file: recipeFile,
			today:   "\t\tf.Key = \"k1:\" + sha256Hex([]byte(r.Tool+\"\\n\"+r.CallerKey))\n",
			planted: "\t\tif firstKey == \"\" {\n\t\t\tfirstKey = \"k1:\" + sha256Hex([]byte(r.Tool+\"\\n\"+r.CallerKey))\n\t\t}\n\t\tf.Key = firstKey\n",
			half:    "second half"},
	}
)

// firstKeyVar is the variable of the last stub. Each plant adds it to the
// file of the recipe, so that each planted version compiles.
const firstKeyVar = "\n// firstKey is the key of the first call (planted).\nvar firstKey string\n"

// put writes the planted version of a file of the copy. It returns the
// function that puts the file of today back.
func put(t *testing.T, dir string, p plant) func() {
	t.Helper()
	path := filepath.Join(dir, filepath.FromSlash(p.file))
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(src), p.today) != 1 {
		t.Fatalf("%s: %s does not hold the text %q one time, so the suite cannot plant it", p.name, p.file, p.today)
	}
	if err := os.WriteFile(path, []byte(strings.Replace(string(src), p.today, p.planted, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	return func() {
		if err := os.WriteFile(path, src, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// propertyRun runs only the property test in the repo at dir.
func propertyRun(t *testing.T, dir string) (int, string) {
	t.Helper()
	return run(t, dir, "go", "test", "-count=1", "-v", "-run", "^"+propertyTest+"$", "./internal/jobs")
}

// wantRed fails the row unless the output is a failure of the property test
// that prints the request, and that holds the text half.
func wantRed(t *testing.T, name string, code int, out, half string) {
	t.Helper()
	if code == 0 || !strings.Contains(out, "--- FAIL: "+propertyTest+" ") {
		t.Fatalf("%s: exit code %d; want an exit code that is not 0 and --- FAIL: %s\n%s", name, code, propertyTest, tail(out, 30))
	}
	m := regexp.MustCompile(`(?m)^\s+idempotency_test\.go:\d+: (run \d+: .*)$`).FindStringSubmatch(out)
	if m == nil || !strings.Contains(m[1], `{tool "generate_image", `) || !strings.Contains(m[1], "idempotency_key \"") {
		t.Fatalf("%s: the failure does not print the request\n%s", name, tail(out, 30))
	}
	if half != "" && !strings.Contains(m[1], half) {
		t.Fatalf("%s: the failure is not of the %s: %s", name, half, m[1])
	}
	t.Logf("%s: exit code %d, %s", name, code, m[1])
}

// TestG6: the part of horus of the row. horus has one property test, of the
// idempotency key. It passes in the real repo, alone and in the fast tier of
// the check command. A planted bug (the recipe does not read the key of the
// caller) makes it red, alone and in the fast tier, and the failure prints
// the request. A recipe that returns nothing fails it. A queue that makes a
// new key for each call fails its first half, and a recipe that returns the
// first key for each call fails its second half.
//
// The row also names holygrail and saber. Each of those repositories proves
// its own part: this suite tests only horus.
func TestG6(t *testing.T) {
	src, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(propertyFile)))
	if err != nil || !strings.Contains(string(src), "func "+propertyTest+"(t *testing.T)") {
		t.Fatalf("not built: %s has no test %s", propertyFile, propertyTest)
	}
	if !strings.Contains(string(src), "rand.NewSource(1)") {
		t.Errorf("%s does not make its requests from the fixed seed rand.NewSource(1)", propertyFile)
	}

	// The real repo: the test passes, alone and in the fast tier.
	code, out := propertyRun(t, root)
	if code != 0 || !strings.Contains(out, "--- PASS: "+propertyTest+" ") {
		t.Fatalf("the real run: exit code %d; want 0 and --- PASS: %s\n%s", code, propertyTest, tail(out, 30))
	}
	t.Logf("the real run: %s", strings.TrimSpace(regexp.MustCompile("(?m)^--- PASS: "+propertyTest+" .*$").FindString(out)))
	code, out = run(t, root, "bash", checkScript, "fast")
	last := lastLine(out)
	if code != 0 || !regexp.MustCompile(`^CHECK PASS fast \d+s$`).MatchString(last) {
		t.Fatalf("the fast tier: exit code %d, last line %q; want 0 and CHECK PASS fast <n>s\n%s", code, last, tail(out, 40))
	}
	t.Logf("the fast tier: %s", last)

	// A copy of the repo, with the variable of the last stub.
	dir := copyRepo(t)
	recipe := filepath.Join(dir, filepath.FromSlash(recipeFile))
	text, err := os.ReadFile(recipe)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(recipe, append(text, firstKeyVar...), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, out := propertyRun(t, dir); code != 0 {
		t.Fatalf("the copy with no planted bug: exit code %d, want 0\n%s", code, tail(out, 30))
	}

	// The planted bug: red alone, and red in the fast tier.
	back := put(t, dir, keyNotRead)
	code, out = propertyRun(t, dir)
	wantRed(t, keyNotRead.name, code, out, "")
	code, out = run(t, dir, "bash", checkScript, "fast")
	last = lastLine(out)
	if code == 0 || !strings.HasPrefix(last, "CHECK FAIL fast test: ") {
		t.Fatalf("%s, the fast tier: exit code %d, last line %q; want an exit code that is not 0 and CHECK FAIL fast test: ...\n%s", keyNotRead.name, code, last, tail(out, 40))
	}
	wantRed(t, keyNotRead.name+", the fast tier", code, out, "")
	back()

	// The stubs.
	for _, p := range stubs {
		back := put(t, dir, p)
		code, out := propertyRun(t, dir)
		wantRed(t, p.name, code, out, p.half)
		back()
	}
}
