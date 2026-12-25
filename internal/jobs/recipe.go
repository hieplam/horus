package jobs

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strconv"
	"strings"

	"github.com/hieplam/horus/internal/jobdata"
)

// RecipeVersion is the v of the fingerprint text. A new recipe gets a new v
// and new key prefixes, so that an old key never matches (ADR 0027). Version
// 2 drops out_path and overwrite: the caller gives no file path (ADR 0054).
const RecipeVersion = 2

// Request is the input of the recipe: the arguments of one call after the
// argument check.
type Request struct {
	Tool     string // generate_image
	Workflow string
	// WorkflowRev is the revision of the workflow: see WorkflowRev.
	WorkflowRev string
	// Subject is the subject as the caller wrote it. The recipe joins its
	// words with one space.
	Subject string
	// Seed is the seed of the caller. nil: the caller gave no seed.
	Seed *uint64
	// Width and Height are the size of the caller. nil: the default of the
	// manifest, DefaultWidth and DefaultHeight.
	Width, Height               *int64
	DefaultWidth, DefaultHeight int64
	// CallerKey is the idempotency_key of the caller. "": none.
	CallerKey string
}

// Fingerprint is the result of the recipe.
type Fingerprint struct {
	// Text is the JSON text: no spaces, the keys in the order of ADR 0027.
	Text string
	// Hash is the request fingerprint: the hex SHA-256 of Text. The column
	// request_hash.
	Hash string
	// Key is the idempotency key: "k1:" + the hex SHA-256 of the tool, a line
	// end and the key of the caller; else "f1:" + Hash when the caller gave a
	// seed; else "" (NULL), because the caller asked for a new random image.
	// The column idempotency_key.
	Key string
}

// recipeText is the fingerprint text. The fields are in the order of ADR 0027.
type recipeText struct {
	V           int     `json:"v"`
	Tool        string  `json:"tool"`
	Workflow    string  `json:"workflow"`
	WorkflowRev string  `json:"workflow_rev"`
	Subject     string  `json:"subject"`
	Seed        *string `json:"seed"`
	Width       int64   `json:"width"`
	Height      int64   `json:"height"`
}

// Recipe computes the fingerprint and the key of a request, with recipe
// version 1. The seed is decimal text in a JSON string, so that 2^64-1 keeps
// each digit. The JSON text keeps <, > and & as they are.
func Recipe(r Request) (Fingerprint, error) {
	t := recipeText{
		V:           RecipeVersion,
		Tool:        r.Tool,
		Workflow:    r.Workflow,
		WorkflowRev: r.WorkflowRev,
		Subject:     strings.Join(strings.Fields(r.Subject), " "),
		Width:       r.DefaultWidth,
		Height:      r.DefaultHeight,
	}
	if r.Seed != nil {
		s := strconv.FormatUint(*r.Seed, 10)
		t.Seed = &s
	}
	if r.Width != nil {
		t.Width = *r.Width
	}
	if r.Height != nil {
		t.Height = *r.Height
	}
	text, err := compactJSON(t)
	if err != nil {
		return Fingerprint{}, err
	}
	f := Fingerprint{Text: text, Hash: sha256Hex([]byte(text))}
	switch {
	case r.CallerKey != "":
		f.Key = "k1:" + sha256Hex([]byte(r.Tool+"\n"+r.CallerKey))
	case r.Seed != nil:
		f.Key = "f1:" + f.Hash
	}
	return f, nil
}

// SpeechRequest is the input of the recipe of generate_speech: the arguments
// of one call after the argument check.
type SpeechRequest struct {
	Workflow string
	// WorkflowRev is the revision of the workflow: WorkflowRev of its
	// manifest.json and no graph, because a speech workflow has no
	// workflow.json.
	WorkflowRev string
	// Text is the text as the caller wrote it. The recipe joins its words
	// with one space, as the speech worker does.
	Text string
	// Voice is the voice after the default of the workflow.
	Voice string
}

// speechText is the fingerprint text of generate_speech: the keys v, tool,
// workflow and workflow_rev of ADR 0027, then the fields of generate_speech.
type speechText struct {
	V           int    `json:"v"`
	Tool        string `json:"tool"`
	Workflow    string `json:"workflow"`
	WorkflowRev string `json:"workflow_rev"`
	Text        string `json:"text"`
	Voice       string `json:"voice"`
}

// SpeechRecipe computes the fingerprint of a call of generate_speech, with
// recipe version 1. The key is always "" (NULL): generate_speech has no
// idempotency_key and no seed, so each call asks for a new audio file.
func SpeechRecipe(r SpeechRequest) (Fingerprint, error) {
	t := speechText{
		V:           RecipeVersion,
		Tool:        jobdata.ToolSpeech,
		Workflow:    r.Workflow,
		WorkflowRev: r.WorkflowRev,
		Text:        strings.Join(strings.Fields(r.Text), " "),
		Voice:       r.Voice,
	}
	text, err := compactJSON(t)
	if err != nil {
		return Fingerprint{}, err
	}
	return Fingerprint{Text: text, Hash: sha256Hex([]byte(text))}, nil
}

