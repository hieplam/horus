// The tool edit_image (ADR 0060).
package mcpserver

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hieplam/horus/internal/generate"
)

// EditImageResult is the result of edit_image, in the key order that the
// tool shows: the result of the image service, then download_url.
type EditImageResult struct {
	generate.EditResult
	// DownloadURL is the URL of the download route for the job in the
	// stack. nil on the direct path.
	DownloadURL *string `json:"download_url"`
}

// editImage is the tool. With q (the stack), the call goes through the job
// queue (queue_edit.go). Without q, the direct path calls the image service.
func editImage(images Images, q *Queue) tool {
	return tool{
		name:  "edit_image",
		title: "Edit an image",
		description: "Edit one image by an instruction, with the given workflow of the kind image-edit. horus saves the result as a PNG " +
			"with the aspect ratio of the input, and gives no path to choose. The call waits until the image is done (often 2 to 5 " +
			"minutes; the first call after a cold start takes longer) and reports progress. The instruction is the whole caption of " +
			"the wanted result, with the edit in it: what stays, what goes and how the result looks. horus sends it to the model " +
			"exactly as written and adds nothing. The model draws the whole picture again, also the parts that the instruction " +
			"keeps, so small text can change: read instruction.rules of describe_workflow first. For text that must be right, give " +
			"regions: horus tells the model the box and the text of each one, and text_check of the result names the words that a " +
			"reader read differently. The result has the absolute path " +
			"of the PNG on the machine of horus, and download_url. The same image, instruction, megapixels and seed give the same result.",
		annotations: &mcp.ToolAnnotations{ReadOnlyHint: false, DestructiveHint: ptr(false), IdempotentHint: false, OpenWorldHint: ptr(false)},
		args: []field{
			f("workflow", tString).d("Name from list_workflows of a workflow of the kind image-edit, for example 'image-edit'."),
			f("image", tString).d("The input image, a PNG, a JPEG or a WebP file. On the direct path (download_url of a result is null): the absolute path of the file. " +
				"In the stack: the id that POST /uploads gave for the bytes of the file (the same address and the same header as download_url), " +
				"or the job_id of an earlier generate_image or edit_image, to use its PNG."),
			f("instruction", tString).d("The whole caption of the wanted result, sent to the model as written. Follow instruction.rules of describe_workflow."),
			f("megapixels", tNumber).null().d("The size of the result in megapixels (1.0 is about 1024 x 1024 pixels). " +
				"Default and limits: describe_workflow output. More megapixels keep small text better and take more time.").dflt(nil),
			f("seed", tInt).null().d("Integer for a repeatable result. Default: a random seed (returned in the result).").dflt(nil),
			f("regions", tList(tDict)).null().d("Optional. The boxes of the input image whose text must be right in the result. Each entry: " +
				"box ([x0, y0, x1, y1] in pixels of the input image), text (the text that the result must show in the box; without it, " +
				"horus reads the text in the box of the input image, when it has a reader), and description (optional, your words about " +
				"the region, for example 'printed black text'). horus adds one table of these boxes and texts after the instruction, " +
				"and nothing else. Cite the region N in the instruction as <obj_N>.").dflt(nil),
			f("idempotency_key", tString).null().d("Optional key of this request, for a later call again with the same request. " +
				"horus keeps it with the job in the stack, and makes a new image for each call. At most 200 characters.").dflt(nil),
		},
		output: envelope("EditImageResult", obj{
			"EditImageResult": model("EditImageResult",
				f("workflow", tString),
				f("path", tString).d("Absolute path of the PNG on the machine of horus. When it is not on your machine, download the PNG from download_url."),
				f("bytes", tInt),
				f("width", tInt).d("Pixels of the result."),
				f("height", tInt).d("Pixels of the result."),
				f("seed", tInt).d("Pass the same seed, image, instruction and megapixels again to get the same result."),
				f("seconds", tNumber).d("Wall time of this call."),
				f("backend_seconds", tNumber).null().d("Time the GPU spent on the job."),
				f("started_backend", tBool).d("True: this call had to start the backend first."),
				f("job_id", tString).d("The id of the job: the horus job id in the stack, else the id of the job in the backend."),
				f("backend_job_id", tString).d("The id of the job in the backend (ComfyUI)."),
				f("queue_seconds", tNumber).null().d("Time the job waited in the horus queue before its run. Null: no horus queue."),
				f("megapixels", tNumber).d("The megapixels of this call."),
				f("text_check", tDict).null().d("With regions and a reader: reader (its name), regions (for each one box, text: the text of the region, "+
					"read: the text that the reader read in that box of the result, and differ: the pairs want and got of the words that differ), "+
					"words and words_that_differ. horus gives no verdict: read the pairs, and look at the PNG. Null: no regions, or no reader."),
				f("text_check_note", tString).null().d("Why text_check is null for a call with regions."),
				f("download_url", tString).null().d("The URL of the PNG in the stack. Send GET with the header Authorization: Bearer <your HORUS_API_TOKEN>, "+
					"and write the answer to a file. Null: the direct path (no stack), so path is on your machine."),
			),
		}),
		body: func(ctx context.Context, c *call) (any, error) {
			if q != nil {
				return q.edit(ctx, images, c)
			}
			res, err := images.Edit(ctx, generate.EditRequest{
				Workflow:    c.args.str("workflow"),
				Image:       c.args.str("image"),
				Instruction: c.args.str("instruction"),
				Megapixels:  c.args["megapixels"],
				Seed:        c.args["seed"],
				Regions:     c.args["regions"],
			}, generate.Options{Report: generate.Report(c.report)})
			if err != nil {
				return nil, err
			}
			return &EditImageResult{EditResult: *res}, nil
		},
	}
}
