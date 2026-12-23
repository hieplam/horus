// Tests of the tool commands with a fake MCP client.
package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const okEnvelope = `{
 "ok": true,
 "result": {"path": "D:\\out\\a.wav"},
 "error": null
}`

// fakeTools records each call and gives the answer.
type fakeTools struct {
	calls  []ToolCall
	answer string
	err    error
}

func (f *fakeTools) call(_ context.Context, c ToolCall) ([]byte, error) {
	f.calls = append(f.calls, c)
	return []byte(f.answer), f.err
}

// TestToolCommandsSendTheArgumentsOfTheFlags: each command calls its tool
// with the arguments of its flags, and with the text of the file: without
// the byte order mark and without the line ends at the end.
func TestToolCommandsSendTheArgumentsOfTheFlags(t *testing.T) {
	dir := t.TempDir()
	text := filepath.Join(dir, "text.txt")
	if err := os.WriteFile(text, []byte("\ufeffXin chào.\nTạm biệt.\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	stdin := strings.NewReader("a red box\n")
	for _, c := range []struct {
		name string
		run  func(f *fakeTools, out, errOut *bytes.Buffer) int
		want ToolCall
	}{
		{"list-workflows", func(f *fakeTools, out, errOut *bytes.Buffer) int {
			return ListWorkflows(context.Background(), nil, out, errOut, f.call)
		}, ToolCall{Command: "horus list-workflows", Tool: "list_workflows", Args: map[string]any{}}},
		{"describe-workflow with the name first", func(f *fakeTools, out, errOut *bytes.Buffer) int {
			return DescribeWorkflow(context.Background(), []string{"vi-speech", "-docker", "-stack", "horus_test"}, out, errOut, f.call)
		}, ToolCall{Command: "horus describe-workflow", Container: "horus_test-api", Tool: "describe_workflow", Args: map[string]any{"workflow": "vi-speech"}}},
		{"generate-speech", func(f *fakeTools, out, errOut *bytes.Buffer) int {
			return GenerateSpeech(context.Background(), []string{"-workflow", "vi-speech", "-voice", "Hải Đăng", "-text-file", text, "-http", "-url", "http://192.168.1.20:8191/mcp"}, stdin, out, errOut, f.call)
		}, ToolCall{Command: "horus generate-speech", URL: "http://192.168.1.20:8191/mcp", Tool: "generate_speech",
			Args: map[string]any{"workflow": "vi-speech", "voice": "Hải Đăng", "text": "Xin chào.\nTạm biệt."}}},
		{"generate-image", func(f *fakeTools, out, errOut *bytes.Buffer) int {
			return GenerateImage(context.Background(), []string{"-workflow", "it-illustration", "-subject-file", "-", "-seed", "7", "-width", "1024", "-idempotency-key", "k"}, stdin, out, errOut, f.call)
		}, ToolCall{Command: "horus generate-image", Tool: "generate_image",
			Args: map[string]any{"workflow": "it-illustration", "subject": "a red box", "seed": int64(7), "width": int64(1024), "idempotency_key": "k"}}},
		{"edit-image", func(f *fakeTools, out, errOut *bytes.Buffer) int {
			return EditImage(context.Background(), []string{"-workflow", "image-edit", "-image", text, "-instruction-file", text, "-megapixels", "2.5", "-seed", "7"}, stdin, out, errOut, f.call)
		}, ToolCall{Command: "horus edit-image", Tool: "edit_image",
			Args: map[string]any{"workflow": "image-edit", "image": text, "instruction": "Xin chào.\nTạm biệt.", "megapixels": 2.5, "seed": int64(7)}}},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := &fakeTools{answer: okEnvelope}
			var out, errOut bytes.Buffer
			if code := c.run(f, &out, &errOut); code != 0 {
				t.Fatalf("exit %d, want 0: %s", code, errOut.String())
			}
			if len(f.calls) != 1 {
				t.Fatalf("%d calls, want 1", len(f.calls))
			}
			got := f.calls[0]
			got.ErrOut = nil
			if !reflect.DeepEqual(got, c.want) {
				t.Errorf("call\n got %#v\nwant %#v", got, c.want)
			}
			// The standard output is the envelope of the tool on one line, in
			// the key order of the tool.
			if want := `{"ok":true,"result":{"path":"D:\\out\\a.wav"},"error":null}` + "\n"; out.String() != want {
				t.Errorf("standard output %q, want %q", out.String(), want)
			}
		})
	}
}

