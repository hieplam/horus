// The manifest of a music workflow (ADR 0066): how a caller writes the style,
// the theme and the lyrics, each limit, and how horus joins the texts of the
// caller for the model.
package catalog

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// musicKeys are the keys that a music manifest must have.
var musicKeys = []string{"name", "title", "summary", "output", "style", "theme", "lyrics", "languages", "bpm", "keys", "graph"}

// musicInputs are the graph inputs that the manifest of a music workflow must
// name. language, bpm and key can be inputs too, or a part of the style text.
var musicInputs = []string{"style_text", "lyrics", "seed", "duration_seconds", "filename_prefix"}

// musicTextKeys are the only keys of style, theme and lyrics: how to write
// the text and its limits. A default text would be a style of the workflow.
var musicTextKeys = []string{"min_chars", "max_chars", "how_to_write", "rules", "examples"}

// musicLabels are the only texts that horus may put around the texts of the
// caller: the labels and the separators of the models. None is a style word.
// Another model with another label adds it here.
var musicLabels = []string{"", "\n", ". ", " BPM. ", "Global Metadata: "}

// noLyricsLabels are the texts that tell a model to sing nothing.
var noLyricsLabels = []string{"[Instrumental]"}

// TextLimits are the limits of one text of the caller, in characters.
type TextLimits struct {
	MinChars int64 `json:"min_chars"`
	MaxChars int64 `json:"max_chars"`
}

// TextPart is one part of the style text: the value of an argument between
// two labels. A part whose argument has no value is left out, with its labels.
// A part with no argument is a label alone.
type TextPart struct {
	Arg    string `json:"arg"`
	Before string `json:"before"`
	After  string `json:"after"`
}

// Music is what horus reads of the manifest of a music workflow.
type Music struct {
	Style, Theme, Lyrics TextLimits
	Output               struct {
		Format         string  `json:"format"`
		MinSeconds     float64 `json:"min_seconds"`
		MaxSeconds     float64 `json:"max_seconds"`
		DefaultSeconds float64 `json:"default_seconds"`
	}
	// Languages is empty for a model that takes no language.
	Languages       []string
	DefaultLanguage *string
	BPM             struct {
		Min     int64  `json:"min"`
		Max     int64  `json:"max"`
		Default *int64 `json:"default"`
	}
	Keys       []string
	DefaultKey *string
	// StyleText is how the style, the theme, the BPM and the key become the
	// one style text of the model.
	StyleText []TextPart
	// NoLyrics is the text that the model gets for a call with no lyrics.
	NoLyrics string
	// FreeFirst: horus unloads the models of the backend before each run. A
	// model needs it when its second run after a load gives a broken file.
	FreeFirst bool
}

// MusicOf reads the manifest of a music workflow. All checked it already, so
// an error means a workflow of another kind.
func MusicOf(w *Workflow) (Music, error) {
	mu, err := readMusic(w.Manifest)
	if err != nil {
		return Music{}, fmt.Errorf("manifest.json of %s: %w", w.Name, err)
	}
	return mu, nil
}

// readMusic reads and checks the part of a music manifest that is not in an
// image manifest.
func readMusic(m *Object) (Music, error) {
	var mu Music
	for _, x := range []struct {
		key string
		dst *TextLimits
	}{{"style", &mu.Style}, {"theme", &mu.Theme}, {"lyrics", &mu.Lyrics}} {
		o, err := m.Object(x.key)
		if err != nil || o == nil {
			return mu, fmt.Errorf("%s must be an object that says how to write it: a workflow must not add a style; the caller owns it", x.key)
		}
		for _, k := range o.Keys() {
			if !slices.Contains(musicTextKeys, k) {
				return mu, fmt.Errorf("%s has %s: allowed are %s, because a workflow must not add a style", x.key, k, strings.Join(musicTextKeys, ", "))
			}
		}
		if err := m.Decode(x.key, x.dst); err != nil || x.dst.MaxChars < 1 || x.dst.MinChars > x.dst.MaxChars {
			return mu, fmt.Errorf("%s needs max_chars, and min_chars that is not larger", x.key)
		}
	}
	if err := m.Decode("output", &mu.Output); err != nil || mu.Output.Format != "flac" || mu.Output.MinSeconds <= 0 ||
		mu.Output.DefaultSeconds < mu.Output.MinSeconds || mu.Output.MaxSeconds < mu.Output.DefaultSeconds {
		return mu, fmt.Errorf("output needs the format flac, and min_seconds, default_seconds and max_seconds in this order")
	}
	if err := m.Decode("bpm", &mu.BPM); err != nil || mu.BPM.Min < 1 || mu.BPM.Max < mu.BPM.Min ||
		(mu.BPM.Default != nil && (*mu.BPM.Default < mu.BPM.Min || *mu.BPM.Default > mu.BPM.Max)) {
		return mu, fmt.Errorf("bpm needs min and max, and a default between them or no default")
	}
	for _, x := range []struct {
		key, defKey string
		list        *[]string
		def         **string
		empty       bool
	}{{"languages", "default_language", &mu.Languages, &mu.DefaultLanguage, true}, {"keys", "default_key", &mu.Keys, &mu.DefaultKey, false}} {
		if err := m.Decode(x.key, x.list); err != nil || (len(*x.list) == 0 && !x.empty) {
			return mu, fmt.Errorf("%s must be a list of strings", x.key)
		}
		if m.Has(x.defKey) {
			if err := m.Decode(x.defKey, x.def); err != nil || (*x.def != nil && !slices.Contains(*x.list, **x.def)) {
				return mu, fmt.Errorf("%s is not in %s", x.defKey, x.key)
			}
		}
	}
	return mu, readMusicGraph(m, &mu)
}

