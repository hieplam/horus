// The tool generate_speech.
package mcpserver

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hieplam/horus/internal/speak"
)

// Speech is what the tool generate_speech needs from the speak service
// internal/speak. cmd/horus gives the server a *speak.Service. A test gives
// it a fake.
type Speech interface {
	// Speak makes one speech file (the tool generate_speech on the direct
	// path).
	Speak(ctx context.Context, r speak.Request, o speak.Options) (*speak.Result, error)
	// Check checks the arguments of generate_speech, and gives the plan of
	// the speech job (the tool generate_speech in the stack). It starts no
	// speech worker.
	Check(r speak.Request) (speak.Plan, error)
	// StopWorkers ends each speech worker of this server. uninstall_workflow
	// calls it before it deletes the model files of a speech workflow.
	StopWorkers()
}

// SpeechResult is the result of generate_speech, in the key order that the
// tool shows: the result of the speak service, then job_id and download_url.
type SpeechResult struct {
	speak.Result
	// JobID is the horus job id of the speech job in the stack. nil on the
	// direct path: no horus queue.
	JobID *string `json:"job_id"`
	// DownloadURL is the URL of the download route for the audio file (ADR
	// 0049). nil over stdio and on the direct path.
	DownloadURL *string `json:"download_url"`
}

// generateSpeech is the tool. With q (the stack), the call goes through the
// job queue (queue_speech.go), and the API process starts no speech worker.
// Without q, the direct path calls the speak service.
func generateSpeech(speech Speech, q *Queue) tool {
	return tool{
		name:  "generate_speech",
		title: "Generate speech",
		description: "Speak one text with the given speech workflow. horus saves the audio file and gives no path to choose. The call " +
			"waits until the file is done (a few seconds for a sentence; the first call of a session also loads the models, " +
			"5 to 20 s) and reports progress. The text is the whole input: horus sends it as written and adds no words. " +
			"The result has the absolute path of the audio file on the machine of horus, its transcript: the words that horus " +
			"read back from the file, wrong_word_share: the share of the words of your text that the transcript does not have, " +
			"words: the start and the end of each word of your text in the audio file, " +
			"and download_url. Check wrong_word_share against text.rules of describe_workflow. horus gives no verdict. When path is " +
			"not on your machine, download the audio file from download_url with the header Authorization: Bearer <your HORUS_API_TOKEN>.",
		annotations: &mcp.ToolAnnotations{ReadOnlyHint: false, DestructiveHint: ptr(false), IdempotentHint: false, OpenWorldHint: ptr(false)},
		args: []field{
			f("workflow", tString).d("Name from list_workflows of the kind speech, for example 'vi-speech'."),
			f("text", tString).d("The words to speak, sent as written. Follow text.rules of describe_workflow. " +
				"A [tag] in the text must be one of tags of describe_workflow."),
			f("voice", tString).null().d("A name from voices of describe_workflow. Default: default_voice of describe_workflow.").dflt(nil),
		},
		output: envelope("SpeechResult", obj{
			"SpeechResult": model("SpeechResult",
				f("workflow", tString),
				f("voice", tString).d("The voice that the call used."),
				f("path", tString).d("Absolute path of the audio file on the machine of horus. When it is not on your machine, download the audio file from download_url."),
				f("bytes", tInt),
				f("format", tEnum("wav", "mp3")).d("wav: 48 kHz, 16-bit, mono. mp3: 44.1 kHz, 128 kbps, mono."),
				f("audio_seconds", tNumber).d("The length of the audio."),
				f("transcript", tString).d("The words that horus read back from the audio file. Compare them with your text."),
				f("wrong_word_share", tNumber).d("The words of your text that are not in the transcript, divided by the words of your text. "+
					"0: the transcript has each word. 1: it has none. text.rules of describe_workflow gives the share that a right file can have."),
				f("words", tList(ref("SpokenWord"))).d("The time of each word of your text in the audio file: one entry for each word that "+
					"wrong_word_share counts, in the order of your text. A [tag] has no entry. The times never go back, and the last end "+
					"is at most audio_seconds. word_times of describe_workflow gives the measured error."),
				f("seconds", tNumber).d("Wall time of this call."),
				f("started_worker", tBool).d("True: this call had to start the speech worker first."),
				f("job_id", tString).null().d("The horus job id of the speech job in the stack. Null: no horus queue."),
				f("download_url", tString).null().d("The URL of the audio file in the stack. Send GET with the header Authorization: Bearer <your HORUS_API_TOKEN>, "+
					"and write the answer to a file. Null: the direct path (no stack), so path is on your machine."),
			),
			"SpokenWord": model("SpokenWord",
				f("word", tString).d("The word as your text writes it."),
				f("start", tNumber).d("Seconds from the start of the audio file to the start of the word."),
				f("end", tNumber).d("Seconds from the start of the audio file to the end of the word."),
				f("aligned", tBool).d("True: the transcript has this word at this place, and the times are those of the speech recognition model. "+
					"False: the transcript has another word or no word there, and horus calculated the times from the words around it."),
			),
		}),
		body: func(ctx context.Context, c *call) (any, error) {
			if q != nil {
				return q.speakJob(ctx, speech, c)
			}
			res, err := speech.Speak(ctx, speak.Request{
				Workflow: c.args.str("workflow"),
				Text:     c.args.str("text"),
				Voice:    c.args.strPtr("voice"),
			}, speak.Options{Report: speak.Report(c.report)})
			if err != nil {
				return nil, err
			}
			return &SpeechResult{Result: *res}, nil
		},
	}
}
