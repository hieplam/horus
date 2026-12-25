// Tests of the MCP server: the tool list against the golden file
// made from the first version of the server (Python), and the SDK features that the server needs.
package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hieplam/horus/internal/settings"
	"github.com/hieplam/horus/internal/version"
)

type golden struct {
	Server       string           `json:"server"`
	Version      string           `json:"version"`
	Instructions string           `json:"instructions"`
	Tools        []map[string]any `json:"tools"`
}

func readGolden(t *testing.T) golden {
	t.Helper()
	raw, err := os.ReadFile("testdata/tools.golden.json")
	if err != nil {
		t.Fatal(err)
	}
	var g golden
	if err := json.Unmarshal(raw, &g); err != nil {
		t.Fatal(err)
	}
	return g
}

// connect starts the Go server and a client over an in-memory transport.
func connect(t *testing.T, s *mcp.Server, opts *mcp.ClientOptions) *mcp.ClientSession {
	t.Helper()
	ctx := context.Background()
	st, ct := mcp.NewInMemoryTransports()
	ss, err := s.Connect(ctx, st, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ss.Close() })
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, opts).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	return cs
}

func useRepoWorkflows(t *testing.T) {
	t.Helper()
	root, _ := filepath.Abs(filepath.Join("..", "..", "workflows"))
	t.Setenv("HORUS_WORKFLOWS_DIR", root)
	settings.Reset()
	t.Cleanup(settings.Reset)
	var b bytes.Buffer
	logTo(&b)
	t.Cleanup(func() { logTo(os.Stderr) })
}

func asJSON(t *testing.T, v any) any {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var out any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// TestToolsMatchPython compares tools/list of the Go server, as a client sees
// it, with tools/list of the Python server: for each tool the name, title,
// description, annotations, input schema and output schema. It also compares
// the server name, version and instructions. The Python server had no
// generate_speech: the golden file holds that tool and the instructions as
// the Go server first gave them.
func TestToolsMatchPython(t *testing.T) {
	useRepoWorkflows(t)
	g := readGolden(t)
	addSetupConsent(t, g.Tools)
	addJobQueue(t, g.Tools)
	addDownloadURL(t, &g)
	addSpeechJobID(t, g.Tools)
	addSpeechDownloadURL(t, &g)
	addWrongWordShare(t, &g)
	addNoOutPath(t, &g)
	addWordTimes(t, g.Tools)
	addImageEdit(t, &g)
	addMusic(t, &g)
	cs := connect(t, New(&fakeImages{}, nil, nil), nil)

	init := cs.InitializeResult()
	// The version is the version of the build (TestServerInfoVersionIsTheVersionOfTheBuild),
	// not the 0.1.0 of the Python server.
	if init.ServerInfo.Name != g.Server {
		t.Errorf("server info %+v, Python %s", init.ServerInfo, g.Server)
	}
	if init.Instructions != g.Instructions {
		t.Errorf("instructions differ\n got %q\nwant %q", init.Instructions, g.Instructions)
	}

	list, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]any{}
	for _, tl := range list.Tools {
		got[tl.Name] = asJSON(t, tl)
	}
	if len(got) != len(g.Tools) || len(got) != 8 {
		t.Fatalf("Go has %d tools, the golden file %d, want 8", len(got), len(g.Tools))
	}
	for _, py := range g.Tools {
		name, _ := py["name"].(string)
		goTool, ok := got[name].(map[string]any)
		if !ok {
			t.Errorf("tool %s is missing in Go", name)
			continue
		}
		for _, key := range []string{"inputSchema", "outputSchema", "annotations", "title", "description", "name"} {
			if !reflect.DeepEqual(goTool[key], py[key]) {
				gj, _ := json.Marshal(goTool[key])
				pj, _ := json.Marshal(py[key])
				t.Errorf("%s: %s differs\n  Go %s\nPython %s", name, key, gj, pj)
			}
		}
		for key := range goTool {
			if _, ok := py[key]; !ok {
				t.Errorf("%s: Go has the key %s, Python has not", name, key)
			}
		}
	}
}