// readMusicGraph reads how the arguments go into the graph. Each argument
// must reach the model on one way: a caller must not give a value that horus
// drops.
func readMusicGraph(m *Object, mu *Music) error {
	g, err := m.Object("graph")
	if err != nil || g == nil {
		return fmt.Errorf("graph must be an object")
	}
	inputs, err := g.Object("inputs")
	if err != nil || inputs == nil {
		return fmt.Errorf("graph has no inputs")
	}
	if err := g.Decode("style_text", &mu.StyleText); err != nil || len(mu.StyleText) == 0 {
		return fmt.Errorf("graph.style_text must be a list of parts, each with arg, before and after")
	}
	if err := g.Decode("no_lyrics", &mu.NoLyrics); err != nil || !slices.Contains(noLyricsLabels, mu.NoLyrics) {
		return fmt.Errorf("graph.no_lyrics must be one of %s", pyRepr(strings.Join(noLyricsLabels, ", ")))
	}
	if g.Has("free_memory_first") {
		if err := g.Decode("free_memory_first", &mu.FreeFirst); err != nil {
			return fmt.Errorf("graph.free_memory_first must be true or false")
		}
	}
	ways := map[string]int{}
	for _, p := range mu.StyleText {
		for _, label := range []string{p.Before, p.After} {
			if !slices.Contains(musicLabels, label) {
				return fmt.Errorf("graph.style_text has the label %s, which is not a fixed label of a model: a workflow must not add a style", pyRepr(label))
			}
		}
		if p.Arg != "" && !slices.Contains([]string{"style", "theme", "bpm", "key"}, p.Arg) {
			return fmt.Errorf("graph.style_text has the argument %s: allowed are style, theme, bpm and key", pyRepr(p.Arg))
		}
		ways[p.Arg]++
	}
	for _, k := range []string{"language", "bpm", "key"} {
		if inputs.Has(k) {
			ways[k]++
		}
	}
	for _, x := range []struct {
		arg  string
		want int
	}{{"style", 1}, {"theme", 1}, {"bpm", 1}, {"key", 1}, {"language", min(len(mu.Languages), 1)}} {
		if ways[x.arg] != x.want {
			return fmt.Errorf("the argument %s goes to the model on %d ways, want %d (graph.inputs and graph.style_text)", x.arg, ways[x.arg], x.want)
		}
	}
	// An input of a node always has a value, so horus needs one for a call
	// that gives none.
	if (inputs.Has("bpm") && mu.BPM.Default == nil) || (inputs.Has("key") && mu.DefaultKey == nil) || (inputs.Has("language") && mu.DefaultLanguage == nil) {
		return fmt.Errorf("bpm, key and language each need a default when they are an input of the graph")
	}
	return nil
}

// MusicOutput is the short output view of a music workflow.
type MusicOutput struct {
	Format         json.RawMessage `json:"format"`
	DefaultSeconds json.RawMessage `json:"default_seconds"`
	MaxSeconds     json.RawMessage `json:"max_seconds"`
}

// MusicView is what describe_workflow shows of a music workflow, in the order
// that it shows.
type MusicView struct {
	Style           *Object         `json:"style"`
	Theme           *Object         `json:"theme"`
	Lyrics          *Object         `json:"lyrics"`
	Languages       json.RawMessage `json:"languages"`
	DefaultLanguage json.RawMessage `json:"default_language"`
	LanguageNote    json.RawMessage `json:"language_note"`
	BPM             json.RawMessage `json:"bpm"`
	Keys            json.RawMessage `json:"keys"`
	DefaultKey      json.RawMessage `json:"default_key"`
	// Examples are whole calls, each with the absolute path of its audio.
	Examples []*Object `json:"examples"`
}

// musicView gives the view of the workflow w.
func musicView(w *Workflow) (*MusicView, error) {
	m := w.Manifest
	v := &MusicView{Languages: m.Raw("languages"), DefaultLanguage: orNull(m.Raw("default_language")), LanguageNote: orNull(m.Raw("language_note")),
		BPM: m.Raw("bpm"), Keys: m.Raw("keys"), DefaultKey: orNull(m.Raw("default_key"))}
	for key, dst := range map[string]**Object{"style": &v.Style, "theme": &v.Theme, "lyrics": &v.Lyrics} {
		o, err := m.Object(key)
		if err != nil {
			return nil, fmt.Errorf("manifest.json of %s: %w", w.Name, err)
		}
		*dst = o
	}
	examples, err := w.examples(m, "examples", "audio")
	v.Examples = examples
	return v, err
}
