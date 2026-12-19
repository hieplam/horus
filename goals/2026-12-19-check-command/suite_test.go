//go:build goal

// Package goal holds the goal rows of docs/specs/2026-12-19-check-command.md:
// one test function for each row. Run it with
//
//	go test -tags goal -count=1 -timeout 60m -v ./goals/2026-12-19-check-command
//
// It needs what scripts/check.sh journey needs: go, python3, and docker with
// compose. TestG3 builds the two images of the stack, so it takes minutes.
package goal

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// root is the repo root. go test starts a test in the folder of its package.
var root = filepath.Join("..", "..")

// checkScript is the check command, from the repo root.
const checkScript = "scripts/check.sh"

// run starts a program in the folder dir with more environment variables. It
// returns the exit code and the output. A program that does not start fails
// the row.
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

// needScript fails the row while the check command is not built.
func needScript(t *testing.T) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(checkScript))); err != nil {
		t.Fatalf("not built: %s is missing", checkScript)
	}
}

// copyRepo copies each file of the repo that git does not ignore into a new
// folder, and makes the folder a git repo, because lint-public reads the file
// list of git. It returns the folder.
func copyRepo(t *testing.T) string {
	t.Helper()
	code, out := run(t, root, nil, "git", "ls-files", "-z", "--cached", "--others", "--exclude-standard")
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
		if code, out := run(t, dir, nil, "git", args...); code != 0 {
			t.Fatalf("git %s in the copy: exit code %d\n%s", args[0], code, out)
		}
	}
	return dir
}

// plantedTest is a wrong test: it fails in each run.
const plantedTest = "package version\n\nimport \"testing\"\n\nfunc TestPlantedWrong(t *testing.T) { t.Fatal(\"planted: this test is wrong on purpose\") }\n"

