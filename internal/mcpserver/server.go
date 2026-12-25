// Package mcpserver is the horus MCP server (stdio), the readiness of horus
// in the stack (ready.go), and the 4 tools that make a file through the job
// queue of the stack (queue.go, queue_edit.go, queue_speech.go and
// queue_music.go).
//
// Tools (one file each, tool_<name>.go):
//
//	list_workflows      the workflows on this machine, their kind (image, speech, image-edit or music), and if each one is installed
//	describe_workflow   one workflow in full: sizes and the subject, or the text, the voices and the details of each voice; the license
//	install_workflow    download and verify the model files of a workflow
//	uninstall_workflow  delete the model files of a workflow
//	generate_image      make one image with an image workflow; waits until the PNG is on disk
//	generate_speech     make one audio file with a speech workflow; waits until the file is on disk
//	edit_image          edit one image with an image-edit workflow; waits until the PNG is on disk
//	generate_music      make one song with a music workflow; waits until the file is on disk
//
// Every tool returns the same envelope, in structuredContent and as JSON text:
//
//	{"ok": true,  "result": {...}, "error": null}
//	{"ok": false, "result": null,  "error": {"code", "message", "retryable", "action_by", "next_step", "details"}}
//
// A failed call also sets isError. The error codes are in internal/herr and docs/mcp.md.
// The one result without the envelope is the input request roots/list of
// generate_image in the stack (caller.go): the client answers it, and the
// agent never sees it.
package mcpserver

import (
	"context"
	"encoding/json"
	"os"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hieplam/horus/internal/generate"
	"github.com/hieplam/horus/internal/jobdata"
	"github.com/hieplam/horus/internal/settings"
	"github.com/hieplam/horus/internal/version"
)

// serverInstructions is the instructions text that the server gives to a client at the start of a session.
const serverInstructions = `horus makes images, speech and music, and edits images, on this machine with local AI models. You do not need to know how.
1. Call list_workflows. Each workflow has a kind: image, speech, image-edit or music. Pick the one whose kind, summary and good_for fit.
2. Call describe_workflow for that workflow once.
   An image workflow: read subject.rules and subject.examples. horus adds no style: it sends your subject
   to the model exactly as written. You own the look, the palette, the light and the composition, so write them in the subject.
   A speech workflow: read text.rules, voices, voice_details and tags. horus sends your text as written and adds no words.
   An image-edit workflow: read instruction.rules and instruction.examples. horus sends your instruction as written and adds no words.
   A music workflow: read the rules and the examples of style, theme and lyrics, and each limit. horus sends your texts as written and adds no style.
3. For an image, call generate_image. It waits until the PNG is on disk (often 3 to 8 minutes, longer on a cold start)
   and returns its absolute path. Open the file and check it against what you asked. When that path is not on your
   machine, download the PNG from download_url with the header Authorization: Bearer <your HORUS_API_TOKEN>, then open it.
4. For speech, call generate_speech with the text and a voice. It waits until the audio file is on disk (seconds
   for a sentence) and returns its absolute path and its transcript: the words that horus read back from the file.
   You cannot listen to the file, so check wrong_word_share of the result against text.rules. When that path is not on your machine,
   download the audio file from download_url with the header Authorization: Bearer <your HORUS_API_TOKEN>.
5. To edit an image, call edit_image with the image and the instruction: the whole caption of the wanted result, with the edit in it.
   It waits until the PNG is on disk (often 2 to 5 minutes) and returns its absolute path. Open the file and check it. The model
   draws the whole picture again, so look at each part that you asked to keep, and read each text that must stay.
6. For music, call generate_music with the style (the sound), the theme (the mood and the story) and the lyrics. It waits until the
   FLAC file is on disk (typical_seconds of the workflow) and returns its absolute path. A song that ends too early is an error: call
   again. You cannot listen to the file, so give the user the path, and let the user judge the song. When that path is not on your machine,
   download the FLAC file from download_url with the header Authorization: Bearer <your HORUS_API_TOKEN>.
Every result has ok, result and error. On ok=false, read error.code, error.action_by and error.next_step:
action_by "retry" = call again, "caller" = change your arguments, "human" = ask the user to do error.next_step.
Never install or uninstall a workflow without the user's consent: those tools ask for it.`

// call is one tool call: the checked arguments and the request (for progress).
type call struct {
	args   args
	req    *mcp.CallToolRequest
	report Reporter
	// ready is the readiness report of the gate of the stack, or nil on the
	// direct path.
	ready *jobdata.Readiness
}

// tool is one tool: its definition, its argument fields and its body.
type tool struct {
	name        string
	title       string
	description string
	annotations *mcp.ToolAnnotations
	args        []field
	output      obj
	body        func(ctx context.Context, c *call) (any, error)
	// ungated: a down dependency is no error for this tool (list_workflows
	// and describe_workflow, ADR 0053). The readiness check still runs, and
	// list_workflows shows its report.
	ungated bool
}