// addImageEdit puts the kind image-edit into the golden tool list (ADR 0060,
// spec docs/specs/2026-12-22-edit-image.md): the third value of kind, the
// texts of list_workflows and describe_workflow that name it, the field
// instruction of describe_workflow, and the instructions of the server. The
// tool edit_image itself is in the golden file, as the Go server first gave
// it.
func addImageEdit(t *testing.T, g *golden) {
	t.Helper()
	swap := func(what string, s *string, old, new string) {
		t.Helper()
		if !strings.Contains(*s, old) {
			t.Fatalf("%s has no %q", what, old)
		}
		*s = strings.Replace(*s, old, new, 1)
	}
	swap("the instructions", &g.Instructions, "horus makes images and speech on this machine with local AI models. You do not need to know how.", "horus makes images and speech, and edits images, on this machine with local AI models. You do not need to know how.")
	swap("the instructions", &g.Instructions, "1. Call list_workflows. Each workflow has a kind: image or speech. Pick the one whose kind, summary and good_for fit.", "1. Call list_workflows. Each workflow has a kind: image, speech or image-edit. Pick the one whose kind, summary and good_for fit.")
	swap("the instructions", &g.Instructions, "   A speech workflow: read text.rules, voices, voice_details and tags. horus sends your text as written and adds no words.\n", "   A speech workflow: read text.rules, voices, voice_details and tags. horus sends your text as written and adds no words.\n   An image-edit workflow: read instruction.rules and instruction.examples. horus sends your instruction as written and adds no words.\n")
	swap("the instructions", &g.Instructions, "Every result has ok, result and error.", "5. To edit an image, call edit_image with the image and the instruction: the whole caption of the wanted result, with the edit in it.\n   It waits until the PNG is on disk (often 2 to 5 minutes) and returns its absolute path. Open the file and check it. The model\n   draws the whole picture again, so look at each part that you asked to keep, and read each text that must stay.\nEvery result has ok, result and error.")
	const kindDesc = "What the workflow makes. image: use generate_image. speech: use generate_speech. image-edit: use edit_image."
	seen := 0
	for _, py := range g.Tools {
		var model string
		switch py["name"] {
		case "list_workflows":
			model = "WorkflowSummary"
		case "describe_workflow":
			model = "DescribeResult"
		default:
			continue
		}
		seen++
		desc := py["description"].(string)
		props := py["outputSchema"].(map[string]any)["$defs"].(map[string]any)[model].(map[string]any)["properties"].(map[string]any)
		kind := props["kind"].(map[string]any)
		kind["enum"] = []any{"image", "speech", "image-edit"}
		kind["description"] = kindDesc
		out := props["output"].(map[string]any)
		if model == "WorkflowSummary" {
			swap("list_workflows", &desc, "(image or speech), a summary", "(image, speech or image-edit), a summary")
			swap("list_workflows", &desc, "Make an image with generate_image and speech with generate_speech. ",
				"Make an image with generate_image and speech with generate_speech, and edit an image with edit_image. ")
			out["description"] = "Image workflow: format, default_width, default_height. Image-edit workflow: format, default_megapixels. Speech workflow: null."
		} else {
			swap("describe_workflow", &desc, "Its kind is image or speech.", "Its kind is image, speech or image-edit.")
			swap("describe_workflow", &desc, "Both show the license and the install state of each model file. The workflow has no style of its own. "+
				"Read subject.rules before the first generate_image with an image workflow.",
				"An image-edit workflow shows the megapixels of the result and how to write the instruction (rules and "+
					"examples with the input image and the result). Each kind shows the license and the install state of each model file. "+
					"The workflow has no style of its own. Read subject.rules before the first generate_image with an image workflow, "+
					"and instruction.rules before the first edit_image.")
			out["description"] = "Image workflow: format, default size, min_side, max_side, multiple_of. Image-edit workflow: format, default_megapixels, min_megapixels, max_megapixels. Speech workflow: null."
			props["subject"].(map[string]any)["description"] = "Image workflow: min_chars, max_chars, how_to_write, rules, examples (subject, image path, seed). Another workflow: null."
			props["instruction"] = map[string]any{"additionalProperties": true, "type": "object", "title": "Instruction",
				"description": "Image-edit workflow only: min_chars, max_chars, how_to_write, rules, and examples (instruction, image: the path of the input image, result: the path of the result, megapixels, seed)."}
		}
		py["description"] = desc
	}
	if seen != 2 {
		t.Fatalf("the golden file has %d of the 2 tools that show a kind", seen)
	}
}