// TestG2: the fast tier of horus. The real run ends with
// "CHECK PASS fast <n>s", exits 0 and takes at most 120 s. Then a copy of the
// repo with a planted wrong test ends with "CHECK FAIL fast test: ..." and an
// exit code that is not 0. A wrapper that always prints PASS fails the
// planted case.
//
// The row also names holygrail, saber and agent-plugins. Each of those
// repositories proves its own part: this suite tests only horus.
func TestG2(t *testing.T) {
	needScript(t)
	code, out := run(t, root, nil, "bash", checkScript, "fast")
	last := lastLine(out)
	m := regexp.MustCompile(`^CHECK PASS fast (\d+)s$`).FindStringSubmatch(last)
	if code != 0 || m == nil {
		t.Fatalf("the real run: exit code %d, last line %q; want 0 and CHECK PASS fast <n>s\n%s", code, last, tail(out, 40))
	}
	if n, _ := strconv.Atoi(m[1]); n > 120 {
		t.Errorf("the fast tier took %d s, want at most 120 s", n)
	}
	t.Logf("the real run: %s", last)

	dir := copyRepo(t)
	planted := filepath.Join(dir, "internal", "version", "planted_wrong_test.go")
	if err := os.WriteFile(planted, []byte(plantedTest), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out = run(t, dir, nil, "bash", checkScript, "fast")
	last = lastLine(out)
	if code == 0 || !strings.HasPrefix(last, "CHECK FAIL fast test: ") {
		t.Fatalf("the planted wrong test: exit code %d, last line %q; want an exit code that is not 0 and CHECK FAIL fast test: ...\n%s", code, last, tail(out, 40))
	}
	if !strings.Contains(last, "TestPlantedWrong") {
		t.Errorf("the last line %q does not name the planted test TestPlantedWrong", last)
	}
	t.Logf("the planted wrong test: exit code %d, %s", code, last)
}

// postgresTests are the 9 tests of cmd/horus that the row G3 names (the audit
// of 2026-12-19).
var postgresTests = []string{"TestHorusUI", "TestRunningStep", "TestReadinessOnPostgres", "TestAPIServesMCP",
	"TestReadyWithoutTheDatabase", "TestAPIServesLAN", "TestLANLine", "TestAPIServesFiles", "TestStackSpeechOnPostgres"}

// allowSkips reads the allow list of .claude/check.json.
func allowSkips(t *testing.T) map[string]bool {
	t.Helper()
	text, err := os.ReadFile(filepath.Join(root, ".claude", "check.json"))
	if err != nil {
		t.Fatalf("not built: .claude/check.json is missing")
	}
	var file struct {
		Journey    string   `json:"journey"`
		AllowSkips []string `json:"allowSkips"`
	}
	if err := json.Unmarshal(text, &file); err != nil {
		t.Fatalf(".claude/check.json is not JSON: %v", err)
	}
	if file.Journey != checkScript+" journey" {
		t.Errorf(".claude/check.json: the journey command is %q, want %q", file.Journey, checkScript+" journey")
	}
	allowed := map[string]bool{}
	for _, name := range file.AllowSkips {
		allowed[name] = true
	}
	return allowed
}

// TestG3: the journey tier of horus. Its output names the 9 Postgres tests as
// PASS, and it has no SKIP line outside the allow list. With no database (a
// Docker that does not answer) the run is red. The ratchet is the count of
// the tests of cmd/horus that skip in the journey tier.
func TestG3(t *testing.T) {
	needScript(t)
	allowed := allowSkips(t)

	// With no database the run must not be green. DOCKER_HOST names a socket
	// that does not exist, so docker answers as it does when Docker is stopped.
	code, out := run(t, root, []string{"DOCKER_HOST=unix:///nonexistent/horus-check.sock"}, "bash", checkScript, "journey")
	last := lastLine(out)
	if code == 0 || !strings.HasPrefix(last, "CHECK FAIL journey postgres: ") {
		t.Fatalf("with no database: exit code %d, last line %q; want an exit code that is not 0 and CHECK FAIL journey postgres: ...\n%s", code, last, tail(out, 40))
	}
	t.Logf("with no database: exit code %d, %s", code, last)

	// The ratchet: the committed command of the baseline file, against the number before the build.
	var baseline map[string]struct {
		Command string   `json:"command"`
		Before  *float64 `json:"before"`
	}
	text, err := os.ReadFile("baseline.json")
	if err != nil {
		t.Fatalf("not built: baseline.json is missing")
	}
	if err := json.Unmarshal(text, &baseline); err != nil {
		t.Fatalf("baseline.json is not JSON: %v", err)
	}
	entry := baseline["G3"]
	if entry.Before == nil {
		t.Fatalf("baseline.json: the entry G3 has no number before the build")
	}
	code, out = run(t, root, nil, "bash", "-c", entry.Command)
	skipped, err := strconv.Atoi(lastLine(out))
	if code != 0 || err != nil {
		t.Fatalf("the ratchet command %q: exit code %d, last line %q; want a number\n%s", entry.Command, code, lastLine(out), tail(out, 40))
	}
	if float64(skipped) >= *entry.Before {
		t.Errorf("the ratchet: %d tests of cmd/horus skip in the journey tier, want fewer than %g (the number before the build)", skipped, *entry.Before)
	}
	t.Logf("the ratchet: skipped tests of cmd/horus in the journey tier: %g -> %d", *entry.Before, skipped)

	// The real run of the whole tier.
	code, out = run(t, root, nil, "bash", checkScript, "journey")
	last = lastLine(out)
	if code != 0 || !regexp.MustCompile(`^CHECK PASS journey \d+s$`).MatchString(last) {
		t.Fatalf("the real run: exit code %d, last line %q; want 0 and CHECK PASS journey <n>s\n%s", code, last, tail(out, 60))
	}
	for _, name := range postgresTests {
		if !regexp.MustCompile(`(?m)^--- PASS: ` + name + " ").MatchString(out) {
			t.Errorf("the output has no line --- PASS for %s", name)
		}
	}
	for _, m := range regexp.MustCompile(`(?m)^\s*(?:--- )?SKIP:? ([^\s:/]+)`).FindAllStringSubmatch(out, -1) {
		if !allowed[m[1]] {
			t.Errorf("the output has a SKIP line for %s, which allowSkips does not name", m[1])
		}
	}
	t.Logf("the real run: %s", last)
}
