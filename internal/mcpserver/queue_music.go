// generate_music through the job queue of the stack (spec
// docs/specs/2026-12-25-generate-music.md; ADR 0066 and ADR 0068). The steps
// are those of generate_image (queue.go): the API process checks the
// arguments, and a refused call makes no job. The worker runs the song in an
// image slot, because it runs on ComfyUI.
package mcpserver

import (
	"context"
	"encoding/json"
	"time"

	"github.com/hieplam/horus/internal/generate"
	"github.com/hieplam/horus/internal/graph"
	"github.com/hieplam/horus/internal/herr"
	"github.com/hieplam/horus/internal/jobdata"
	"github.com/hieplam/horus/internal/jobs"
)

// music is the body of generate_music in the stack, for the request r of the
// call c.
func (q *Queue) music(ctx context.Context, images Images, r generate.MusicRequest, c *call) (any, error) {
	t0 := time.Now()
	plan, err := images.CheckMusic(r)
	if err != nil {
		return nil, err
	}
	hostOut, err := q.hostOut(plan.Path, audioFile)
	if err != nil {
		return nil, err
	}
	fp, err := musicFingerprint(c, plan)
	if err != nil {
		return nil, err
	}
	done, err := q.runPlan(ctx, c, jobdata.Job{Tool: jobdata.ToolMusic, Workflow: plan.Workflow, Backend: jobdata.BackendComfyUI}, plan, fp)
	if err != nil {
		return nil, err
	}
	if done.State != jobdata.Succeeded {
		return nil, generate.MusicError(q.endError(done))
	}
	var res generate.MusicResult
	if err := json.Unmarshal(done.Result, &res); err != nil {
		return nil, herr.New("INTERNAL", "the result of the job is not a result of generate_music", map[string]any{"job_id": done.ID})
	}
	if res.BackendJobID == "" {
		res.BackendJobID = done.BackendJobID
	}
	res.JobID, res.Path = done.ID, hostOut
	res.Seconds = graph.Round1(time.Since(t0).Seconds())
	res.QueueSeconds = queueSeconds(done)
	return &GenerateMusicResult{MusicResult: res, DownloadURL: downloadURL(q.downloadHost(c), done.ID)}, nil
}

// musicFingerprint is the recipe of generate_music for the call: the texts as
// the caller wrote them, and each other value after the defaults.
func musicFingerprint(c *call, plan generate.MusicPlan) (jobs.Fingerprint, error) {
	rev, err := revisionOf(plan.Workflow)
	if err != nil {
		return jobs.Fingerprint{}, err
	}
	r := jobs.MusicRequest{Workflow: plan.Workflow, WorkflowRev: rev,
		Style: plan.Style, Theme: plan.Theme, Lyrics: plan.Lyrics, DurationSeconds: plan.DurationSeconds,
		Language: plan.Language, BPM: plan.BPM, Key: plan.Key}
	if s, ok := c.args["seed"]; ok && s != nil {
		r.Seed = &plan.Seed
	}
	if k := c.args.strPtr("idempotency_key"); k != nil {
		r.CallerKey = *k
	}
	return jobs.MusicRecipe(r)
}
