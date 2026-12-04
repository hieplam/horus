//go:build goal

package goal

import (
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"
)

// installTest is the Go test of install_workflow in the stack that the build
// task adds to internal/mcpserver (the oracle of the row
// speech-setup-in-stack, part 2):
//
//	func TestInstallSpeechWorkflowInStack(t *testing.T)
//
// The test calls install_workflow of vi-speech, with both consents, on an MCP
// server of the stack (horus-api: the models folder of the stack and the
// speech models folder of the stack). A fake download server gives each file
// of workflows/vi-speech/models.json, with its size and its SHA-256. The
// speech models folder is a temporary folder. The test lists the files that
// install_workflow wrote, and the files that changed in each other folder of
// the server (the models folder of the stack, the output folder, the speech
// folder outside models/). It logs its measurements with t.Logf, in these
// two forms, which this suite reads:
//
//	speech model file: <folder>/<file name> <bytes>
//	changed outside the speech models folder: <count>
//
// One line "speech model file" for each file in the temporary speech models
// folder after the call, as a path relative to that folder with "/", and its
// size in bytes. One line "changed outside the speech models folder" with the
// count of the files that the call made, changed or deleted in another
// folder.
const installTest = "TestInstallSpeechWorkflowInStack"

// TestSpeechSetupInStack is the oracle of the row speech-setup-in-stack: in
// the stack, list_workflows shows vi-speech as installed when its model files
// are in the speech models folder, and install_workflow of vi-speech in the
// stack downloads only those model files.
//
// Part 1: the speech models folder of the PC holds each file of
// workflows/vi-speech/models.json with its size (the setup of the host), and
// list_workflows on the real stack gives vi-speech the install_state
// installed. Part 2: go test runs installTest in internal/mcpserver; it must
// pass, and its log must name each file of models.json with its size, no
// other file, and 0 changed files outside the speech models folder.
func TestSpeechSetupInStack(t *testing.T) {
	files := speechModelFiles(t)
	checkLogProblems(t, files) // the reader of the log of installTest, on fixed logs

	// Part 1: list_workflows on the real stack.
	needHostSpeechModels(t, files)
	needReady(t)
	sess, err := openSession(mainURL(t), stackToken(t))
	if err != nil {
		t.Fatalf("/mcp of the main listener gives no session: %v", err)
	}
	defer sess.close()
	a, _, err := call(sess, "list_workflows", map[string]any{}, time.Minute)
	if err != nil {
		t.Fatalf("list_workflows: %v", err)
	}
	if !a.OK {
		t.Fatal(failText("list_workflows", "the stack", a))
	}
	var listed []struct {
		Name         string `json:"name"`
		Kind         string `json:"kind"`
		InstallState string `json:"install_state"`
	}
	b, _ := json.Marshal(a.Result["workflows"])
	if err := json.Unmarshal(b, &listed); err != nil {
		t.Fatalf("list_workflows has no list workflows: %v", err)
	}
	installed := 0
	state := "(not in the list)"
	for _, w := range listed {
		if w.Name == speechWorkflow {
			state = w.InstallState
			if w.Kind != "speech" {
				t.Errorf("list_workflows gives %s the kind %q, want speech", speechWorkflow, w.Kind)
			}
		}
	}
	if state == "installed" {
		installed++
	} else {
		t.Errorf("not built: list_workflows of the real stack gives %s the install_state %q, want installed: the stack does not find the %d model files that the speech models folder of the PC holds",
			speechWorkflow, state, len(files))
	}
	t.Logf("list_workflows of the real stack: %s is %s", speechWorkflow, state)

	// Part 2: the Go test of install_workflow in the stack.
	for _, p := range installProblems(t, files) {
		t.Error(p)
	}
	t.Logf("speech workflows that the stack shows as installed: %d", installed)
}

// speechModelFiles gives each model file of workflows/vi-speech/models.json:
// its path in the speech models folder (<folder>/<file name>) and its size.
func speechModelFiles(t *testing.T) map[string]int64 {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(suiteDir, "workflows", speechWorkflow, "models.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Files []struct {
			RepoPath string `json:"repo_path"`
			Folder   string `json:"folder"`
			Bytes    int64  `json:"bytes"`
		} `json:"files"`
	}
	if err := json.Unmarshal(data, &m); err != nil || len(m.Files) == 0 {
		t.Fatalf("workflows/%s/models.json has no files: %v", speechWorkflow, err)
	}
	out := map[string]int64{}
	for _, f := range m.Files {
		out[path.Join(f.Folder, path.Base(f.RepoPath))] = f.Bytes
	}
	return out
}

