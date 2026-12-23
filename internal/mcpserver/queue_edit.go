// edit_image through the job queue of the stack (spec
// docs/specs/2026-12-22-edit-image.md; ADR 0061). The steps are those of
// generate_image (queue.go), with one step before them: the argument image is
// an upload id or a job id, and the API process finds the file of that id in
// a shared folder. The worker reads the same file and gives it to ComfyUI.
package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/hieplam/horus/internal/catalog"
	"github.com/hieplam/horus/internal/generate"
	"github.com/hieplam/horus/internal/graph"
	"github.com/hieplam/horus/internal/herr"
	"github.com/hieplam/horus/internal/jobdata"
	"github.com/hieplam/horus/internal/jobs"
)

// edit is the body of edit_image in the stack.
func (q *Queue) edit(ctx context.Context, images Images, c *call) (any, error) {
	t0 := time.Now()
	image, err := q.inputImage(ctx, c)
	if err != nil {
		return nil, err
	}
	plan, err := images.CheckEdit(generate.EditRequest{
		Workflow:    c.args.str("workflow"),
		Image:       image,
		Instruction: c.args.str("instruction"),
		Megapixels:  c.args["megapixels"],
		Seed:        c.args["seed"],
		Regions:     c.args["regions"],
	})
	if err != nil {
		return nil, err
	}
	hostOut, err := q.hostOut(plan.Path, "a PNG")
	if err != nil {
		return nil, err
	}
	fp, err := editFingerprint(c, plan)
	if err != nil {
		return nil, err
	}
	payload, err := json.Marshal(plan)
	if err != nil {
		return nil, err
	}
	resourceKey, err := workflowResourceKey(plan.Workflow)
	if err != nil {
		return nil, err
	}
	caller, err := callerOf(ctx, c)
	if err != nil {
		return nil, err
	}
	done, err := q.runJob(ctx, c, jobdata.Job{
		Tool: jobdata.ToolEdit, Workflow: plan.Workflow, Backend: jobdata.BackendComfyUI,
		ResourceKey: resourceKey, Payload: payload,
		RequestHash: fp.Hash, IdempotencyKey: fp.Key, Caller: caller,
	})
	if err != nil {
		return nil, err
	}
	if done.State != jobdata.Succeeded {
		return nil, q.endError(done)
	}
	var r generate.EditResult
	if err := json.Unmarshal(done.Result, &r); err != nil {
		return nil, herr.New("INTERNAL", "the result of the job is not a result of edit_image", map[string]any{"job_id": done.ID})
	}
	if r.BackendJobID == "" {
		r.BackendJobID = done.BackendJobID
	}
	r.JobID, r.Path = done.ID, hostOut
	r.Seconds = graph.Round1(time.Since(t0).Seconds())
	if !done.StartedAt.IsZero() {
		s := graph.Round1(done.StartedAt.Sub(done.CreatedAt).Seconds())
		r.QueueSeconds = &s
	}
	return &EditImageResult{EditResult: r, DownloadURL: downloadURL(q.downloadHost(c), done.ID)}, nil
}

// inputImage gives the file of the argument image in the stack: the file of
// an upload with that id, else the PNG of a job of generate_image or
// edit_image with that id. A value that is not an id is a file path of the
// caller, which a container cannot read: INVALID_ARGUMENT, and next_step
// names the upload route at the host of the call.
func (q *Queue) inputImage(ctx context.Context, c *call) (string, error) {
	id := c.args.str("image")
	bad := func(msg string) error {
		e := herr.New("INVALID_ARGUMENT", msg, map[string]any{"field": "image", "got": id})
		e.NextStep = "Send the bytes of the image as the body of POST " + uploadURL(q.downloadHost(c)) +
			" with the header Authorization: Bearer <your HORUS_API_TOKEN>. Then call edit_image again with image=<the id of the answer>. " +
			"For the result of an earlier generate_image or edit_image, give its job_id as image."
		return e
	}
	if !jobs.IsID(id) {
		return "", bad("in the stack, image is the id of an upload or the job_id of an earlier image: horus in a container cannot read a file path of your machine")
	}
	if p, ok := generate.FindInput(id); ok {
		return p, nil
	}
	p, err := q.Jobs.PNGPath(ctx, id, q.Paths)
	var ie *jobs.ImageError
	switch {
	case errors.As(err, &ie) && ie.Down:
		return "", herr.New("NOT_READY", ie.Why, map[string]any{"down": []string{jobdata.DependencyDB}})
	case err != nil:
		return "", bad("no upload has the id " + id + ", and " + err.Error())
	}
	return filepath.FromSlash(p), nil
}

// editFingerprint is the recipe of edit_image for the call: the instruction
// as the caller wrote it, the megapixels after the default, and the SHA-256
// of the image.
func editFingerprint(c *call, plan generate.EditPlan) (jobs.Fingerprint, error) {
	w, err := catalog.Get(plan.Workflow)
	if err != nil {
		return jobs.Fingerprint{}, err
	}
	manifest, err := os.ReadFile(filepath.Join(w.Dir, "manifest.json"))
	if err != nil {
		return jobs.Fingerprint{}, err
	}
	gp, err := w.GraphPath()
	if err != nil {
		return jobs.Fingerprint{}, err
	}
	graphFile, err := os.ReadFile(gp)
	if err != nil {
		return jobs.Fingerprint{}, err
	}
	r := jobs.EditRequest{Workflow: plan.Workflow, WorkflowRev: jobs.WorkflowRev(manifest, graphFile),
		Instruction: plan.Instruction, Megapixels: plan.Megapixels, ImageSHA256: plan.ImageSHA256,
		Regions: generate.LayoutTable(plan.Regions, plan.ImageWidth, plan.ImageHeight)}
	if s, ok := c.args["seed"]; ok && s != nil {
		seed := plan.Seed
		r.Seed = &seed
	}
	if k := c.args.strPtr("idempotency_key"); k != nil {
		r.CallerKey = *k
	}
	return jobs.EditRecipe(r)
}
