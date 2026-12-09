// generate_speech through the job queue of the stack (spec
// docs/specs/2026-12-04-speech-in-the-stack.md, "The speech job"; ADR 0047
// and ADR 0048). With HORUS_DATABASE_URL, the API process never starts a
// speech worker:
//
//  1. It checks the arguments with speak.Check: the plan of the speech job.
//     The file goes to the output folder, which is in a shared folder (Paths).
//  2. It computes the request fingerprint of generate_speech
//     (jobs.SpeechRecipe). The key is NULL: the dedupe is off.
//  3. It submits the speech job to the work queue jobs.speech, and waits for
//     it with the progress text of the queue and then of the run (runJob).
//     A cancel of the call cancels the job.
//  4. It gives the result of the job with the host path, job_id and
//     download_url, or the error of the job.
package mcpserver

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"github.com/hieplam/horus/internal/catalog"
	"github.com/hieplam/horus/internal/graph"
	"github.com/hieplam/horus/internal/herr"
	"github.com/hieplam/horus/internal/jobdata"
	"github.com/hieplam/horus/internal/jobs"
	"github.com/hieplam/horus/internal/speak"
)

// audioFile names the output of generate_speech in an error.
const audioFile = "an audio file"

// speakJob is the body of generate_speech in the stack.
func (q *Queue) speakJob(ctx context.Context, speech Speech, c *call) (any, error) {
	t0 := time.Now()
	req := speak.Request{
		Workflow: c.args.str("workflow"),
		Text:     c.args.str("text"),
		Voice:    c.args.strPtr("voice"),
	}
	plan, err := speech.Check(req)
	if err != nil {
		return nil, err
	}
	hostOut, err := q.hostOut(plan.Path, audioFile)
	if err != nil {
		return nil, err
	}
	fp, err := speechFingerprint(plan)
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
		Tool: jobdata.ToolSpeech, Workflow: plan.Workflow, Backend: jobdata.BackendSpeech,
		ResourceKey: resourceKey, Payload: payload,
		RequestHash: fp.Hash, IdempotencyKey: fp.Key, Caller: caller,
	})
	if err != nil {
		return nil, err
	}
	return q.speechResult(done, hostOut, q.downloadHost(c), t0)
}

// speechFingerprint is the recipe of generate_speech for the plan: the text
// as the caller wrote it, and the voice after the default.
func speechFingerprint(plan speak.Plan) (jobs.Fingerprint, error) {
	w, err := catalog.Get(plan.Workflow)
	if err != nil {
		return jobs.Fingerprint{}, err
	}
	manifest, err := os.ReadFile(filepath.Join(w.Dir, "manifest.json"))
	if err != nil {
		return jobs.Fingerprint{}, err
	}
	return jobs.SpeechRecipe(jobs.SpeechRequest{
		Workflow: plan.Workflow, WorkflowRev: jobs.WorkflowRev(manifest, nil),
		Text: plan.Text, Voice: plan.Voice,
	})
}

// speechResult gives the result of the speech job that ended, with the host
// path of the audio file, the horus job id and download_url at host, or the
// error of the job. seconds is the wall time of the call.
func (q *Queue) speechResult(j jobdata.Job, path, host string, t0 time.Time) (any, error) {
	if j.State != jobdata.Succeeded {
		return nil, q.endError(j)
	}
	var r speak.Result
	if err := json.Unmarshal(j.Result, &r); err != nil {
		return nil, herr.New("INTERNAL", "the result of the job is not a result of generate_speech", map[string]any{"job_id": j.ID})
	}
	r.Path = path
	if r.Words == nil { // a job of a horus worker that gave no word times
		r.Words = []speak.Word{}
	}
	r.Seconds = graph.Round1(time.Since(t0).Seconds())
	id := j.ID
	return &SpeechResult{Result: r, JobID: &id, DownloadURL: downloadURL(host, j.ID)}, nil
}