// addMusic puts the kind music into the golden tool list (ADR 0066): the
// fourth value of kind, the texts of list_workflows and describe_workflow that
// name it, the fields of describe_workflow, and the instructions of the
// server. The tool generate_music itself is in the golden file, as the Go
// server first gave it.
func addMusic(t *testing.T, g *golden) {
	t.Helper()
	swap := func(s *string, old, new string) {
		t.Helper()
		if !strings.Contains(*s, old) {
			t.Fatalf("no %q in %.80q", old, *s)
		}
		*s = strings.Replace(*s, old, new, 1)
	}
	swap(&g.Instructions, "horus makes images and speech, and edits images,", "horus makes images, speech and music, and edits images,")
	swap(&g.Instructions, "a kind: image, speech or image-edit.", "a kind: image, speech, image-edit or music.")
	swap(&g.Instructions, "horus sends your instruction as written and adds no words.\n", "horus sends your instruction as written and adds no words.\n"+
		"   A music workflow: read the rules and the examples of style, theme and lyrics, and each limit. horus sends your texts as written and adds no style.\n")
	swap(&g.Instructions, "Every result has ok, result and error.", "6. For music, call generate_music with the style (the sound), the theme (the mood and the story) and the lyrics. It waits until the\n"+
		"   FLAC file is on disk (typical_seconds of the workflow) and returns its absolute path. A song that ends too early is an error: call\n"+
		"   again. You cannot listen to the file, so give the user the path, and let the user judge the song. When that path is not on your machine,\n"+
		"   download the FLAC file from download_url with the header Authorization: Bearer <your HORUS_API_TOKEN>.\nEvery result has ok, result and error.")
	seen := 0
	for _, py := range g.Tools {
		desc := py["description"].(string)
		switch py["name"] {
		case "install_workflow":
			swap(&desc, "so that generate_image or generate_speech can use it.", "so that the tool of its kind can use it.")
			py["description"] = desc
		case "uninstall_workflow":
			swap(&desc, "of one workflow (image or speech) to free", "of one workflow to free")
			py["description"] = desc
		}
		model := map[any]string{"list_workflows": "WorkflowSummary", "describe_workflow": "DescribeResult"}[py["name"]]
		if model == "" {
			continue
		}
		seen++
		props := py["outputSchema"].(map[string]any)["$defs"].(map[string]any)[model].(map[string]any)["properties"].(map[string]any)
		kind, out := props["kind"].(map[string]any), props["output"].(map[string]any)
		kind["enum"] = []any{"image", "speech", "image-edit", "music"}
		kind["description"] = kind["description"].(string) + " music: use generate_music."
		outDesc := out["description"].(string)
		if model == "WorkflowSummary" {
			swap(&desc, "(image, speech or image-edit), a summary", "(image, speech, image-edit or music), a summary")
			swap(&desc, "speech with generate_speech, and edit an image with edit_image. ", "speech with generate_speech, edit an image with edit_image, and make music with generate_music. ")
			swap(&outDesc, "Speech workflow: null.", "Music workflow: format, default_seconds, max_seconds. Speech workflow: null.")
		} else {
			swap(&desc, "Its kind is image, speech or image-edit.", "Its kind is image, speech, image-edit or music.")
			swap(&desc, "Each kind shows the license", "A music workflow shows how to write the style, the theme and the lyrics (rules and examples), the languages, "+
				"the keys, the tempo and the seconds that it takes, and whole calls with their audio. Each kind shows the license")
			swap(&desc, "and instruction.rules before the first edit_image.", "instruction.rules before the first edit_image, and style.rules, theme.rules and lyrics.rules before the first generate_music.")
			swap(&outDesc, "Speech workflow: null.", "Music workflow: format, min_seconds, max_seconds, default_seconds. Speech workflow: null.")
			for _, x := range []field{
				f("style", tDict).d("Music workflow only: min_chars, max_chars, how_to_write, rules and examples of the argument style."),
				f("theme", tDict).d("Music workflow only: max_chars, how_to_write, rules and examples of the argument theme."),
				f("lyrics", tDict).d("Music workflow only: max_chars, how_to_write, rules and examples of the argument lyrics."),
				f("languages", tList(tString)).d("Music workflow only: the values of the argument language. Empty: the workflow takes no language."),
				f("default_language", tString).null().d("Music workflow only: the language of a call that gives none."),
				f("language_note", tString).null().d("Music workflow only: what is known of the languages of the model."),
				f("bpm", tDict).d("Music workflow only: min, max and default of the argument bpm. A default of null: the model chooses the tempo."),
				f("keys", tList(tString)).d("Music workflow only: the values of the argument key."),
				f("default_key", tString).null().d("Music workflow only: the key of a call that gives none. Null: the model chooses the key."),
				f("examples", tList(tDict)).d("Music workflow only: whole calls. Each one has the arguments, and audio: the path of the audio file that it gave."),
			} {
				props[x.name] = asJSON(t, x.schema())
			}
		}
		py["description"], out["description"] = desc, outDesc
	}
	if seen != 2 {
		t.Fatalf("the golden file has %d of the 2 tools that show a kind", seen)
	}
}

// setupDescription is the text that the description of install_workflow
// has after the text of Python.
const setupDescription = " On a machine that needs a setup step first, the first call without accept_setup=true returns the error " +
	"SETUP_CONFIRMATION_REQUIRED with each setup step in details.steps: for an image workflow a system package and ComfyUI, " +
	"for a speech workflow Python 3.12, FFmpeg and the speech venv. " +
	"Ask the user, then call again with accept_setup=true. The setup consent comes before the license consent."

// addSetupConsent puts three changes into the golden tool list. Phase 4:
// install_workflow has the argument accept_setup and a description that
// names it (spec docs/specs/2026-11-15-release-install.md, "Setup through
// MCP"). The speech epic: install_workflow also installs a speech workflow,
// so its title and its first sentence name no kind, and uninstall_workflow
// also uninstalls one, so its title names no kind and its first sentence
// names both (spec docs/specs/2026-11-20-text-to-speech.md, "Install and
// uninstall"). The golden file itself does not change.
func addSetupConsent(t *testing.T, tools []map[string]any) {
	t.Helper()
	uninstall := false
	for _, py := range tools {
		if py["name"] == "uninstall_workflow" {
			py["title"] = "Uninstall a workflow"
			py["description"] = strings.Replace(py["description"].(string), "of one image workflow to free disk space.",
				"of one workflow (image or speech) to free disk space.", 1)
			uninstall = true
		}
	}
	if !uninstall {
		t.Fatal("the golden file has no uninstall_workflow")
	}
	for _, py := range tools {
		if py["name"] != "install_workflow" {
			continue
		}
		py["title"] = "Install a workflow"
		desc := strings.Replace(py["description"].(string), "of one image workflow, so that generate_image can use it.",
			"of one workflow, so that generate_image or generate_speech can use it.", 1)
		py["description"] = desc + setupDescription
		props := py["inputSchema"].(map[string]any)["properties"].(map[string]any)
		props["accept_setup"] = map[string]any{
			"default":     false,
			"description": "True only after the user accepted the setup steps shown in details.steps of SETUP_CONFIRMATION_REQUIRED.",
			"title":       "Accept Setup",
			"type":        "boolean",
		}
		return
	}
	t.Fatal("the golden file has no install_workflow")
}

