// Tests of the workflow catalog.
package catalog

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hieplam/horus/internal/herr"
	"github.com/hieplam/horus/internal/settings"
)

func useWorkflows(t *testing.T, dir string) {
	t.Helper()
	t.Setenv("HORUS_WORKFLOWS_DIR", dir)
	settings.Reset()
	t.Cleanup(settings.Reset)
}

// compactText writes Go JSON in the form of the golden file: the workflow
// folder is <dir> and every path uses "/".
func compactText(t *testing.T, v any, dir string) string {
	t.Helper()
	raw, err := marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	esc, _ := json.Marshal(dir)
	s := strings.ReplaceAll(string(raw), string(esc[1:len(esc)-1]), "<dir>")
	return strings.ReplaceAll(s, `\\`, "/")
}

func compact(t *testing.T, s string) string {
	t.Helper()
	var b bytes.Buffer
	if err := json.Compact(&b, []byte(s)); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// TestShippedWorkflowMatchesPython compares SummaryOf and DetailOf of
// workflows/it-illustration with catalog.summary and catalog.detail of the
// Python code, as text, so that the key order is checked too.
func TestShippedWorkflowMatchesPython(t *testing.T) {
	root, _ := filepath.Abs(filepath.Join("..", "..", "workflows"))
	useWorkflows(t, root)
	raw, err := os.ReadFile("testdata/it-illustration.golden.json")
	if err != nil {
		t.Fatal(err)
	}
	var golden struct{ Summary, Detail string }
	if err := json.Unmarshal(raw, &golden); err != nil {
		t.Fatal(err)
	}
	w, err := Get("it-illustration")
	if err != nil {
		t.Fatal(err)
	}
	sum, err := SummaryOf(w)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := compactText(t, sum, w.Dir), compact(t, golden.Summary); got != want {
		t.Errorf("summary differs from Python\n got %s\nwant %s", got, want)
	}
	det, err := DetailOf(w)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := compactText(t, det, w.Dir), compact(t, golden.Detail); got != want {
		t.Errorf("detail differs from Python\n got %s\nwant %s", got, want)
	}
	if strings.Contains(compactText(t, det, w.Dir), "workflow.json") {
		t.Error("detail shows the graph file")
	}
}

func writeManifest(t *testing.T, root, name string, edit func(m map[string]any)) {
	t.Helper()
	src, err := os.ReadFile(filepath.Join("..", "..", "workflows", "it-illustration", "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(src, &m); err != nil {
		t.Fatal(err)
	}
	m["name"] = name
	if edit != nil {
		edit(m)
	}
	dir := filepath.Join(root, name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	out, _ := json.Marshal(m)
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), out, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestManifestChecks(t *testing.T) {
	cases := []struct {
		name string
		edit func(m map[string]any)
		want string
	}{
		{"theme", func(m map[string]any) { m["theme"] = "navy" }, "has theme: a workflow must not add a style; the caller owns it"},
		{"caption", func(m map[string]any) { m["caption"] = map[string]any{} }, "has caption: a workflow must not add a style"},
		{"lacks", func(m map[string]any) { delete(m, "summary"); delete(m, "graph") }, "lacks: summary, graph"},
		{"wrongname", func(m map[string]any) { m["name"] = "other" }, "has name 'other'"},
		{"inputs", func(m map[string]any) {
			g := m["graph"].(map[string]any)
			in := g["inputs"].(map[string]any)
			delete(in, "seed")
			delete(in, "filename_prefix")
		}, "graph.inputs lacks seed, filename_prefix"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			useWorkflows(t, root)
			writeManifest(t, root, "w-"+c.name, c.edit)
			_, err := All()
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("error %v, want %q", err, c.want)
			}
		})
	}
}

func TestFoldersThatAreNotOffered(t *testing.T) {
	root := t.TempDir()
	useWorkflows(t, root)
	writeManifest(t, root, "b-good", nil)
	writeManifest(t, root, "a-good", nil)
	writeManifest(t, root, "_template", nil)
	if err := os.MkdirAll(filepath.Join(root, "no-manifest"), 0o755); err != nil {
		t.Fatal(err)
	}
	all, err := All()
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, w := range all {
		names = append(names, w.Name)
	}
	if strings.Join(names, ",") != "a-good,b-good" {
		t.Fatalf("offered %v", names)
	}
}

func TestGetErrors(t *testing.T) {
	root := t.TempDir()
	useWorkflows(t, root)
	writeManifest(t, root, "zeta", nil)
	writeManifest(t, root, "alpha", nil)

	var he *herr.Error
	_, err := Get("bad name!")
	if !errors.As(err, &he) || he.Code != "INVALID_ARGUMENT" || he.Details["field"] != "workflow" || he.Message != "invalid workflow name 'bad name!'" {
		t.Fatalf("bad name: %v", err)
	}
	_, err = Get("nope")
	if !errors.As(err, &he) || he.Code != "WORKFLOW_NOT_FOUND" || he.Message != "no workflow named 'nope'" {
		t.Fatalf("unknown: %v", err)
	}
	if known, _ := he.Details["known"].([]string); strings.Join(known, ",") != "alpha,zeta" {
		t.Fatalf("known = %v", he.Details["known"])
	}
	if w, err := Get("alpha"); err != nil || w.Name != "alpha" {
		t.Fatalf("Get(alpha) = %v, %v", w, err)
	}
}

func TestLicenseWithoutModelsFile(t *testing.T) {
	root := t.TempDir()
	useWorkflows(t, root)
	writeManifest(t, root, "solo", nil)
	w, err := Get("solo")
	if err != nil {
		t.Fatal(err)
	}
	lic, err := w.License()
	if err != nil || lic.Name != "not stated" || lic.URL != nil || lic.DownloadBytes != 0 {
		t.Fatalf("license = %+v, %v", lic, err)
	}
}

func TestPyRepr(t *testing.T) {
	for in, want := range map[string]string{"nope": "'nope'", "it's": `"it's"`, `a'b"c`: `'a\'b"c'`, "x\n": `'x\n'`} {
		if got := pyRepr(in); got != want {
			t.Errorf("pyRepr(%q) = %s, want %s", in, got, want)
		}
	}
}

// useStandInSpeech copies the stand-in speech manifest of testdata into root.
func useStandInSpeech(t *testing.T, root string, edit func(m map[string]any)) {
	t.Helper()
	src, err := os.ReadFile(filepath.Join("testdata", "stand-in-speech", "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(src, &m); err != nil {
		t.Fatal(err)
	}
	if edit != nil {
		edit(m)
	}
	dir := filepath.Join(root, "stand-in-speech")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	out, _ := json.Marshal(m)
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), out, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestKindOfAManifest(t *testing.T) {
	root := t.TempDir()
	useWorkflows(t, root)
	writeManifest(t, root, "plain", nil) // no "kind": the kind image
	writeManifest(t, root, "marked", func(m map[string]any) { m["kind"] = "image" })
	useStandInSpeech(t, root, nil)
	for name, want := range map[string]string{"plain": KindImage, "marked": KindImage, "stand-in-speech": KindSpeech} {
		w, err := Get(name)
		if err != nil {
			t.Fatal(err)
		}
		if w.Kind() != want {
			t.Errorf("%s: kind %q, want %q", name, w.Kind(), want)
		}
		sum, err := SummaryOf(w)
		if err != nil || sum.Kind != want {
			t.Errorf("%s: summary kind %q, %v, want %q", name, sum.Kind, err, want)
		}
	}
}

func TestKindSpeechDetailHasTheSpeechFieldsAndNoGraph(t *testing.T) {
	root := t.TempDir()
	useWorkflows(t, root)
	useStandInSpeech(t, root, nil)
	w, err := Get("stand-in-speech")
	if err != nil {
		t.Fatal(err)
	}
	det, err := DetailOf(w)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(compactText(t, det, w.Dir)), &got); err != nil {
		t.Fatal(err)
	}
	if got["kind"] != "speech" || got["default_voice"] != "alpha" {
		t.Errorf("detail %v", got)
	}
	if v, _ := got["voices"].([]any); len(v) != 2 {
		t.Errorf("voices %v", got["voices"])
	}
	details, _ := got["voice_details"].([]any)
	if len(details) != 2 {
		t.Fatalf("voice_details %v", got["voice_details"])
	}
	if first, _ := details[0].(map[string]any); first["name"] != "alpha" || first["gender"] != "male" || first["median_pitch_hz"] != float64(110) {
		t.Errorf("voice_details %v", got["voice_details"])
	}
	if tags, _ := got["tags"].([]any); len(tags) != 2 {
		t.Errorf("tags %v", got["tags"])
	}
	if f, _ := got["formats"].([]any); len(f) != 2 {
		t.Errorf("formats %v", got["formats"])
	}
	if txt, _ := got["text"].(map[string]any); txt["max_chars"] != float64(500) {
		t.Errorf("text %v", got["text"])
	}
	for _, k := range []string{"output", "subject"} {
		if got[k] != nil {
			t.Errorf("a speech detail has %s: %v", k, got[k])
		}
	}
	if sum, _ := SummaryOf(w); string(sum.TypicalSeconds) != "[3, 9]" && string(sum.TypicalSeconds) != "[3,9]" {
		t.Errorf("typical_seconds %s", sum.TypicalSeconds)
	}
}

// details gives a list voice_details with one entry for each name.
func details(names ...string) []any {
	var out []any
	for _, n := range names {
		out = append(out, map[string]any{"name": n})
	}
	return out
}

// A speech manifest can leave voice_details out. Then describe_workflow has no such key.
func TestKindSpeechWithoutVoiceDetails(t *testing.T) {
	root := t.TempDir()
	useWorkflows(t, root)
	useStandInSpeech(t, root, func(m map[string]any) { delete(m, "voice_details") })
	w, err := Get("stand-in-speech")
	if err != nil {
		t.Fatal(err)
	}
	det, err := DetailOf(w)
	if err != nil {
		t.Fatal(err)
	}
	if text := compactText(t, det, w.Dir); strings.Contains(text, "voice_details") {
		t.Errorf("the detail has voice_details: %s", text)
	}
}

func TestKindSpeechManifestChecks(t *testing.T) {
	cases := []struct {
		name string
		edit func(m map[string]any)
		want string
	}{
		{"graph", func(m map[string]any) { m["graph"] = map[string]any{} }, "has graph: a speech workflow has no graph, no subject and no output"},
		{"subject-output", func(m map[string]any) { m["subject"], m["output"] = 1, 2 }, "has subject, output: a speech workflow"},
		{"lacks", func(m map[string]any) { delete(m, "voices"); delete(m, "text") }, "lacks: text, voices"},
		{"unknown-voice", func(m map[string]any) { m["default_voice"] = "gamma" }, "default_voice 'gamma' is not in voices"},
		{"empty-voices", func(m map[string]any) { m["voices"] = []any{} }, "voices must be a list of voice names, not empty"},
		{"details-not-a-list", func(m map[string]any) { m["voice_details"] = "deep" }, "voice_details must be a list of objects, each with the name of a voice"},
		{"details-unknown-voice", func(m map[string]any) { m["voice_details"] = details("alpha", "gamma") }, "voice_details has 'gamma', which is not in voices"},
		{"details-twice", func(m map[string]any) { m["voice_details"] = details("alpha", "alpha") }, "voice_details has 'alpha' more than one time"},
		{"details-lack-a-voice", func(m map[string]any) { m["voice_details"] = details("alpha") }, "voice_details lacks: beta"},
		{"details-gender", func(m map[string]any) {
			m["voice_details"] = []any{map[string]any{"name": "alpha", "gender": "deep"}, map[string]any{"name": "beta"}}
		}, "voice_details of 'alpha': gender 'deep': allowed are 'male' and 'female'"},
		{"details-pitch", func(m map[string]any) {
			m["voice_details"] = []any{map[string]any{"name": "alpha", "median_pitch_hz": 0}, map[string]any{"name": "beta"}}
		}, "voice_details of 'alpha': median_pitch_hz must be a number above 0"},
		{"theme", func(m map[string]any) { m["theme"] = "navy" }, "has theme: a workflow must not add a style"},
		{"kind", func(m map[string]any) { m["kind"] = "video" }, "has kind 'video': allowed are 'image', 'speech', 'image-edit' and 'music'"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			useWorkflows(t, root)
			useStandInSpeech(t, root, c.edit)
			_, err := All()
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("error %v, want %q", err, c.want)
			}
		})
	}
}

