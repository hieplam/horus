// The tool commands: horus list-workflows, describe-workflow, generate-image,
// generate-speech and edit-image. A script runs them where an agent calls the MCP tool
// of the same name (ADR 0056).
//
// Each command calls one tool of a horus MCP server, and prints the envelope
// of the tool to the standard output: one JSON document
// {"ok", "result", "error"}, the same bytes as the JSON text of the tool
// result, on one line. Progress and log lines go to the standard error. The
// command asks nothing on the terminal.
//
// The route names the server:
//
//	no route flag   the tools in this process: the direct path, or the job
//	                queue when HORUS_DATABASE_URL is set (in the stack)
//	-docker         horus mcp in the container <stack>-api (docker exec -i)
//	-http           /mcp of horus api, with the token of HORUS_API_TOKEN
//
// Exit code 0 = ok is true, 1 = ok is false, 2 = a flag that does not parse
// (then the standard output is empty).
package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/hieplam/horus/internal/herr"
	"github.com/hieplam/horus/internal/provision"
	"github.com/hieplam/horus/internal/settings"
)

// ToolCall is one call of a tool of a horus MCP server.
type ToolCall struct {
	// Command is the name of the command, for example "horus generate-speech".
	// The server gets it as the name of the client: the column caller of the
	// Horus UI shows it.
	Command string
	// Container is the container of horus mcp in the stack (-docker), or "".
	Container string
	// URL is the address of /mcp of horus api (-http), or "".
	URL string
	// Tool and Args are the tool and its arguments.
	Tool string
	Args map[string]any
	// ErrOut gets the progress messages and the log of the server.
	ErrOut io.Writer
}

// CallTool runs one tool call and gives the envelope of the tool as JSON
// text. The error is not nil when the server did not answer the call.
// cmd/horus gives the commands the MCP client. A test gives them a fake.
type CallTool func(ctx context.Context, c ToolCall) ([]byte, error)

// ListWorkflows is horus list-workflows.
func ListWorkflows(ctx context.Context, args []string, out, errOut io.Writer, call CallTool) int {
	fs := newFlags("horus list-workflows", errOut)
	route := routeFlags(fs)
	toolUsage(fs, "horus list-workflows [route]", "Prints the result of the tool list_workflows: the workflows, their kind (image, speech or image-edit) and their install state.")
	if code, done := parse(fs, args); done {
		return code
	}
	return runTool(ctx, fs, route, "list_workflows", map[string]any{}, out, errOut, call)
}

// DescribeWorkflow is horus describe-workflow. The workflow is the first
// argument, or the flag -workflow.
func DescribeWorkflow(ctx context.Context, args []string, out, errOut io.Writer, call CallTool) int {
	fs := newFlags("horus describe-workflow", errOut)
	workflow := fs.String("workflow", "", "a name from horus list-workflows, for example vi-speech")
	route := routeFlags(fs)
	toolUsage(fs, "horus describe-workflow <workflow> [route]", "Prints the result of the tool describe_workflow: for a speech workflow the voices, the tags and the limits of the text; for an image workflow the sizes and the rules of the subject.")
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		args = append([]string{"-workflow", args[0]}, args[1:]...)
	}
	if code, done := parse(fs, args); done {
		return code
	}
	return runTool(ctx, fs, route, "describe_workflow", map[string]any{"workflow": *workflow}, out, errOut, call)
}

// GenerateImage is horus generate-image. in is the standard input, for
// -subject-file -.
func GenerateImage(ctx context.Context, args []string, in io.Reader, out, errOut io.Writer, call CallTool) int {
	fs := newFlags("horus generate-image", errOut)
	workflow := fs.String("workflow", "", "a name from horus list-workflows of the kind image, for example it-illustration")
	subject := fs.String("subject", "", "the subject: the whole prompt, sent to the model as written")
	subjectFile := fs.String("subject-file", "", "a UTF-8 file with the subject, or - for the standard input")
	seed := fs.String("seed", "", "integer for a repeatable image (default: a random seed)")
	width := fs.String("width", "", "pixels (default: the workflow)")
	height := fs.String("height", "", "pixels (default: the workflow)")
	key := fs.String("idempotency-key", "", "optional key of this request")
	route := routeFlags(fs)
	toolUsage(fs, "horus generate-image -workflow <name> (-subject <text> | -subject-file <file>) [-seed n] [-width n] [-height n] [route]",
		"Prints the result of the tool generate_image. It waits until the PNG is on disk. result.path is the PNG on the machine of horus.")
	if code, done := parse(fs, args); done {
		return code
	}
	a := map[string]any{"workflow": *workflow}
	for name, v := range map[string]string{"seed": *seed, "width": *width, "height": *height} {
		if v == "" {
			continue
		}
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			fmt.Fprintf(errOut, "horus generate-image: -%s %q is not an integer\n", name, v)
			return 2
		}
		a[name] = n
	}
	if *key != "" {
		a["idempotency_key"] = *key
	}
	return runTextTool(ctx, fs, route, "generate_image", a, textFlags{"subject", *subject, *subjectFile}, in, out, errOut, call)
}