// needHostSpeechModels ends the test when the speech models folder of the PC
// (models/ of HORUS_SPEECH_DIR, default <home>/horus/speech) does not hold
// each model file with its size: then installed false is the right answer of
// the stack, and the row cannot be checked.
func needHostSpeechModels(t *testing.T, files map[string]int64) {
	t.Helper()
	dir := os.Getenv("HORUS_SPEECH_DIR")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			t.Fatal(err)
		}
		dir = filepath.Join(home, "horus", "speech")
	}
	var missing []string
	for name, size := range files {
		info, err := os.Stat(filepath.Join(dir, "models", filepath.FromSlash(name)))
		if err != nil || info.Size() != size {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		t.Fatalf("the speech models folder of the PC (models/ of HORUS_SPEECH_DIR) does not hold %d of the %d files of workflows/%s/models.json with their sizes, so the row cannot be checked: %s. Set up %s on the PC first: horus setup %s -yes",
			len(missing), len(files), speechWorkflow, strings.Join(missing, ", "), speechWorkflow, speechWorkflow)
	}
}

var (
	fileLine    = regexp.MustCompile(`(?m)speech model file: (\S+) (\d+)\s*$`)
	outsideLine = regexp.MustCompile(`(?m)changed outside the speech models folder: (\d+)\s*$`)
)

// installProblems runs installTest with go test, and gives what is wrong.
// go test -run with no matching test passes and prints "no tests to run", so
// the output must have the line "--- PASS: <installTest>".
func installProblems(t *testing.T, files map[string]int64) []string {
	t.Helper()
	code, out := runProgram(t, suiteDir, nil, "go", "test", "-count=1", "-run", "^"+installTest+"$", "-v", "./internal/mcpserver")
	out = strings.ReplaceAll(out, "\r\n", "\n")
	if !regexp.MustCompile(`(?m)^--- PASS: ` + installTest + ` `).MatchString(out) {
		if strings.Contains(out, "no tests to run") {
			return []string{fmt.Sprintf("not built: internal/mcpserver has no test %s of install_workflow of %s in the stack: go test -run prints \"no tests to run\"",
				installTest, speechWorkflow)}
		}
		return []string{fmt.Sprintf("go test -run '^%s$' ./internal/mcpserver: exit code %d, and no line --- PASS: %s\n%s", installTest, code, installTest, tail(out))}
	}
	return logProblems(out, files)
}

// logProblems compares the log of installTest with the model files of
// models.json: the same files with the same sizes, and 0 changed files
// outside the speech models folder.
func logProblems(out string, files map[string]int64) []string {
	var bad []string
	got := map[string]int64{}
	for _, m := range fileLine.FindAllStringSubmatch(out, -1) {
		n, _ := strconv.ParseInt(m[2], 10, 64)
		got[m[1]] = n
	}
	for name, size := range files {
		switch n, ok := got[name]; {
		case !ok:
			bad = append(bad, fmt.Sprintf("%s: the log has no line \"speech model file: %s %d\"", installTest, name, size))
		case n != size:
			bad = append(bad, fmt.Sprintf("%s: the file %s has %d bytes, want %d", installTest, name, n, size))
		}
	}
	for name := range got {
		if _, ok := files[name]; !ok {
			bad = append(bad, fmt.Sprintf("%s: the speech models folder holds %s, which is not in workflows/%s/models.json", installTest, name, speechWorkflow))
		}
	}
	switch counts := outsideLine.FindAllStringSubmatch(out, -1); {
	case len(counts) != 1:
		bad = append(bad, fmt.Sprintf("%s: the log has %d lines \"changed outside the speech models folder: <count>\", want 1", installTest, len(counts)))
	case counts[0][1] != "0":
		bad = append(bad, fmt.Sprintf("%s: install_workflow changed %s files outside the speech models folder, want 0", installTest, counts[0][1]))
	}
	sort.Strings(bad)
	return bad
}

// checkLogProblems fixes logProblems on fixed logs: the full log passes, and
// a missing file, a wrong size, a file that is not in models.json, a count
// above 0 and a log with no lines each fail.
func checkLogProblems(t *testing.T, files map[string]int64) {
	t.Helper()
	var names []string
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	log := func(skip string, extra ...string) string {
		var lines []string
		for _, name := range names {
			if name != skip {
				lines = append(lines, fmt.Sprintf("    x_test.go:1: speech model file: %s %d", name, files[name]))
			}
		}
		return strings.Join(append(lines, extra...), "\n") + "\n"
	}
	zero := "    x_test.go:2: changed outside the speech models folder: 0"
	cases := []struct {
		name, log string
		pass      bool
	}{
		{"the full log", log("", zero), true},
		{"a missing file", log(names[0], zero), false},
		{"a wrong size", log("", zero, fmt.Sprintf("    x_test.go:1: speech model file: %s %d", names[0], files[names[0]]+1)), false},
		{"a file that is not in models.json", log("", zero, "    x_test.go:1: speech model file: venv/python.exe 1"), false},
		{"a changed file outside", log("", "    x_test.go:2: changed outside the speech models folder: 2"), false},
		{"no count line", log(""), false},
		{"no lines", "--- PASS: " + installTest + " (0.01s)\n", false},
	}
	for _, c := range cases {
		if got := logProblems(c.log, files); (len(got) == 0) != c.pass {
			t.Errorf("logProblems on %s: %d problems %v, want pass %v", c.name, len(got), got, c.pass)
		}
	}
}

// tail gives the last 40 lines of out.
func tail(out string) string {
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	if len(lines) > 40 {
		lines = lines[len(lines)-40:]
	}
	return strings.Join(lines, "\n")
}