// useImageEdit copies the manifest of workflows/image-edit to root, after edit.
func useImageEdit(t *testing.T, root string, edit func(m map[string]any)) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "workflows", "image-edit", "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	if edit != nil {
		edit(m)
	}
	out, _ := json.Marshal(m)
	dir := filepath.Join(root, "image-edit")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), out, 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestKindImageEditShowsTheMegapixelsAndTheInstruction: the views of the
// shipped image-edit workflow. The default of 4.0 megapixels is the decision
// of the owner on issue #365.
func TestKindImageEditShowsTheMegapixelsAndTheInstruction(t *testing.T) {
	root := t.TempDir()
	useWorkflows(t, root)
	useImageEdit(t, root, nil)
	w, err := Get("image-edit")
	if err != nil {
		t.Fatal(err)
	}
	if w.Kind() != KindImageEdit || ToolOf(w.Kind()) != "edit_image" {
		t.Fatalf("kind %q, tool %q", w.Kind(), ToolOf(w.Kind()))
	}
	sum, err := SummaryOf(w)
	if err != nil {
		t.Fatal(err)
	}
	if got := compactText(t, sum.Output, root); got != `{"format":"png","default_megapixels":4}` { // the copy of the manifest writes 4.0 as 4
		t.Errorf("the short output: %s", got)
	}
	d, err := DetailOf(w)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(d)
	var v struct {
		Subject     any
		Instruction struct {
			Rules []string
		}
		Output struct {
			Default float64 `json:"default_megapixels"`
		}
		NotGoodFor []string `json:"not_good_for"`
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	if v.Subject != nil || len(v.Instruction.Rules) == 0 || v.Output.Default != 4.0 {
		t.Errorf("the detail: %s", raw)
	}
	// The manifest says what the model does badly: it draws kept text again.
	if all := strings.Join(v.NotGoodFor, " "); !strings.Contains(all, "draws the whole picture again") || !strings.Contains(all, "small text") {
		t.Errorf("not_good_for does not say that the model draws the whole picture again: %v", v.NotGoodFor)
	}
}

func TestKindImageEditManifestChecks(t *testing.T) {
	for _, c := range []struct {
		name string
		edit func(m map[string]any)
		want string
	}{
		{"lacks", func(m map[string]any) { delete(m, "instruction") }, "lacks: instruction"},
		{"inputs", func(m map[string]any) {
			in := m["graph"].(map[string]any)["inputs"].(map[string]any)
			delete(in, "megapixels")
			delete(in, "image")
		}, "graph.inputs lacks megapixels, image"},
		{"theme", func(m map[string]any) { m["theme"] = "navy" }, "has theme: a workflow must not add a style"},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			useWorkflows(t, root)
			useImageEdit(t, root, c.edit)
			if _, err := All(); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("error %v, want %q", err, c.want)
			}
		})
	}
}

func TestKindUnknownIsRefused(t *testing.T) {
	root := t.TempDir()
	useWorkflows(t, root)
	writeManifest(t, root, "odd", func(m map[string]any) { m["kind"] = 7 })
	if _, err := All(); err == nil || !strings.Contains(err.Error(), "has kind 7") {
		t.Fatalf("error %v", err)
	}
}
