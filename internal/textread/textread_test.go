package textread

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
)

// TestMain makes this test program the fake reader when HORUS_FAKE_READER is
// set: it answers as "claude -p --output-format json" does, with a text for
// each PNG file of its folder, and writes its arguments and its folder to
// the file of HORUS_FAKE_READER_RECORD.
func TestMain(m *testing.M) {
	mode := os.Getenv("HORUS_FAKE_READER")
	if mode == "" {
		os.Exit(m.Run())
	}
	dir, _ := os.Getwd()
	record, _ := json.Marshal(map[string]any{"args": os.Args[1:], "dir": dir})
	_ = os.WriteFile(os.Getenv("HORUS_FAKE_READER_RECORD"), record, 0o600)
	files, _ := filepath.Glob("*.png")
	sort.Strings(files)
	texts := map[string]string{}
	for _, f := range files {
		texts[f] = "text of " + f
	}
	if mode == "missing" {
		delete(texts, files[len(files)-1])
	}
	object, _ := json.Marshal(texts)
	answer := func(result string, isError bool) {
		out, _ := json.Marshal(map[string]any{"type": "result", "is_error": isError, "result": result})
		fmt.Println(string(out))
	}
	switch mode {
	case "ok", "missing":
		answer(string(object), false)
	case "fenced":
		answer("Here is the text:\n```json\n"+string(object)+"\n```", false)
	case "plain":
		fmt.Println(string(object))
	case "error":
		answer("the sign-in ended", true)
	case "prose":
		answer("I cannot read these files.", false)
	case "exit":
		fmt.Fprintln(os.Stderr, "no sign-in")
		os.Exit(3)
	}
	os.Exit(0)
}

// crops makes n empty PNG files in a new folder.
func crops(t *testing.T, n int) []string {
	t.Helper()
	dir := t.TempDir()
	var files []string
	for i := 1; i <= n; i++ {
		p := filepath.Join(dir, fmt.Sprintf("region-%02d.png", i))
		if err := os.WriteFile(p, []byte("png"), 0o600); err != nil {
			t.Fatal(err)
		}
		files = append(files, p)
	}
	return files
}

// fake gives a reader that runs this test program in the mode, and the file
// of its record.
func fake(t *testing.T, mode string) (*Reader, string) {
	t.Helper()
	record := filepath.Join(t.TempDir(), "record.json")
	t.Setenv("HORUS_FAKE_READER", mode)
	t.Setenv("HORUS_FAKE_READER_RECORD", record)
	return Command("the fake reader", os.Args[0], "--allowedTools", "Read", "-p"), record
}

// TestReadGivesTheTextOfEachFileInOrder: the three forms of an answer, and
// what the program gets: its folder is the folder of the files, and the
// prompt is the last argument, with the name of each file and no path.
func TestReadGivesTheTextOfEachFileInOrder(t *testing.T) {
	for _, mode := range []string{"ok", "fenced", "plain"} {
		r, record := fake(t, mode)
		files := crops(t, 3)
		got, err := r.Read(context.Background(), files)
		want := []string{"text of region-01.png", "text of region-02.png", "text of region-03.png"}
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("%s: %v %v", mode, got, err)
		}
		var rec struct {
			Args []string
			Dir  string
		}
		data, _ := os.ReadFile(record)
		_ = json.Unmarshal(data, &rec)
		prompt := rec.Args[len(rec.Args)-1]
		wantDir, _ := filepath.EvalSymlinks(filepath.Dir(files[0]))
		gotDir, _ := filepath.EvalSymlinks(rec.Dir)
		if gotDir != wantDir || !strings.Contains(prompt, "region-01.png, region-02.png, region-03.png") || strings.Contains(prompt, filepath.Dir(files[0])) ||
			!strings.Contains(prompt, "Do NOT correct spelling") || strings.Join(rec.Args[:3], " ") != "--allowedTools Read -p" {
			t.Errorf("%s: the program got the folder %q and the arguments %q", mode, rec.Dir, rec.Args)
		}
	}
	r, _ := fake(t, "ok")
	if got, err := r.Read(context.Background(), nil); err != nil || len(got) != 0 {
		t.Errorf("no file: %v %v", got, err)
	}
}

// TestReadSaysWhatTheProgramDid: each failure names the reader and the cause.
func TestReadSaysWhatTheProgramDid(t *testing.T) {
	for mode, want := range map[string]string{
		"error":   "the program reports an error: the sign-in ended",
		"prose":   "the answer is not a JSON object",
		"missing": "the answer has no text for region-02.png",
		"exit":    "failed: exit status 3: no sign-in",
	} {
		r, _ := fake(t, mode)
		_, err := r.Read(context.Background(), crops(t, 2))
		if err == nil || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), "the fake reader") {
			t.Errorf("%s: error %v, want %q", mode, err, want)
		}
	}
	two := append(crops(t, 1), crops(t, 1)...)
	r, _ := fake(t, "ok")
	if _, err := r.Read(context.Background(), two); err == nil || !strings.Contains(err.Error(), "one folder") {
		t.Errorf("files of two folders: %v", err)
	}
}

// TestNewReadsTheSetting: the forms of HORUS_READER.
func TestNewReadsTheSetting(t *testing.T) {
	if r, err := New(""); r != nil || err != nil {
		t.Errorf("no setting: %v %v", r, err)
	}
	for setting, name := range map[string]string{"claude": "claude sonnet", "claude:haiku": "claude haiku"} {
		r, err := New(setting)
		if err != nil || r.Name() != name || r.command[0] != "claude" || !strings.Contains(strings.Join(r.command, " "), "--allowedTools Read") {
			t.Errorf("%s: %+v %v", setting, r, err)
		}
	}
	for _, setting := range []string{"gpt", "claude:", "/bin/sh"} {
		if r, err := New(setting); r != nil || err == nil || !strings.Contains(err.Error(), "allowed are") {
			t.Errorf("%s: %v %v", setting, r, err)
		}
	}
}