// GenerateSpeech is horus generate-speech. in is the standard input, for
// -text-file -.
func GenerateSpeech(ctx context.Context, args []string, in io.Reader, out, errOut io.Writer, call CallTool) int {
	fs := newFlags("horus generate-speech", errOut)
	workflow := fs.String("workflow", "", "a name from horus list-workflows of the kind speech, for example vi-speech")
	text := fs.String("text", "", "the text to speak, sent as written. On Windows, a command line can lose characters: use -text-file")
	textFile := fs.String("text-file", "", "a UTF-8 file with the text, or - for the standard input")
	voice := fs.String("voice", "", "a name from voices of horus describe-workflow (default: default_voice)")
	route := routeFlags(fs)
	toolUsage(fs, "horus generate-speech -workflow <name> (-text <text> | -text-file <file>) [-voice <name>] [route]",
		"Prints the result of the tool generate_speech. It waits until the audio file is on disk. result.path is the audio file on the machine of horus.")
	if code, done := parse(fs, args); done {
		return code
	}
	a := map[string]any{"workflow": *workflow}
	if *voice != "" {
		a["voice"] = *voice
	}
	return runTextTool(ctx, fs, route, "generate_speech", a, textFlags{"text", *text, *textFile}, in, out, errOut, call)
}

// EditImage is horus edit-image. in is the standard input, for
// -instruction-file -.
func EditImage(ctx context.Context, args []string, in io.Reader, out, errOut io.Writer, call CallTool) int {
	fs := newFlags("horus edit-image", errOut)
	workflow := fs.String("workflow", "", "a name from horus list-workflows of the kind image-edit, for example image-edit")
	image := fs.String("image", "", "the input image: the path of a PNG, a JPEG or a WebP file")
	instruction := fs.String("instruction", "", "the instruction: the whole caption of the wanted result, sent to the model as written")
	instructionFile := fs.String("instruction-file", "", "a UTF-8 file with the instruction, or - for the standard input")
	megapixels := fs.String("megapixels", "", "the size of the result in megapixels (default: the workflow)")
	regionsFile := fs.String("regions-file", "", "a JSON file with the regions: a list of {\"box\": [x0, y0, x1, y1], \"text\": \"...\"}, in pixels of the input image")
	seed := fs.String("seed", "", "integer for a repeatable result (default: a random seed)")
	key := fs.String("idempotency-key", "", "optional key of this request")
	route := routeFlags(fs)
	toolUsage(fs, "horus edit-image -workflow <name> -image <file> (-instruction <text> | -instruction-file <file>) [-regions-file <file>] [-megapixels n] [-seed n] [route]",
		"Prints the result of the tool edit_image. It waits until the PNG is on disk. result.path is the PNG on the machine of horus.")
	if code, done := parse(fs, args); done {
		return code
	}
	a := map[string]any{"workflow": *workflow, "image": *image}
	if *image != "" && !isID(*image) {
		// The tool takes an absolute path. A script gives a path of its
		// folder. An upload id or a job id (in the stack) stays as it is.
		if abs, err := filepath.Abs(*image); err == nil {
			a["image"] = abs
		}
	}
	if *megapixels != "" {
		mp, err := strconv.ParseFloat(*megapixels, 64)
		if err != nil {
			fmt.Fprintf(errOut, "horus edit-image: -megapixels %q is not a number\n", *megapixels)
			return 2
		}
		a["megapixels"] = mp
	}
	if *seed != "" {
		n, err := strconv.ParseInt(*seed, 10, 64)
		if err != nil {
			fmt.Fprintf(errOut, "horus edit-image: -seed %q is not an integer\n", *seed)
			return 2
		}
		a["seed"] = n
	}
	if *regionsFile != "" {
		data, err := os.ReadFile(*regionsFile)
		var regions []any
		if err == nil {
			err = json.Unmarshal(bytes.TrimPrefix(data, []byte("\ufeff")), &regions)
		}
		if err != nil {
			return finishTool(failure(herr.New("INVALID_ARGUMENT", fmt.Sprintf("cannot read the file of -regions-file as a JSON list: %v", err),
				map[string]any{"field": "regions-file"})), out, errOut)
		}
		a["regions"] = regions
	}
	if *key != "" {
		a["idempotency_key"] = *key
	}
	return runTextTool(ctx, fs, route, "edit_image", a, textFlags{"instruction", *instruction, *instructionFile}, in, out, errOut, call)
}