// addJobQueue puts the fields of the job queue into the golden tool list
// (spec docs/specs/2026-11-19-job-queue.md, "MCP contract"): the argument
// idempotency_key and the result fields backend_job_id and queue_seconds of
// generate_image, and the result fields ready and queue of list_workflows,
// with their models. The golden file itself does not change.
func addJobQueue(t *testing.T, tools []map[string]any) {
	t.Helper()
	nullable := func(base map[string]any, title, desc string) map[string]any {
		return map[string]any{"anyOf": []any{base, map[string]any{"type": "null"}}, "title": title, "description": desc}
	}
	ref := func(name string) map[string]any { return map[string]any{"$ref": "#/$defs/" + name} }
	str := func(title, desc string) map[string]any {
		m := map[string]any{"type": "string", "title": title}
		if desc != "" {
			m["description"] = desc
		}
		return m
	}
	typed := func(typ, title, desc string) map[string]any {
		m := map[string]any{"type": typ, "title": title}
		if desc != "" {
			m["description"] = desc
		}
		return m
	}
	found := 0
	for _, py := range tools {
		switch py["name"] {
		case "generate_image":
			found++
			in := py["inputSchema"].(map[string]any)["properties"].(map[string]any)
			key := nullable(map[string]any{"type": "string"}, "Idempotency Key", "Optional key of this request, for a later call again "+
				"with the same request. horus keeps it with the job in the stack, and makes a new image for each call. At most 200 characters.")
			key["default"] = nil
			in["idempotency_key"] = key
			res := py["outputSchema"].(map[string]any)["$defs"].(map[string]any)["ImageResult"].(map[string]any)
			props := res["properties"].(map[string]any)
			props["job_id"] = str("Job Id", "The id of the job: the horus job id in the stack, else the id of the job in the backend.")
			props["backend_job_id"] = str("Backend Job Id", "The id of the job in the backend (ComfyUI).")
			props["queue_seconds"] = nullable(map[string]any{"type": "number"}, "Queue Seconds",
				"Time the job waited in the horus queue before its run. Null: no horus queue.")
			res["required"] = append(res["required"].([]any), "backend_job_id", "queue_seconds")
		case "list_workflows":
			found++
			defs := py["outputSchema"].(map[string]any)["$defs"].(map[string]any)
			list := defs["ListResult"].(map[string]any)
			props := list["properties"].(map[string]any)
			props["ready"] = nullable(ref("Readiness"), "Ready",
				"In the Docker stack: the 4 dependencies of horus and their state. Null: horus runs on this machine without the stack.")
			props["queue"] = nullable(ref("QueueState"), "Queue",
				"In the Docker stack: the jobs that wait, the jobs that run, and the slots of the worker. Null: no horus queue.")
			list["required"] = append(list["required"].([]any), "ready", "queue")
			defs["Readiness"] = map[string]any{"title": "Readiness", "type": "object",
				"required": []any{"ready", "up", "checks", "down"},
				"properties": map[string]any{
					"ready":  typed("boolean", "Ready", "True only when the 4 dependencies are up."),
					"up":     typed("integer", "Up", "The count of the dependencies that are up."),
					"checks": map[string]any{"items": ref("CheckResult"), "title": "Checks", "type": "array"},
					"down": map[string]any{"items": map[string]any{"type": "string"}, "title": "Down", "type": "array",
						"description": "The dependencies that are down."},
				}}
			defs["CheckResult"] = map[string]any{"title": "CheckResult", "type": "object",
				"required": []any{"dependency", "up", "detail"},
				"properties": map[string]any{
					"dependency": map[string]any{"enum": []any{"horus-db", "comfyui", "horus-worker", "horus-api"}, "title": "Dependency", "type": "string"},
					"up":         typed("boolean", "Up", ""),
					"detail":     str("Detail", ""),
				}}
			defs["QueueState"] = map[string]any{"title": "QueueState", "type": "object",
				"required": []any{"waiting", "running", "slots"},
				"properties": map[string]any{
					"waiting": typed("integer", "Waiting", "Jobs in the horus queue that wait for a slot."),
					"running": typed("integer", "Running", "Jobs that run now."),
					"slots":   typed("integer", "Slots", "The jobs that the worker runs at the same time (HORUS_WORKER_CONCURRENCY)."),
				}}
		}
	}
	if found != 2 {
		t.Fatalf("the golden file has %d of generate_image and list_workflows", found)
	}
}

