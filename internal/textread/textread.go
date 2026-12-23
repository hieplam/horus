// Package textread is the adapter of the reader of ADR 0063: an agent
// program of the machine that reads the text of image files. horus starts
// the program as a separate process, one time for each call, and gives it
// the paths of the files. The program uses the sign-in of the user: horus
// holds no key and no token of it.
//
// The first reader is Claude Code without a session: "claude -p", with only
// the tool Read, in the folder of the files. Its answer is one JSON object
// with the text of each file.
package textread

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// DefaultModel is the model of the reader "claude": the one that named each
// changed word of the controls (the spec of edit_image, "Measured").
const DefaultModel = "sonnet"

// Timeout is the most time of one run of the reader.
var Timeout = 5 * time.Minute

// Reader is one reader: a program and its first arguments.
type Reader struct {
	name string
	// command is the program and the arguments before the prompt.
	command []string
}

// New gives the reader of the setting HORUS_READER: "claude", or
// "claude:<model>". "" gives nil and no error: no reader. Another value is
// an error that names the two forms.
func New(setting string) (*Reader, error) {
	if setting == "" {
		return nil, nil
	}
	program, model, _ := strings.Cut(setting, ":")
	if program != "claude" || (strings.Contains(setting, ":") && model == "") {
		return nil, fmt.Errorf("HORUS_READER is %q: allowed are \"claude\" and \"claude:<model>\"", setting)
	}
	if model == "" {
		model = DefaultModel
	}
	return &Reader{name: "claude " + model,
		command: []string{"claude", "--model", model, "--allowedTools", "Read", "--output-format", "json", "-p"}}, nil
}

// Command gives a reader that runs another program with the same protocol:
// the prompt as the last argument, and the answer of Claude Code on the
// standard output. A test uses it with a fake program.
func Command(name string, command ...string) *Reader { return &Reader{name: name, command: command} }

// Name names the reader, for the field reader of text_check.
func (r *Reader) Name() string { return r.name }

// prompt is the task of the reader. It says many times that the reader must
// not correct a word: a reader that corrects hides the error that the check
// must find (ADR 0063).
func prompt(names []string) string {
	return "You are a text reader. Open each of these PNG files of the current folder with the Read tool: " + strings.Join(names, ", ") + ".\n" +
		"Each file is a crop of a picture and may show a line or a few lines of printed text, or no text at all.\n" +
		"Transcribe the text of each file exactly as it is drawn, character for character:\n" +
		"- Keep every tone mark and diacritic exactly as drawn. Do NOT correct spelling, do NOT fix a word that looks misspelled or malformed, " +
		"do NOT guess a likelier word. If a letter has no mark, write it with no mark. \"D\" and \"Đ\" are different letters.\n" +
		"- Keep upper and lower case, digits and punctuation exactly as drawn.\n" +
		"- Several lines in one file: join them with one space. A line that the edge of the crop cuts so much that it cannot be read: leave it out.\n" +
		"- No text in the file: an empty string.\n" +
		"The files are independent: do not use one file to guess another. Read no other file and run no command.\n" +
		"Answer with one JSON object and nothing else: each key is a file name, and each value is the transcribed string."
}

// Read gives the text of each PNG file, in the order of files. The files
// must be in one folder. The error says what the program did.
func (r *Reader) Read(ctx context.Context, files []string) ([]string, error) {
	if len(files) == 0 {
		return []string{}, nil
	}
	dir := filepath.Dir(files[0])
	names := make([]string, len(files))
	for i, f := range files {
		if filepath.Dir(f) != dir {
			return nil, errors.New("the files of one read must be in one folder")
		}
		names[i] = filepath.Base(f)
	}
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	args := append(append([]string(nil), r.command[1:]...), prompt(names))
	cmd := exec.CommandContext(ctx, r.command[0], args...)
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("the reader %s did not answer in %s", r.name, Timeout)
		}
		return nil, fmt.Errorf("the reader %s failed: %v: %s", r.name, err, tail(stderr.String()+stdout.String(), 300))
	}
	texts, err := parse(stdout.Bytes(), names)
	if err != nil {
		return nil, fmt.Errorf("the reader %s: %w", r.name, err)
	}
	return texts, nil
}

// parse reads the answer of the program: the JSON of "claude -p
// --output-format json", whose field result holds the JSON object of the
// reader, or that object itself. The object can have a code fence around it.
func parse(out []byte, names []string) ([]string, error) {
	text := strings.TrimSpace(string(out))
	var envelope struct {
		Result  *string `json:"result"`
		IsError bool    `json:"is_error"`
	}
	if json.Unmarshal(out, &envelope) == nil && envelope.Result != nil {
		if envelope.IsError {
			return nil, fmt.Errorf("the program reports an error: %s", tail(*envelope.Result, 300))
		}
		text = strings.TrimSpace(*envelope.Result)
	}
	if i, j := strings.Index(text, "{"), strings.LastIndex(text, "}"); i >= 0 && j > i {
		text = text[i : j+1]
	}
	var byName map[string]string
	if err := json.Unmarshal([]byte(text), &byName); err != nil {
		return nil, fmt.Errorf("the answer is not a JSON object of file names and strings: %s", tail(text, 200))
	}
	texts := make([]string, len(names))
	for i, n := range names {
		t, ok := byName[n]
		if !ok {
			return nil, fmt.Errorf("the answer has no text for %s", n)
		}
		texts[i] = t
	}
	return texts, nil
}

// tail gives the last n characters of a text, on one line.
func tail(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > n {
		return "…" + string(r[len(r)-n:])
	}
	return s
}