// TextReader is what horus read-text needs of the reader of ADR 0063.
// cmd/horus gives it the adapter internal/textread. A test gives it a fake.
type TextReader interface {
	Name() string
	Read(ctx context.Context, files []string) ([]string, error)
}

// ReadText is horus read-text: it gives the image files to the reader of
// HORUS_READER, and prints one JSON object with the name of the reader and
// the text of each file. A person or a test uses it to measure a reader on
// the controls of tests/edit before they trust it (ADR 0063). reader is nil
// when the setting names no reader.
func ReadText(ctx context.Context, args []string, out, errOut io.Writer, reader TextReader) int {
	fs := newFlags("horus read-text", errOut)
	fs.Usage = func() {
		w := fs.Output()
		fmt.Fprintln(w, "Usage: horus read-text <PNG file> [<PNG file> ...]")
		fmt.Fprintln(w, "")
		fmt.Fprintln(w, "Gives the files to the reader of the setting HORUS_READER (claude, or claude:<model>), and prints one JSON")
		fmt.Fprintln(w, "object: reader (its name) and texts (the name of each file and the text that the reader read in it).")
		fmt.Fprintln(w, "The files must be in one folder. The reader is an agent program of this machine: it sends the files to")
		fmt.Fprintln(w, "its service. Exit code 0: the reader answered. 1: no reader, or the reader failed. 2: no file.")
	}
	if code, done := parse(fs, args); done {
		return code
	}
	if fs.NArg() == 0 {
		fmt.Fprintln(errOut, "horus read-text: give one PNG file or more")
		return 2
	}
	if reader == nil {
		fmt.Fprintln(errOut, "horus read-text: the setting HORUS_READER is empty, so horus has no reader. Set it to claude")
		return 1
	}
	files := make([]string, fs.NArg())
	for i, f := range fs.Args() {
		abs, err := filepath.Abs(f)
		if err != nil {
			fmt.Fprintln(errOut, "horus read-text:", err)
			return 1
		}
		files[i] = abs
	}
	texts, err := reader.Read(ctx, files)
	if err != nil {
		fmt.Fprintln(errOut, "horus read-text:", err)
		return 1
	}
	byName := map[string]string{}
	for i, f := range files {
		byName[filepath.Base(f)] = texts[i]
	}
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(map[string]any{"reader": reader.Name(), "texts": byName})
	_, _ = out.Write(b.Bytes())
	return 0
}

// idForm is the form of an upload id and of a job id of horus: a UUIDv7 in
// lower case.
var idForm = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

func isID(s string) bool { return idForm.MatchString(s) }

// toolUsage sets the usage text of a tool command.
func toolUsage(fs *flag.FlagSet, line, does string) {
	fs.Usage = func() {
		w := fs.Output()
		fmt.Fprintln(w, "Usage: "+line)
		fmt.Fprintln(w, "")
		fmt.Fprintln(w, does)
		fmt.Fprintln(w, "The standard output is one JSON document, the envelope of the MCP tool: {\"ok\", \"result\", \"error\"}.")
		fmt.Fprintln(w, "Progress goes to the standard error. Exit code 0: ok is true. 1: ok is false (read error.code,")
		fmt.Fprintln(w, "error.action_by and error.next_step). 2: a flag that does not parse.")
		fmt.Fprintln(w, "Route: no flag runs the tool in this process. -docker runs it in horus of the stack")
		fmt.Fprintln(w, "(docker exec -i <stack>-api horus mcp). -http calls /mcp of horus api with the token of "+settings.APITokenVar+".")
		fmt.Fprintln(w, "")
		fs.PrintDefaults()
	}
}

// routeOptions are the flags of the route.
type routeOptions struct {
	docker, http *bool
	stack, url   *string
}

func routeFlags(fs *flag.FlagSet) routeOptions {
	return routeOptions{
		docker: fs.Bool("docker", false, "call horus in the stack: docker exec -i <stack>-api horus mcp"),
		stack:  fs.String("stack", settings.Stack(), "with -docker: the name of the stack (HORUS_STACK); the container is <stack>-api"),
		http:   fs.Bool("http", false, "call /mcp of horus api in the stack: http://127.0.0.1:<HORUS_API_PORT>/mcp, with the bearer token of the variable "+settings.APITokenVar),
		url:    fs.String("url", "", "with -http: the address of /mcp of horus api on another device, for example http://192.168.1.20:8191/mcp"),
	}
}