// Images is what the tools need from the image service internal/generate.
// cmd/horus gives the server a *generate.Service. A test gives it a fake.
type Images interface {
	// Generate makes one image (the tool generate_image on the direct path).
	Generate(ctx context.Context, r generate.Request, o generate.Options) (*generate.Result, error)
	// Check checks the arguments of generate_image, and gives the plan of
	// the run (the tool generate_image in the stack). It calls no backend.
	Check(r generate.Request) (generate.Plan, error)
	// Edit edits one image (the tool edit_image on the direct path).
	Edit(ctx context.Context, r generate.EditRequest, o generate.Options) (*generate.EditResult, error)
	// CheckEdit checks the arguments of edit_image, and gives the plan of
	// the run (the tool edit_image in the stack). It calls no backend.
	CheckEdit(r generate.EditRequest) (generate.EditPlan, error)
	// Music makes one song (the tool generate_music).
	Music(ctx context.Context, r generate.MusicRequest, o generate.Options) (*generate.MusicResult, error)
	// CheckMusic checks the arguments of generate_music. It calls no backend.
	CheckMusic(r generate.MusicRequest) (generate.MusicPlan, error)
	// Running reports if the image backend answers (backend_running of list_workflows).
	Running(ctx context.Context) (bool, error)
	// FreeMemory unloads the models before uninstall_workflow deletes their files.
	FreeMemory(ctx context.Context)
}

// Options are the parts of the stack. The zero value is the direct path.
type Options struct {
	// Ready is the readiness gate of the stack: each call first runs it, and
	// a call while a dependency is down gets NOT_READY. nil: no gate.
	Ready ReadyFunc
	// Queue is the job queue of the stack. With it, each tool that makes a
	// file goes through the queue: this process never calls ComfyUI and never
	// starts a speech worker. list_workflows shows the queue. nil: the direct
	// path.
	Queue *Queue
	// Models is the models folder of the stack (ADR 0041). With it,
	// install_workflow and uninstall_workflow refuse a speech workflow, and
	// refuse each call when Models.Dir is "". The tools show the host path
	// of each model file. nil with Queue: the stack has no models folder.
	Models *Models
}

// tools is the list of the 8 tools. Each tool lives in its own file. In the
// stack (o.Queue), the model tools always get a models folder: without
// o.Models it has no folder, so install_workflow and uninstall_workflow
// refuse each call.
func tools(images Images, setup Setup, speech Speech, o Options) []tool {
	q, m := o.Queue, o.Models
	if q != nil && m == nil {
		m = &Models{}
	}
	return []tool{listWorkflows(images, setup, q), describeWorkflow(setup, m), installWorkflow(setup, m), uninstallWorkflow(images, setup, speech, m),
		generateImage(images, q), generateSpeech(speech, q), editImage(images, q), generateMusic(images, q)}
}

func (t tool) definition() *mcp.Tool {
	in, _ := json.Marshal(model(t.name+"Arguments", t.args...))
	out, _ := json.Marshal(t.output)
	return &mcp.Tool{
		Name:         t.name,
		Title:        t.title,
		Description:  t.description,
		Annotations:  t.annotations,
		InputSchema:  json.RawMessage(in),
		OutputSchema: json.RawMessage(out),
	}
}

// handler is the handler of the tool. With ready (horus mcp in the stack),
// each call first runs the 4 checks of the readiness, and a call while a
// dependency is down gets NOT_READY. nil ready: the direct path, no gate.
func (t tool) handler(ready ReadyFunc) mcp.ToolHandler {
	return func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var gate *jobdata.Readiness
		if ready != nil {
			r := ready(ctx)
			if !r.Ready && !t.ungated {
				e := notReady(r)
				logf("INFO", "call %s failed: %s", t.name, e)
				return failResult(e), nil
			}
			gate = &r
		}
		if e := removedArgument(req.Params.Arguments); e != nil {
			logf("INFO", "call %s failed: %s", t.name, e)
			return failResult(e), nil
		}
		a, e := parseArgs(req.Params.Arguments, t.args)
		if e != nil {
			logf("INFO", "call %s failed: %s", t.name, e)
			return failResult(e), nil
		}
		logf("INFO", "call %s progress_token=%v", t.name, pyNone(progressToken(req)))
		if e := workflowsDirError(); e != nil {
			logf("INFO", "call %s failed: %s", t.name, e)
			return failResult(e), nil
		}
		c := &call{args: a, req: req, report: reporter(req), ready: gate}
		return guard(ctx, t.name, func(ctx context.Context) (any, error) { return t.body(ctx, c) }), nil
	}
}

func pyNone(v any) any {
	if v == nil {
		return "None"
	}
	return v
}

// New makes the server with the 8 tools on the direct path. The tools make
// images, and ask the image backend, through images. They set up the model
// files of a workflow through setup. They make speech through speech.
func New(images Images, setup Setup, speech Speech) *mcp.Server {
	return NewWith(images, setup, speech, Options{})
}

// NewWith is New with the parts of the stack in o.
func NewWith(images Images, setup Setup, speech Speech, o Options) *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "horus", Version: version.Version}, &mcp.ServerOptions{Instructions: serverInstructions})
	for _, t := range tools(images, setup, speech, o) {
		s.AddTool(t.definition(), t.handler(o.Ready))
	}
	return s
}

// Run serves the tools over stdio until the client closes the connection.
// o holds the parts of the stack, or is the zero value on the direct path.
// When the connection closes, Run returns after each call returned: a call
// that waits for a job cancels the job first.
func Run(ctx context.Context, images Images, setup Setup, speech Speech, o Options) error {
	if path := settings.Get("HORUS_LOG_FILE", ""); path != "" {
		if f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
			defer f.Close()
			logTo(teeWriter{os.Stderr, f})
		} else {
			logf("WARNING", "cannot open HORUS_LOG_FILE: %v", err)
		}
	}
	return NewWith(images, setup, speech, o).Run(ctx, &mcp.StdioTransport{})
}

type teeWriter struct {
	a, b interface{ Write([]byte) (int, error) }
}

func (t teeWriter) Write(p []byte) (int, error) {
	_, _ = t.b.Write(p)
	return t.a.Write(p)
}