// EditRequest is the input of the recipe of edit_image: the arguments of one
// call after the argument check.
type EditRequest struct {
	Workflow    string
	WorkflowRev string
	// Instruction is the instruction as the caller wrote it. The recipe
	// keeps each space, because horus sends it as written.
	Instruction string
	// Seed is the seed of the caller. nil: the caller gave no seed.
	Seed *uint64
	// Megapixels is the size after the default of the workflow.
	Megapixels float64
	// ImageSHA256 is the SHA-256 of the bytes of the input image: two calls
	// with the same image have the same fingerprint, by a path, an upload id
	// or a job id (ADR 0061).
	ImageSHA256 string
	// Regions is the layout table of the regions of the call, or "".
	Regions string
	// CallerKey is the idempotency_key of the caller. "": none.
	CallerKey string
}

// editText is the fingerprint text of edit_image: the keys v, tool, workflow
// and workflow_rev of ADR 0027, then the fields of edit_image.
type editText struct {
	V           int     `json:"v"`
	Tool        string  `json:"tool"`
	Workflow    string  `json:"workflow"`
	WorkflowRev string  `json:"workflow_rev"`
	Instruction string  `json:"instruction"`
	Seed        *string `json:"seed"`
	Megapixels  float64 `json:"megapixels"`
	ImageSHA256 string  `json:"image_sha256"`
	Regions     string  `json:"regions,omitempty"`
}

// EditRecipe computes the fingerprint and the key of a call of edit_image.
// The key follows the rule of Recipe: the key of the caller, else the
// fingerprint when the caller gave a seed, else "".
func EditRecipe(r EditRequest) (Fingerprint, error) {
	t := editText{V: RecipeVersion, Tool: jobdata.ToolEdit, Workflow: r.Workflow, WorkflowRev: r.WorkflowRev,
		Instruction: r.Instruction, Megapixels: r.Megapixels, ImageSHA256: r.ImageSHA256, Regions: r.Regions}
	if r.Seed != nil {
		s := strconv.FormatUint(*r.Seed, 10)
		t.Seed = &s
	}
	text, err := compactJSON(t)
	if err != nil {
		return Fingerprint{}, err
	}
	f := Fingerprint{Text: text, Hash: sha256Hex([]byte(text))}
	switch {
	case r.CallerKey != "":
		f.Key = "k1:" + sha256Hex([]byte(jobdata.ToolEdit+"\n"+r.CallerKey))
	case r.Seed != nil:
		f.Key = "f1:" + f.Hash
	}
	return f, nil
}

// MusicRequest is the input of the recipe of generate_music: the arguments of
// one call after the argument check.
type MusicRequest struct {
	Workflow    string
	WorkflowRev string
	// Style, Theme and Lyrics are the texts as the caller wrote them. The
	// recipe keeps each space, because horus sends them as written.
	Style, Theme, Lyrics string
	// Seed is the seed of the caller. nil: the caller gave no seed.
	Seed *uint64
	// The values after the defaults of the workflow. nil: the model gets no
	// such value.
	DurationSeconds float64
	Language        *string
	BPM             *int64
	Key             *string
	// CallerKey is the idempotency_key of the caller. "": none.
	CallerKey string
}

// musicText is the fingerprint text of generate_music: the keys v, tool,
// workflow and workflow_rev of ADR 0027, then the fields of generate_music.
type musicText struct {
	V               int     `json:"v"`
	Tool            string  `json:"tool"`
	Workflow        string  `json:"workflow"`
	WorkflowRev     string  `json:"workflow_rev"`
	Style           string  `json:"style"`
	Theme           string  `json:"theme"`
	Lyrics          string  `json:"lyrics"`
	Seed            *string `json:"seed"`
	DurationSeconds float64 `json:"duration_seconds"`
	Language        *string `json:"language"`
	BPM             *int64  `json:"bpm"`
	Key             *string `json:"key"`
}

// MusicRecipe computes the fingerprint and the key of a call of
// generate_music. The key follows the rule of Recipe: the key of the caller,
// else the fingerprint when the caller gave a seed, else "".
func MusicRecipe(r MusicRequest) (Fingerprint, error) {
	t := musicText{V: RecipeVersion, Tool: jobdata.ToolMusic, Workflow: r.Workflow, WorkflowRev: r.WorkflowRev,
		Style: r.Style, Theme: r.Theme, Lyrics: r.Lyrics, DurationSeconds: r.DurationSeconds, Language: r.Language, BPM: r.BPM, Key: r.Key}
	if r.Seed != nil {
		s := strconv.FormatUint(*r.Seed, 10)
		t.Seed = &s
	}
	text, err := compactJSON(t)
	if err != nil {
		return Fingerprint{}, err
	}
	f := Fingerprint{Text: text, Hash: sha256Hex([]byte(text))}
	switch {
	case r.CallerKey != "":
		f.Key = "k1:" + sha256Hex([]byte(jobdata.ToolMusic+"\n"+r.CallerKey))
	case r.Seed != nil:
		f.Key = "f1:" + f.Hash
	}
	return f, nil
}

// compactJSON is the JSON text of v with no spaces and no line end. It keeps
// <, > and & as they are.
func compactJSON(v any) (string, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return "", err
	}
	return strings.TrimSuffix(b.String(), "\n"), nil
}

// WorkflowRev is the revision of a workflow: the hex SHA-256 of manifest.json,
// one 0 byte and workflow.json.
func WorkflowRev(manifest, workflow []byte) string {
	h := sha256.New()
	h.Write(manifest)
	h.Write([]byte{0})
	h.Write(workflow)
	return hex.EncodeToString(h.Sum(nil))
}

func sha256Hex(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}