// apply puts the route in c. The text is the flag error, or "".
func (r routeOptions) apply(c *ToolCall) string {
	switch {
	case *r.docker && *r.http:
		return "-docker and -http are two ways in to the stack. Give one of them."
	case *r.url != "" && !*r.http:
		return "-url works only with -http."
	case *r.docker && *r.stack == "":
		return "-stack is empty. Give the name of the stack, for example horus."
	case *r.docker:
		c.Container = *r.stack + "-api"
	case *r.url != "":
		if err := provision.CheckMCPURL(*r.url); err != nil {
			return err.Error()
		}
		c.URL = *r.url
	case *r.http:
		port, err := settings.APIPort()
		if err != nil {
			return err.Error()
		}
		c.URL = "http://127.0.0.1:" + strconv.Itoa(port) + "/mcp"
	}
	return ""
}

// textFlags are the two flags of the one text argument of a tool: the text
// itself, or a file that holds it.
type textFlags struct{ name, value, file string }

// runTextTool reads the text argument, then runs the tool.
func runTextTool(ctx context.Context, fs *flag.FlagSet, route routeOptions, tool string, a map[string]any, t textFlags, in io.Reader, out, errOut io.Writer, call CallTool) int {
	if (t.value == "") == (t.file == "") {
		fmt.Fprintf(errOut, "%s: pass exactly one of -%s and -%s-file\n", fs.Name(), t.name, t.name)
		return 2
	}
	a[t.name] = t.value
	if t.file != "" {
		text, err := readText(t.file, in)
		if err != nil {
			return finishTool(failure(herr.New("INVALID_ARGUMENT", fmt.Sprintf("cannot read the file of -%s-file: %v", t.name, err),
				map[string]any{"field": t.name + "-file"})), out, errOut)
		}
		a[t.name] = text
	}
	return runTool(ctx, fs, route, tool, a, out, errOut, call)
}

// readText reads a text file (- is in). It removes a UTF-8 byte order mark
// at the start and the line ends at the end: an editor adds them, and they
// are not a part of the text.
func readText(path string, in io.Reader) (string, error) {
	var data []byte
	var err error
	if path == "-" {
		data, err = io.ReadAll(in)
	} else {
		data, err = os.ReadFile(path)
	}
	if err != nil {
		return "", err
	}
	return strings.TrimRight(strings.TrimPrefix(string(data), "\ufeff"), "\r\n"), nil
}

// runTool calls the tool on the route of the flags, and prints its envelope.
func runTool(ctx context.Context, fs *flag.FlagSet, route routeOptions, tool string, a map[string]any, out, errOut io.Writer, call CallTool) int {
	if fs.NArg() > 0 {
		fmt.Fprintf(errOut, "%s: no arguments allowed after the flags, got %q\n", fs.Name(), fs.Args())
		return 2
	}
	c := ToolCall{Command: fs.Name(), Tool: tool, Args: a, ErrOut: errOut}
	if problem := route.apply(&c); problem != "" {
		fmt.Fprintf(errOut, "%s: %s\n", fs.Name(), problem)
		return 2
	}
	env, err := call(ctx, c)
	if err != nil {
		env = failure(unreachable(c, err))
	}
	return finishTool(env, out, errOut)
}

// unreachable is the error of a call that the server did not answer.
func unreachable(c ToolCall, err error) *herr.Error {
	e := herr.New("NOT_READY", "the horus MCP server did not answer the call: "+err.Error(), map[string]any{"tool": c.Tool})
	switch {
	case c.Container != "":
		e.Details["down"] = []string{c.Container}
		e.NextStep = "Tell the user that the container " + c.Container + " does not answer. The user starts Docker and the stack (docker compose up -d --wait), then you run the command again."
	case c.URL != "":
		e.Details["down"] = []string{c.URL}
		e.NextStep = "Tell the user that " + c.URL + " does not answer. The user starts the stack and sets " + settings.APITokenVar + " to the token of the stack, then you run the command again."
	default:
		e = herr.New("INTERNAL", e.Message, e.Details)
	}
	return e
}

// failure is the envelope of an error that the command found itself.
func failure(e *herr.Error) []byte {
	info := e.Info()
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(struct {
		OK     bool       `json:"ok"`
		Result any        `json:"result"`
		Error  *herr.Info `json:"error"`
	}{Error: &info})
	return b.Bytes()
}

// finishTool prints the envelope on one line, and gives the exit code: 0
// only when ok is true.
func finishTool(env []byte, out, errOut io.Writer) int {
	var head struct {
		OK *bool `json:"ok"`
	}
	var line bytes.Buffer
	if json.Unmarshal(env, &head) != nil || head.OK == nil || json.Compact(&line, env) != nil {
		fmt.Fprintf(errOut, "the server gave a result that is not an envelope: %.200s\n", env)
		return finishTool(failure(herr.New("INTERNAL", "the server gave a result that is not an envelope", nil)), out, errOut)
	}
	line.WriteByte('\n')
	_, _ = out.Write(line.Bytes())
	if *head.OK {
		return 0
	}
	return 1
}
