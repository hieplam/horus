// The tool generate_music (ADR 0066).
package mcpserver

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hieplam/horus/internal/generate"
)

// GenerateMusicResult is the result of generate_music, in the key order that
// the tool shows: the result of the service, then download_url.
type GenerateMusicResult struct {
	generate.MusicResult
	// DownloadURL is the URL of the download route for the job in the
	// stack. nil on the direct path.
	DownloadURL *string `json:"download_url"`
}

// generateMusic is the tool. With q (the stack), the call goes through the job
// queue (queue_music.go). Without q, the direct path calls the image service.
func generateMusic(images Images, q *Queue) tool {
	return tool{
		name:  "generate_music",
		title: "Generate music",
		description: "Make one song or one piece of music with the given workflow of the kind music, from a style, a theme and lyrics. " +
			"horus saves the result as a FLAC file, and gives no path to choose. The call waits until the file is done (typical_seconds " +
			"of the workflow; the first call after a cold start takes longer) and reports progress. horus sends the style, the theme and " +
			"the lyrics to the model exactly as written and adds no style: read the rules and the examples of describe_workflow first. " +
			"With no lyrics, the music has no voice. A call over a limit is refused before any work, and horus never cuts a value to " +
			"make it fit. A song that ends before 80 % of duration_seconds is the error GENERATION_FAILED: call again. The result has the " +
			"absolute path of the file on the machine of horus, and download_url: when path is not on your machine, download the file from " +
			"download_url with the header Authorization: Bearer <your HORUS_API_TOKEN>. You cannot listen to the file, so horus gives no verdict on the music: " +
			"the user listens and judges.",
		annotations: &mcp.ToolAnnotations{ReadOnlyHint: false, DestructiveHint: ptr(false), IdempotentHint: false, OpenWorldHint: ptr(false)},
		args: []field{
			f("workflow", tString).d("Name from list_workflows of a workflow of the kind music, for example 'music-fast'."),
			f("style", tString).d("Your words for the sound: the genre, the instruments, the voice and the mix. Follow style.rules of describe_workflow."),
			f("theme", tString).null().d("Optional. Your words for the mood and the story, for example 'a hopeful morning on a river harbour'. Follow theme.rules.").dflt(nil),
			f("lyrics", tString).null().d("Optional. The words of the song, with section tags such as [Verse] and [Chorus], each on its own line. " +
				"Follow lyrics.rules. Without lyrics, the music has no voice.").dflt(nil),
			f("duration_seconds", tNumber).null().d("The length of the song. Default and limits: output of describe_workflow.").dflt(nil),
			f("language", tString).null().d("The language of the lyrics, one of languages of describe_workflow. A workflow with no languages refuses it: " +
				"its model reads the language from the lyrics.").dflt(nil),
			f("bpm", tInt).null().d("The tempo in beats for each minute. Limits and default: bpm of describe_workflow.").dflt(nil),
			f("key", tString).null().d("The musical key, one of keys of describe_workflow, for example 'G major'.").dflt(nil),
			f("seed", tInt).null().d("Integer for a repeatable result. Default: a random seed (returned in the result).").dflt(nil),
			f("idempotency_key", tString).null().d("Optional key of this request, for a later call again with the same request. " +
				"horus keeps it with the job in the stack, and makes a new song for each call. At most 200 characters.").dflt(nil),
		},
		output: envelope("GenerateMusicResult", obj{
			"GenerateMusicResult": model("GenerateMusicResult",
				f("workflow", tString),
				f("path", tString).d("Absolute path of the FLAC file on the machine of horus. When it is not on your machine, download the file from download_url."),
				f("bytes", tInt),
				f("duration_seconds", tNumber).d("The length of the file, read from its header."),
				f("requested_seconds", tNumber).d("The length that the model got: duration_seconds of the call, or the default of the workflow."),
				f("language", tString).null().d("The language that the model got. Null: the workflow takes none."),
				f("bpm", tInt).null().d("The tempo that the model got. Null: the call gave none, and the model chose it."),
				f("key", tString).null().d("The key that the model got. Null: the call gave none, and the model chose it."),
				f("seed", tInt).d("Pass the same seed and the same arguments again to get the same song."),
				f("seconds", tNumber).d("Wall time of this call."),
				f("backend_seconds", tNumber).null().d("Time the GPU spent on the job."),
				f("started_backend", tBool).d("True: this call had to start the backend first."),
				f("job_id", tString).d("The id of the job: the horus job id in the stack, else the id of the job in the backend."),
				f("backend_job_id", tString).d("The id of the job in the backend (ComfyUI)."),
				f("queue_seconds", tNumber).null().d("Time the job waited in the horus queue before its run. Null: no horus queue."),
				f("download_url", tString).null().d("The URL of the FLAC file in the stack. Send GET with the header Authorization: Bearer <your HORUS_API_TOKEN>, "+
					"and write the answer to a file. Null: the direct path (no stack), so path is on your machine."),
			),
		}),
		body: func(ctx context.Context, c *call) (any, error) {
			r := generate.MusicRequest{
				Workflow:        c.args.str("workflow"),
				Style:           c.args.str("style"),
				Theme:           c.args.str("theme"),
				Lyrics:          c.args.str("lyrics"),
				DurationSeconds: c.args["duration_seconds"],
				Language:        c.args.strPtr("language"),
				BPM:             c.args["bpm"],
				Key:             c.args.strPtr("key"),
				Seed:            c.args["seed"],
			}
			if q != nil {
				return q.music(ctx, images, r, c)
			}
			res, err := images.Music(ctx, r, generate.Options{Report: generate.Report(c.report)})
			if err != nil {
				return nil, err
			}
			return &GenerateMusicResult{MusicResult: *res}, nil
		},
	}
}