func callTool(t *testing.T, cs *mcp.ClientSession, name string, args any) *mcp.CallToolResult {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func envelopeOf(t *testing.T, res *mcp.CallToolResult) map[string]any {
	t.Helper()
	sc, ok := asJSON(t, res.StructuredContent).(map[string]any)
	if !ok {
		t.Fatalf("no structuredContent: %+v", res)
	}
	var text map[string]any
	if err := json.Unmarshal([]byte(res.Content[0].(*mcp.TextContent).Text), &text); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(sc, text) {
		t.Fatalf("structuredContent and text differ:\n%v\n%v", sc, text)
	}
	return sc
}

// TestErrorEnvelope checks structuredContent with isError (an SDK feature),
// the text form with an indent of 1, and the key order of the envelope.
func TestErrorEnvelope(t *testing.T) {
	useRepoWorkflows(t)
	cs := connect(t, New(&fakeImages{}, nil, nil), nil)
	res := callTool(t, cs, "describe_workflow", map[string]any{"workflow": "nope"})
	if !res.IsError {
		t.Fatal("isError is not set")
	}
	env := envelopeOf(t, res)
	e, _ := env["error"].(map[string]any)
	if env["ok"] != false || env["result"] != nil || e["code"] != "WORKFLOW_NOT_FOUND" {
		t.Fatalf("envelope %v", env)
	}
	if known, _ := e["details"].(map[string]any)["known"].([]any); len(known) != 5 || known[0] != "image-edit" || known[1] != "it-illustration" || known[2] != "music-clear-voice" || known[3] != "music-fast" || known[4] != "vi-speech" {
		t.Fatalf("known = %v", e["details"])
	}
	text := res.Content[0].(*mcp.TextContent).Text
	if !strings.HasPrefix(text, "{\n \"ok\": false,\n \"result\": null,\n \"error\": {\n  \"code\": \"WORKFLOW_NOT_FOUND\",\n  \"message\": \"no workflow named 'nope'\",\n  \"retryable\": false,\n  \"action_by\": \"caller\",") {
		t.Fatalf("text form differs from json.dumps(indent=1):\n%s", text)
	}

	res = callTool(t, cs, "uninstall_workflow", map[string]any{"workflow": "bad name!"})
	e, _ = envelopeOf(t, res)["error"].(map[string]any)
	if e["code"] != "INVALID_ARGUMENT" || e["details"].(map[string]any)["field"] != "workflow" {
		t.Fatalf("bad name: %v", e)
	}
}

// TestArgumentErrors checks the answer to arguments that fail the check
// (ADR 0067): the envelope with INVALID_ARGUMENT, the field and the problem.
func TestArgumentErrors(t *testing.T) {
	useRepoWorkflows(t)
	cs := connect(t, New(&fakeImages{}, nil, nil), nil)
	for _, c := range []struct {
		args    map[string]any
		field   string
		message string
	}{
		{map[string]any{}, "workflow", "workflow is required"},
		{map[string]any{"workflow": 5}, "workflow", "workflow must be a string, not 5"},
		{map[string]any{"workflow": "it-illustration", "extra": 1}, "extra", "extra is not an argument of this tool"},
	} {
		res := callTool(t, cs, "describe_workflow", c.args)
		env := envelopeOf(t, res)
		e, _ := env["error"].(map[string]any)
		details, _ := e["details"].(map[string]any)
		if !res.IsError || env["ok"] != false || e["code"] != "INVALID_ARGUMENT" || e["action_by"] != "caller" || e["message"] != c.message || details["field"] != c.field {
			t.Errorf("%v:\n got  %v\n want INVALID_ARGUMENT, the field %s and the message %q", c.args, env, c.field, c.message)
		}
	}
	fields := generateImage(nil, nil).args
	a, e := parseArgs(json.RawMessage(`{"workflow":"w","subject":"s","seed":7.0,"width":null}`), fields)
	if e != nil || *a.intPtr("seed") != 7 || a.intPtr("width") != nil {
		t.Fatalf("args %v, error %v", a, e)
	}
	if _, e := parseArgs(json.RawMessage(`{"workflow":"w","subject":"s","seed":7.5}`), fields); e == nil || e.Details["field"] != "seed" {
		t.Fatalf("a seed of 7.5: %v", e)
	}
	// The last key that passes and the first that fails (ADR 0067: 200 characters).
	for n, refused := range map[int]bool{maxKeyChars: false, maxKeyChars + 1: true} {
		raw, _ := json.Marshal(map[string]any{"workflow": "w", "subject": "s", "idempotency_key": strings.Repeat("ạ", n)})
		if _, e := parseArgs(raw, fields); (e != nil) != refused {
			t.Errorf("a key of %d characters: refused %v, want %v (%v)", n, e != nil, refused, e)
		}
	}
	if _, e := parseArgs(json.RawMessage(`[1]`), fields); e == nil || e.Details["field"] != "arguments" {
		t.Errorf("arguments that are a list: %v", e)
	}
}

// TestSDKProgressNotifications checks the SDK feature that G2 and G5 need: a
// tool sends progress notifications when the caller sends a progressToken,
// and sends none without a token.
func TestSDKProgressNotifications(t *testing.T) {
	useRepoWorkflows(t)
	got := make(chan string, 16)
	s := mcp.NewServer(&mcp.Implementation{Name: "horus", Version: version.Version}, nil)
	s.AddTool(&mcp.Tool{Name: "slow", InputSchema: json.RawMessage(`{"type":"object"}`)},
		func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			report := reporter(req)
			report(ctx, 1, 2, "half")
			report(ctx, 2, 2, "done")
			return okResult(map[string]any{}), nil
		})
	cs := connect(t, s, &mcp.ClientOptions{ProgressNotificationHandler: func(_ context.Context, r *mcp.ProgressNotificationClientRequest) {
		got <- r.Params.Message
	}})
	// The client can run its notification handler after CallTool returns, and
	// it runs its handlers in the order of arrival. So the test calls the tool
	// with a token, then without one, then with a token again. The messages
	// of the first and third call must arrive, and none between them.
	withToken := func() {
		params := &mcp.CallToolParams{Name: "slow", Arguments: map[string]any{}}
		params.SetProgressToken("tok-1")
		if _, err := cs.CallTool(context.Background(), params); err != nil {
			t.Fatal(err)
		}
	}
	withToken()
	if _, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "slow", Arguments: map[string]any{}}); err != nil {
		t.Fatal(err)
	}
	withToken()
	var seen []string
	for len(seen) < 4 {
		select {
		case m := <-got:
			seen = append(seen, m)
		case <-time.After(10 * time.Second):
			t.Fatalf("progress messages %v after 10 seconds, want 4", seen)
		}
	}
	if strings.Join(seen, ",") != "half,done,half,done" || len(got) != 0 {
		t.Fatalf("progress messages %v (and %d more), want [half done half done]: the call without a token sends none", seen, len(got))
	}
}

