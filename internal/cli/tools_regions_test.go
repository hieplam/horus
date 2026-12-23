package cli

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// TestEditImageReadsTheRegionsFile: the list of the file is the argument
// regions, and an id as the image stays an id (the stack).
func TestEditImageReadsTheRegionsFile(t *testing.T) {
	dir := t.TempDir()
	regions := filepath.Join(dir, "regions.json")
	if err := os.WriteFile(regions, []byte(`[{"box": [1, 2, 3, 4], "text": "Số 27"}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	const id = "01941f2a-0000-7000-8000-000000000001"
	f := &fakeTools{answer: okEnvelope}
	var out, errOut bytes.Buffer
	if code := EditImage(context.Background(), []string{"-workflow", "image-edit", "-image", id, "-instruction", "x", "-regions-file", regions}, strings.NewReader(""), &out, &errOut, f.call); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	want := []any{map[string]any{"box": []any{1.0, 2.0, 3.0, 4.0}, "text": "Số 27"}}
	if got := f.calls[0].Args; !reflect.DeepEqual(got["regions"], want) || got["image"] != id {
		t.Errorf("arguments %v", got)
	}
	// A file that is no JSON list: an envelope with INVALID_ARGUMENT, exit code 1, and no call.
	if err := os.WriteFile(regions, []byte(`{"box": 1}`), 0o644); err != nil {
		t.Fatal(err)
	}
	f = &fakeTools{answer: okEnvelope}
	out.Reset()
	if code := EditImage(context.Background(), []string{"-workflow", "image-edit", "-image", id, "-instruction", "x", "-regions-file", regions}, strings.NewReader(""), &out, &errOut, f.call); code != 1 || len(f.calls) != 0 || !strings.Contains(out.String(), "INVALID_ARGUMENT") {
		t.Errorf("a wrong regions file: exit %d, %d calls, %s", code, len(f.calls), out.String())
	}
}

// oneReader is a reader that gives one text for each file, or an error.
type oneReader struct{ err error }

func (oneReader) Name() string { return "the fake reader" }
func (r oneReader) Read(_ context.Context, files []string) ([]string, error) {
	if r.err != nil {
		return nil, r.err
	}
	out := make([]string, len(files))
	for i, f := range files {
		if !filepath.IsAbs(f) {
			return nil, errors.New("the reader gets absolute paths")
		}
		out[i] = "text of " + filepath.Base(f)
	}
	return out, nil
}

// TestReadTextPrintsTheTextOfEachFile: the JSON of horus read-text, and its
// exit codes: 0 an answer, 1 no reader or a failure, 2 no file.
func TestReadTextPrintsTheTextOfEachFile(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := ReadText(context.Background(), []string{"a.png", "b.png"}, &out, &errOut, oneReader{}); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	if want := `{"reader":"the fake reader","texts":{"a.png":"text of a.png","b.png":"text of b.png"}}` + "\n"; out.String() != want {
		t.Errorf("got  %s\nwant %s", out.String(), want)
	}
	for name, c := range map[string]struct {
		args   []string
		reader TextReader
		code   int
		text   string
	}{
		"no reader":           {[]string{"a.png"}, nil, 1, "HORUS_READER is empty"},
		"a reader that fails": {[]string{"a.png"}, oneReader{err: errors.New("no sign-in")}, 1, "no sign-in"},
		"no file":             {nil, oneReader{}, 2, "give one PNG file or more"},
	} {
		out.Reset()
		errOut.Reset()
		if code := ReadText(context.Background(), c.args, &out, &errOut, c.reader); code != c.code || !strings.Contains(errOut.String(), c.text) || out.Len() != 0 {
			t.Errorf("%s: exit %d, output %q, error %q", name, code, out.String(), errOut.String())
		}
	}
}
