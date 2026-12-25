package catalog

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// useMusic copies the manifest of the shipped music workflow name to root,
// after edit.
func useMusic(t *testing.T, root, name string, edit func(m map[string]any)) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "workflows", name, "manifest.json"))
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
	dir := filepath.Join(root, name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), out, 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestKindMusicSaysHowToWrite: the detail of each shipped music workflow has
// the rules and the examples of the three texts and each limit, and no part
// of the graph. The most of 300 seconds is the decision of the owner (ADR 0066).
func TestKindMusicSaysHowToWrite(t *testing.T) {
	root, _ := filepath.Abs(filepath.Join("..", "..", "workflows"))
	useWorkflows(t, root)
	for _, name := range []string{"music-fast", "music-clear-voice"} {
		w, err := Get(name)
		if err != nil {
			t.Fatal(err)
		}
		if w.Kind() != KindMusic || ToolOf(w.Kind()) != "generate_music" {
			t.Fatalf("%s: kind %q, tool %q", name, w.Kind(), ToolOf(w.Kind()))
		}
		d, err := DetailOf(w)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(d)
		type text struct {
			Max      int64  `json:"max_chars"`
			How      string `json:"how_to_write"`
			Rules    []string
			Examples []string
		}
		var v struct {
			Style, Theme, Lyrics text
			Output               struct {
				Min float64 `json:"min_seconds"`
				Max float64 `json:"max_seconds"`
			}
			BPM      struct{ Min, Max int64 }
			Keys     []string
			Note     string `json:"language_note"`
			Examples []struct {
				Style string
				Audio string
			}
			Timing struct {
				Seconds []int64 `json:"measured_seconds"`
			}
		}
		if err := json.Unmarshal(raw, &v); err != nil {
			t.Fatal(err)
		}
		for what, x := range map[string]text{"style": v.Style, "theme": v.Theme, "lyrics": v.Lyrics} {
			if x.Max < 1 || x.How == "" || len(x.Rules) < 3 || len(x.Examples) == 0 {
				t.Errorf("%s: %s does not say how to write it: %+v", name, what, x)
			}
		}
		if v.Output.Min <= 0 || v.Output.Max != 300 || v.BPM.Min < 1 || v.BPM.Max <= v.BPM.Min || len(v.Keys) == 0 || v.Note == "" || len(v.Timing.Seconds) != 2 {
			t.Errorf("%s: a limit is not in the detail: %s", name, raw)
		}
		for _, ex := range v.Examples {
			if ex.Style == "" || !filepath.IsAbs(ex.Audio) {
				t.Errorf("%s: an example is no whole call with its audio: %+v", name, ex)
			}
		}
		if len(v.Examples) == 0 {
			t.Errorf("%s has no example with its audio", name)
		}
		for _, hidden := range []string{"class_type", `"graph"`, "limit_sources"} {
			if strings.Contains(string(raw), hidden) {
				t.Errorf("%s: the detail shows %s", name, hidden)
			}
		}
	}
}

// TestKindMusicHasNoStyleOfItsOwn: the graph of each shipped music workflow
// holds no style, no theme and no lyrics.
func TestKindMusicHasNoStyleOfItsOwn(t *testing.T) {
	for name, class := range map[string]string{"music-fast": "TextEncodeAceStepAudio1.5", "music-clear-voice": "MiniMaxMusic3TextEncode"} {
		data, err := os.ReadFile(filepath.Join("..", "..", "workflows", name, "workflow.json"))
		if err != nil {
			t.Fatal(err)
		}
		var g struct {
			Nodes []struct {
				Type   string
				Values []any `json:"widgets_values"`
			}
		}
		if err := json.Unmarshal(data, &g); err != nil {
			t.Fatal(err)
		}
		seen := false
		for _, n := range g.Nodes {
			if n.Type == class {
				seen = true
				if len(n.Values) < 2 || n.Values[0] != "" || n.Values[1] != "" {
					t.Errorf("%s: the graph has a text of its own: %v", name, n.Values)
				}
			}
		}
		if !seen {
			t.Errorf("%s has no %s node", name, class)
		}
	}
}

// TestKindMusicManifestChecks: each manifest that would add a style, drop an
// argument of the caller or leave out a limit is refused.
func TestKindMusicManifestChecks(t *testing.T) {
	obj := func(m map[string]any, keys ...string) map[string]any {
		for _, k := range keys {
			m = m[k].(map[string]any)
		}
		return m
	}
	for _, c := range []struct {
		name string
		edit func(m map[string]any)
		want string
	}{
		{"lacks", func(m map[string]any) { delete(m, "lyrics"); delete(m, "bpm") }, "lacks: lyrics, bpm"},
		{"theme is a text", func(m map[string]any) { m["theme"] = "gothic" }, "theme must be an object that says how to write it: a workflow must not add a style"},
		{"a default theme", func(m map[string]any) { obj(m, "theme")["default"] = "gothic" }, "theme has default: allowed are"},
		{"a default style", func(m map[string]any) { obj(m, "style")["text"] = "warm" }, "style has text: allowed are"},
		{"caption", func(m map[string]any) { m["caption"] = "warm" }, "has caption: a workflow must not add a style"},
		{"no limit of the style", func(m map[string]any) { delete(obj(m, "style"), "max_chars") }, "style needs max_chars"},
		{"no most seconds", func(m map[string]any) { delete(obj(m, "output"), "max_seconds") }, "output needs the format flac"},
		{"no most bpm", func(m map[string]any) { delete(obj(m, "bpm"), "max") }, "bpm needs min and max"},
		{"no keys", func(m map[string]any) { m["keys"] = []any{} }, "keys must be a list of strings"},
		{"an unknown default key", func(m map[string]any) { m["default_key"] = "H minor" }, "default_key is not in keys"},
		{"a style word in a label", func(m map[string]any) {
			obj(m, "graph")["style_text"] = []any{map[string]any{"arg": "style", "after": ", epic"}, map[string]any{"arg": "theme"}}
		}, "is not a fixed label of a model: a workflow must not add a style"},
		{"no theme in the style text", func(m map[string]any) {
			obj(m, "graph")["style_text"] = []any{map[string]any{"arg": "style"}}
		}, "the argument theme goes to the model on 0 ways, want 1"},
		{"no way for the key", func(m map[string]any) { delete(obj(m, "graph", "inputs"), "key") }, "the argument key goes to the model on 0 ways, want 1"},
		{"no input for the seed", func(m map[string]any) { delete(obj(m, "graph", "inputs"), "seed") }, "graph.inputs lacks seed"},
		{"no default for an input", func(m map[string]any) { delete(obj(m, "bpm"), "default") }, "each need a default"},
		{"a wrong free_memory_first", func(m map[string]any) { obj(m, "graph")["free_memory_first"] = "yes" }, "graph.free_memory_first must be true or false"},
		{"another text for no lyrics", func(m map[string]any) { obj(m, "graph")["no_lyrics"] = "la la la" }, "graph.no_lyrics must be one of"},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			useWorkflows(t, root)
			useMusic(t, root, "music-fast", c.edit)
			if _, err := All(); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("error %v, want %q", err, c.want)
			}
		})
	}
}