func TestTitle(t *testing.T) {
	for in, want := range map[string]string{"ok": "Ok", "out_path": "Out Path", "job_id": "Job Id", "backend_seconds": "Backend Seconds"} {
		if got := title(in); got != want {
			t.Errorf("title(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestServerInfoVersionIsTheVersionOfTheBuild checks that the server gives
// the one version variable of the program in its serverInfo, also after a
// release build changes that variable.
func TestServerInfoVersionIsTheVersionOfTheBuild(t *testing.T) {
	useRepoWorkflows(t)
	old := version.Version
	t.Cleanup(func() { version.Version = old })
	for _, want := range []string{old, "1.2.3"} {
		version.Version = want
		cs := connect(t, New(&fakeImages{}, nil, nil), nil)
		if got := cs.InitializeResult().ServerInfo.Version; got != want {
			t.Errorf("serverInfo version %q, want %q", got, want)
		}
	}
}

// addDownloadURL adds download_url to the result of generate_image, as the
// download route of horus api added it (ADR 0046): the field, the
// description of path, the description of the tool and step 3 of the
// instructions. Each one tells an agent to download the PNG from
// download_url when path is not on its machine.
// addNoOutPath changes the golden tool list to the caller contract (ADR 0054):
// generate_image and generate_speech take no out_path and no overwrite, and
// their descriptions and results say that horus saves the file and gives
// download_url in the stack.
func addNoOutPath(t *testing.T, g *golden) {
	t.Helper()
	const imageDesc = "Make one image with the given workflow. horus saves it as a PNG and gives no path to choose. The call waits until the image is done (often 3 to 8 minutes; the first call after a cold start takes longer) and reports progress. The subject is the whole prompt: what the picture shows and how it looks (style, palette, light, composition). horus sends it to the model exactly as written and adds nothing. The result has the absolute path of the PNG on the machine of horus, and download_url. When path is not on your machine, download the PNG from download_url with the header Authorization: Bearer <your HORUS_API_TOKEN>. The same subject and seed give the same image."
	const speechDesc = "Speak one text with the given speech workflow. horus saves the audio file and gives no path to choose. The call waits until the file is done (a few seconds for a sentence; the first call of a session also loads the models, 5 to 20 s) and reports progress. The text is the whole input: horus sends it as written and adds no words. The result has the absolute path of the audio file on the machine of horus, its transcript: the words that horus read back from the file, wrong_word_share: the share of the words of your text that the transcript does not have, and download_url. Check wrong_word_share against text.rules of describe_workflow. horus gives no verdict. When path is not on your machine, download the audio file from download_url with the header Authorization: Bearer <your HORUS_API_TOKEN>."
	seen := 0
	for _, py := range g.Tools {
		switch py["name"] {
		case "generate_image", "generate_speech":
			seen++
		default:
			continue
		}
		in := py["inputSchema"].(map[string]any)["properties"].(map[string]any)
		delete(in, "out_path")
		delete(in, "overwrite")
		if py["name"] == "generate_image" {
			py["description"] = imageDesc
			res := py["outputSchema"].(map[string]any)["$defs"].(map[string]any)["ImageResult"].(map[string]any)["properties"].(map[string]any)
			res["download_url"].(map[string]any)["description"] = "The URL of the PNG in the stack. Send GET with the header Authorization: Bearer <your HORUS_API_TOKEN>, " +
				"and write the answer to a file. Null: the direct path (no stack), so path is on your machine."
		} else {
			py["description"] = speechDesc
			res := py["outputSchema"].(map[string]any)["$defs"].(map[string]any)["SpeechResult"].(map[string]any)["properties"].(map[string]any)
			res["download_url"].(map[string]any)["description"] = "The URL of the audio file in the stack. Send GET with the header Authorization: Bearer <your HORUS_API_TOKEN>, " +
				"and write the answer to a file. Null: the direct path (no stack), so path is on your machine."
		}
	}
	if seen != 2 {
		t.Fatalf("the golden file has %d of the 2 tools of the files", seen)
	}
}

func addDownloadURL(t *testing.T, g *golden) {
	t.Helper()
	step3 := "   and returns its absolute path. Open the file and check it against what you asked.\n"
	if !strings.Contains(g.Instructions, step3) {
		t.Fatal("the instructions of the golden file have no step 3 of generate_image")
	}
	g.Instructions = strings.Replace(g.Instructions, step3, "   and returns its absolute path. Open the file and check it against what you asked. When that path is not on your\n"+
		"   machine, download the PNG from download_url with the header Authorization: Bearer <your HORUS_API_TOKEN>, then open it.\n", 1)
	for _, py := range g.Tools {
		if py["name"] != "generate_image" {
			continue
		}
		py["description"] = strings.Replace(py["description"].(string), "open it and check it. ", "open it and check it. "+
			"When that path is not on your machine, download the PNG from download_url with the header "+
			"Authorization: Bearer <your HORUS_API_TOKEN>. ", 1)
		res := py["outputSchema"].(map[string]any)["$defs"].(map[string]any)["ImageResult"].(map[string]any)
		props := res["properties"].(map[string]any)
		props["path"].(map[string]any)["description"] = "Absolute path of the PNG on the machine of horus. When it is not on your machine, download the PNG from download_url."
		props["download_url"] = map[string]any{"anyOf": []any{map[string]any{"type": "string"}, map[string]any{"type": "null"}}, "title": "Download Url",
			"description": "Over HTTP: the URL of the PNG. Send GET with the header Authorization: Bearer <your HORUS_API_TOKEN>, " +
				"and write the answer to a file. Null: the call did not come over HTTP, so path is on your machine."}
		res["required"] = append(res["required"].([]any), "download_url")
		return
	}
	t.Fatal("the golden file has no generate_image")
}

// addSpeechJobID puts the result field job_id of generate_speech into the
// golden tool list (spec docs/specs/2026-12-04-speech-in-the-stack.md, "The
// speech job"): the horus job id in the stack, null on the direct path. The
// golden file itself does not change.
func addSpeechJobID(t *testing.T, tools []map[string]any) {
	t.Helper()
	for _, py := range tools {
		if py["name"] != "generate_speech" {
			continue
		}
		res := py["outputSchema"].(map[string]any)["$defs"].(map[string]any)["SpeechResult"].(map[string]any)
		res["properties"].(map[string]any)["job_id"] = map[string]any{"anyOf": []any{map[string]any{"type": "string"}, map[string]any{"type": "null"}},
			"title": "Job Id", "description": "The horus job id of the speech job in the stack. Null: no horus queue."}
		res["required"] = append(res["required"].([]any), "job_id")
		return
	}
	t.Fatal("the golden file has no generate_speech")
}

// addSpeechDownloadURL adds download_url to the result of generate_speech
// (ADR 0049): the field, the description of path, the description of the
// tool and step 4 of the instructions. Each one tells an agent to download
// the audio file from download_url when path is not on its machine.
func addSpeechDownloadURL(t *testing.T, g *golden) {
	t.Helper()
	step4 := "   You cannot listen to the file, so compare the transcript with your text.\n"
	if !strings.Contains(g.Instructions, step4) {
		t.Fatal("the instructions of the golden file have no step 4 of generate_speech")
	}
	g.Instructions = strings.Replace(g.Instructions, step4, "   You cannot listen to the file, so compare the transcript with your text. When that path is not on your machine,\n"+
		"   download the audio file from download_url with the header Authorization: Bearer <your HORUS_API_TOKEN>.\n", 1)
	for _, py := range g.Tools {
		if py["name"] != "generate_speech" {
			continue
		}
		py["description"] = py["description"].(string) + " When that path is not on your machine, download the audio file from download_url " +
			"with the header Authorization: Bearer <your HORUS_API_TOKEN>."
		res := py["outputSchema"].(map[string]any)["$defs"].(map[string]any)["SpeechResult"].(map[string]any)
		props := res["properties"].(map[string]any)
		props["path"].(map[string]any)["description"] = "Absolute path of the audio file on the machine of horus. When it is not on your machine, download the audio file from download_url."
		props["download_url"] = map[string]any{"anyOf": []any{map[string]any{"type": "string"}, map[string]any{"type": "null"}}, "title": "Download Url",
			"description": "Over HTTP: the URL of the audio file. Send GET with the header Authorization: Bearer <your HORUS_API_TOKEN>, " +
				"and write the answer to a file. Null: the call did not come over HTTP, so path is on your machine."}
		res["required"] = append(res["required"].([]any), "download_url")
		return
	}
	t.Fatal("the golden file has no generate_speech")
}

// addWordTimes adds the times of each word of the text (ADR 0055): the field
// words of the result of generate_speech with its model SpokenWord and the
// sentence of the description, and word_times of describe_workflow.
func addWordTimes(t *testing.T, tools []map[string]any) {
	t.Helper()
	done := 0
	for _, py := range tools {
		switch py["name"] {
		case "generate_speech":
			old := "that the transcript does not have, and download_url."
			desc := py["description"].(string)
			if !strings.Contains(desc, old) {
				t.Fatal("the description of generate_speech has no sentence about download_url")
			}
			py["description"] = strings.Replace(desc, old, "that the transcript does not have, "+
				"words: the start and the end of each word of your text in the audio file, and download_url.", 1)
			defs := py["outputSchema"].(map[string]any)["$defs"].(map[string]any)
			res := defs["SpeechResult"].(map[string]any)
			res["properties"].(map[string]any)["words"] = map[string]any{"type": "array", "title": "Words",
				"items": map[string]any{"$ref": "#/$defs/SpokenWord"},
				"description": "The time of each word of your text in the audio file: one entry for each word that " +
					"wrong_word_share counts, in the order of your text. A [tag] has no entry. The times never go back, and the last end " +
					"is at most audio_seconds. word_times of describe_workflow gives the measured error."}
			var required []any
			for _, name := range res["required"].([]any) {
				required = append(required, name)
				if name == "wrong_word_share" {
					required = append(required, "words")
				}
			}
			res["required"] = required
			prop := func(typ, title, desc string) map[string]any {
				return map[string]any{"type": typ, "title": title, "description": desc}
			}
			defs["SpokenWord"] = map[string]any{"type": "object", "title": "SpokenWord",
				"required": []any{"word", "start", "end", "aligned"},
				"properties": map[string]any{
					"word":  prop("string", "Word", "The word as your text writes it."),
					"start": prop("number", "Start", "Seconds from the start of the audio file to the start of the word."),
					"end":   prop("number", "End", "Seconds from the start of the audio file to the end of the word."),
					"aligned": prop("boolean", "Aligned", "True: the transcript has this word at this place, and the times are those of the speech recognition model. "+
						"False: the transcript has another word or no word there, and horus calculated the times from the words around it."),
				}}
			done++
		case "describe_workflow":
			res := py["outputSchema"].(map[string]any)["$defs"].(map[string]any)["DescribeResult"].(map[string]any)
			res["properties"].(map[string]any)["word_times"] = map[string]any{"default": nil, "title": "Word Times",
				"anyOf": []any{map[string]any{"type": "object", "additionalProperties": true}, map[string]any{"type": "null"}},
				"description": "Speech workflow only: how exact the field words of generate_speech is: the measured error " +
					"of the start and the end of a word, and how to use the field. Null: the workflow measured none."}
			done++
		}
	}
	if done != 2 {
		t.Fatal("the golden file has no generate_speech or no describe_workflow")
	}
}

// addWrongWordShare adds wrong_word_share to the result of generate_speech
// (ADR 0050): the field, the description of the tool and step 4 of the
// instructions. Each one tells an agent to check the share that horus
// counted, and that horus gives no verdict.
func addWrongWordShare(t *testing.T, g *golden) {
	t.Helper()
	step4 := "so compare the transcript with your text. When that path"
	if !strings.Contains(g.Instructions, step4) {
		t.Fatal("the instructions have no step 4 of generate_speech")
	}
	g.Instructions = strings.Replace(g.Instructions, step4, "so check wrong_word_share of the result against text.rules. When that path", 1)
	for _, py := range g.Tools {
		if py["name"] != "generate_speech" {
			continue
		}
		old := "Compare the transcript with your text. horus does not compare them."
		desc := py["description"].(string)
		if !strings.Contains(desc, old) {
			t.Fatal("the description of generate_speech in the golden file has no sentence about the comparison")
		}
		py["description"] = strings.Replace(strings.Replace(desc, "its transcript: the words that horus read back from the file. "+old,
			"its transcript: the words that horus read back from the file, and wrong_word_share: the share of the words of your text "+
				"that the transcript does not have. Check wrong_word_share against text.rules of describe_workflow. horus gives no verdict.", 1), old, "", 1)
		res := py["outputSchema"].(map[string]any)["$defs"].(map[string]any)["SpeechResult"].(map[string]any)
		res["properties"].(map[string]any)["wrong_word_share"] = map[string]any{"type": "number", "title": "Wrong Word Share",
			"description": "The words of your text that are not in the transcript, divided by the words of your text. " +
				"0: the transcript has each word. 1: it has none. text.rules of describe_workflow gives the share that a right file can have."}
		// The field comes after transcript, as in the result.
		var required []any
		for _, name := range res["required"].([]any) {
			required = append(required, name)
			if name == "transcript" {
				required = append(required, "wrong_word_share")
			}
		}
		res["required"] = required
		return
	}
	t.Fatal("the golden file has no generate_speech")
}
