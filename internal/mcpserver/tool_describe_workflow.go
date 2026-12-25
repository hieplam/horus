// The tool describe_workflow.
package mcpserver

import (
	"context"
	"encoding/json"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hieplam/horus/internal/catalog"
	"github.com/hieplam/horus/internal/provision"
)

// DescribeResult is the result of describe_workflow, in the key order that the tool shows.
type DescribeResult struct {
	Name       string          `json:"name"`
	Kind       string          `json:"kind"`
	Title      json.RawMessage `json:"title"`
	Summary    json.RawMessage `json:"summary"`
	GoodFor    json.RawMessage `json:"good_for"`
	NotGoodFor json.RawMessage `json:"not_good_for"`
	Output     any             `json:"output"`
	Subject    *catalog.Object `json:"subject"`
	// Instruction is the field of an image-edit workflow.
	Instruction *catalog.Object `json:"instruction,omitempty"`
	// The fields of a speech workflow. An image workflow has none of them.
	Text         *catalog.Object `json:"text,omitempty"`
	Voices       json.RawMessage `json:"voices,omitempty"`
	VoiceDetails json.RawMessage `json:"voice_details,omitempty"`
	DefaultVoice json.RawMessage `json:"default_voice,omitempty"`
	Tags         json.RawMessage `json:"tags,omitempty"`
	Formats      json.RawMessage `json:"formats,omitempty"`
	WordTimes    json.RawMessage `json:"word_times,omitempty"`
	// The fields of a music workflow, or nil.
	*catalog.MusicView
	Timing         json.RawMessage `json:"timing"`
	TypicalSeconds json.RawMessage `json:"typical_seconds"`
	License        catalog.License `json:"license"`
	InstallState   string          `json:"install_state"`
	Files          []InstallFile   `json:"files"`
}

func describeResult(d catalog.Detail, state string, files []InstallFile) DescribeResult {
	if files == nil {
		files = []InstallFile{}
	}
	r := DescribeResult{
		Name: d.Name, Kind: d.Kind, Title: d.Title, Summary: d.Summary.Summary, GoodFor: d.GoodFor, NotGoodFor: d.NotGoodFor,
		Output: d.Output, Subject: d.Subject, Instruction: d.Instruction, Timing: d.Timing, TypicalSeconds: d.TypicalSeconds,
		MusicView: d.Music, License: d.License, InstallState: state, Files: files,
	}
	if sp := d.Speech; sp != nil {
		r.Text, r.Voices, r.VoiceDetails, r.DefaultVoice, r.Tags, r.Formats = sp.Text, sp.Voices, sp.VoiceDetails, sp.DefaultVoice, sp.Tags, sp.Formats
		r.WordTimes = sp.WordTimes
	}
	return r
}

// fileStates gives the state of each model file, and the install state of the
// workflow. A failed check (a missing file) is a normal answer here, so it
// reads the items and not the ok of the result. The install state counts each
// part that the check lists: a model file, and for a speech workflow also the
// speech venv, ffmpeg and ffprobe.
// In the stack (m), each path is the host path.
func fileStates(ctx context.Context, setup Setup, w *catalog.Workflow, m *Models) ([]InstallFile, string) {
	req := request(w)
	req.Quick = true
	res, _ := setup.Check(context.WithoutCancel(ctx), req)
	m.hostItems(res)
	parts, present := 0, 0
	for _, it := range res.Items {
		if it.Kind == "file" || it.Kind == "venv" || it.Kind == "program" {
			parts++
			if it.Status == provision.StatusOK {
				present++
			}
		}
	}
	files := fileRows(res.Items, "file", map[string]string{"OK": "present", "MISSING": "missing", "BAD_SIZE": "wrong_size"})
	return files, provision.InstallState(present, parts)
}