// TestToolCommandExitCodes: ok false exits 1 with the envelope of the tool. A
// server that does not answer exits 1 with an envelope NOT_READY that names
// the route. A file that does not exist exits 1 with INVALID_ARGUMENT, and
// no call. A wrong flag exits 2 with an empty standard output, and no call.
func TestToolCommandExitCodes(t *testing.T) {
	failed := `{"ok": false, "result": null, "error": {"code": "INVALID_ARGUMENT", "action_by": "caller", "next_step": "x"}}`
	missing := filepath.Join(t.TempDir(), "none.txt")
	for _, c := range []struct {
		name      string
		args      []string
		answer    string
		err       error
		code      int
		errorCode string // error.code of the envelope; "" = the standard output is empty
		down      string // details.down[0]
		calls     int
	}{
		{"the tool refuses", []string{"-workflow", "vi-speech", "-text", "hi", "-voice", "nope"}, failed, nil, 1, "INVALID_ARGUMENT", "", 1},
		{"the container does not answer", []string{"-workflow", "vi-speech", "-text", "hi", "-docker"}, "", errors.New("EOF"), 1, "NOT_READY", "horus-api", 1},
		{"/mcp does not answer", []string{"-workflow", "vi-speech", "-text", "hi", "-http", "-url", "http://10.0.0.9:8191/mcp"}, "", errors.New("refused"), 1, "NOT_READY", "http://10.0.0.9:8191/mcp", 1},
		{"the tools of this process fail", []string{"-workflow", "vi-speech", "-text", "hi"}, "", errors.New("boom"), 1, "INTERNAL", "", 1},
		{"the result is not an envelope", []string{"-workflow", "vi-speech", "-text", "hi"}, "not JSON", nil, 1, "INTERNAL", "", 1},
		{"the text file does not exist", []string{"-workflow", "vi-speech", "-text-file", missing}, okEnvelope, nil, 1, "INVALID_ARGUMENT", "", 0},
		{"no text", []string{"-workflow", "vi-speech"}, okEnvelope, nil, 2, "", "", 0},
		{"a text and a text file", []string{"-workflow", "vi-speech", "-text", "a", "-text-file", missing}, okEnvelope, nil, 2, "", "", 0},
		{"-docker and -http", []string{"-workflow", "vi-speech", "-text", "a", "-docker", "-http"}, okEnvelope, nil, 2, "", "", 0},
		{"-url without -http", []string{"-workflow", "vi-speech", "-text", "a", "-url", "http://x/mcp"}, okEnvelope, nil, 2, "", "", 0},
		{"a URL with a query", []string{"-workflow", "vi-speech", "-text", "a", "-http", "-url", "http://x/mcp?token=1"}, okEnvelope, nil, 2, "", "", 0},
		{"an argument after the flags", []string{"-workflow", "vi-speech", "-text", "a", "more"}, okEnvelope, nil, 2, "", "", 0},
		{"a flag that does not exist", []string{"-format", "mp3"}, okEnvelope, nil, 2, "", "", 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv("HORUS_STACK", "horus")
			f := &fakeTools{answer: c.answer, err: c.err}
			var out, errOut bytes.Buffer
			code := GenerateSpeech(context.Background(), c.args, strings.NewReader(""), &out, &errOut, f.call)
			if code != c.code || len(f.calls) != c.calls {
				t.Fatalf("exit %d with %d calls, want exit %d with %d calls. Standard error: %s", code, len(f.calls), c.code, c.calls, errOut.String())
			}
			if c.errorCode == "" {
				if out.Len() != 0 || errOut.Len() == 0 {
					t.Fatalf("standard output %q, standard error %q: want only a line on the standard error", out.String(), errOut.String())
				}
				return
			}
			var env struct {
				OK    *bool
				Error struct {
					Code     string
					ActionBy string `json:"action_by"`
					NextStep string `json:"next_step"`
					Details  struct{ Down []string }
				}
			}
			if err := json.Unmarshal(out.Bytes(), &env); err != nil || strings.Count(out.String(), "\n") != 1 {
				t.Fatalf("the standard output is not one JSON document on one line: %v: %q", err, out.String())
			}
			if env.OK == nil || *env.OK || env.Error.Code != c.errorCode || env.Error.ActionBy == "" || env.Error.NextStep == "" {
				t.Fatalf("envelope %s, want ok false with error.code %s, action_by and next_step", out.String(), c.errorCode)
			}
			if c.down != "" && (len(env.Error.Details.Down) != 1 || env.Error.Details.Down[0] != c.down || !strings.Contains(env.Error.NextStep, c.down)) {
				t.Errorf("envelope %s: details.down and next_step must name %s", out.String(), c.down)
			}
		})
	}
}

// TestGenerateImageRefusesASizeThatIsNotANumber: exit 2, no call.
func TestGenerateImageRefusesASizeThatIsNotANumber(t *testing.T) {
	f := &fakeTools{answer: okEnvelope}
	var out, errOut bytes.Buffer
	code := GenerateImage(context.Background(), []string{"-workflow", "w", "-subject", "s", "-width", "wide"}, strings.NewReader(""), &out, &errOut, f.call)
	if code != 2 || len(f.calls) != 0 || out.Len() != 0 || !strings.Contains(errOut.String(), "-width") {
		t.Fatalf("exit %d, %d calls, standard output %q, standard error %q", code, len(f.calls), out.String(), errOut.String())
	}
}