func describeWorkflow(setup Setup, m *Models) tool {
	return tool{
		name:    "describe_workflow",
		ungated: true,
		title:   "Describe a workflow",
		description: "Everything a caller needs to use one workflow. Its kind is image, speech, image-edit or music. An image workflow shows " +
			"the allowed sizes and how to write the subject (rules and example subjects with their images). A speech " +
			"workflow shows the limits of the text, the voices, the details of each voice, the default voice, the tags that the model performs and " +
			"the formats. An image-edit workflow shows the megapixels of the result and how to write the instruction (rules and " +
			"examples with the input image and the result). A music workflow shows how to write the style, the theme and the lyrics " +
			"(rules and examples), the languages, the keys, the tempo and the seconds that it takes, and whole calls with their audio. " +
			"Each kind shows the license and the install state of each model file. " +
			"The workflow has no style of its own. Read subject.rules before the first generate_image with an image workflow, " +
			"instruction.rules before the first edit_image, and style.rules, theme.rules and lyrics.rules before the first generate_music.",
		annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: ptr(false)},
		args: []field{
			f("workflow", tString).d("Name from list_workflows, for example 'it-illustration'."),
		},
		output: envelope("DescribeResult", obj{
			"DescribeResult": model("DescribeResult",
				f("name", tString),
				f("kind", tKind).d("What the workflow makes. image: use generate_image. speech: use generate_speech. image-edit: use edit_image. music: use generate_music."),
				f("title", tString),
				f("summary", tString),
				f("good_for", tList(tString)),
				f("not_good_for", tList(tString)),
				f("output", tDict).null().d("Image workflow: format, default size, min_side, max_side, multiple_of. Image-edit workflow: format, default_megapixels, min_megapixels, max_megapixels. Music workflow: format, min_seconds, max_seconds, default_seconds. Speech workflow: null."),
				f("subject", tDict).null().d("Image workflow: min_chars, max_chars, how_to_write, rules, examples (subject, image path, seed). Another workflow: null."),
				f("instruction", tDict).d("Image-edit workflow only: min_chars, max_chars, how_to_write, rules, and examples (instruction, image: the path of the input image, result: the path of the result, megapixels, seed).").factory(),
				f("text", tDict).d("Speech workflow only: min_chars, max_chars and the rules of the text.").factory(),
				f("voices", tList(tString)).d("Speech workflow only: the voice names that generate_speech accepts.").factory(),
				f("voice_details", tList(tDict)).d("Speech workflow only: one entry for each voice, to choose a voice without listening. "+
					"Each entry has name, and the facts that are known: gender (male or female), region (north, central or south: "+
					"the accent), style (natural, storytelling or news), median_pitch_hz (measured: the median pitch of the voice "+
					"in Hz, a smaller number is a lower voice) and wrong_word_share (measured: the median wrong_word_share of the "+
					"voice on the test sentences, a smaller number is a voice that the transcript reads better).").factory(),
				f("default_voice", tString).d("Speech workflow only: the voice that generate_speech uses when it gets none.").factory(),
				f("tags", tList(tString)).d("Speech workflow only: the [tag] markers that the model performs. Another [tag] in the text is refused.").factory(),
				f("formats", tList(tString)).d("Speech workflow only: the audio formats of the result.").factory(),
				f("word_times", tDict).null().d("Speech workflow only: how exact the field words of generate_speech is: the measured error "+
					"of the start and the end of a word, and how to use the field. Null: the workflow measured none.").dflt(nil),
				f("style", tDict).d("Music workflow only: min_chars, max_chars, how_to_write, rules and examples of the argument style.").factory(),
				f("theme", tDict).d("Music workflow only: max_chars, how_to_write, rules and examples of the argument theme.").factory(),
				f("lyrics", tDict).d("Music workflow only: max_chars, how_to_write, rules and examples of the argument lyrics.").factory(),
				f("languages", tList(tString)).d("Music workflow only: the values of the argument language. Empty: the workflow takes no language.").factory(),
				f("default_language", tString).null().d("Music workflow only: the language of a call that gives none.").factory(),
				f("language_note", tString).null().d("Music workflow only: what is known of the languages of the model.").factory(),
				f("bpm", tDict).d("Music workflow only: min, max and default of the argument bpm. A default of null: the model chooses the tempo.").factory(),
				f("keys", tList(tString)).d("Music workflow only: the values of the argument key.").factory(),
				f("default_key", tString).null().d("Music workflow only: the key of a call that gives none. Null: the model chooses the key.").factory(),
				f("examples", tList(tDict)).d("Music workflow only: whole calls. Each one has the arguments, and audio: the path of the audio file that it gave.").factory(),
				f("timing", tDict).null(),
				f("typical_seconds", tList(tInt)).null(),
				f("license", tDict).d("name, url, download_bytes"),
				f("install_state", tInstallState),
				f("files", tList(ref("InstallFile"))),
			),
			"InstallFile": installFileModel,
		}),
		body: func(ctx context.Context, c *call) (any, error) {
			w, err := catalog.Get(c.args.str("workflow"))
			if err != nil {
				return nil, err
			}
			files, state := fileStates(ctx, setup, w, m)
			d, err := catalog.DetailOf(w)
			if err != nil {
				return nil, err
			}
			return describeResult(d, state, files), nil
		},
	}
}
