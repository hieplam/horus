package worker_test

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/hieplam/horus/internal/generate"
	"github.com/hieplam/horus/internal/graph"
	"github.com/hieplam/horus/internal/jobdata"
	"github.com/hieplam/horus/internal/worker"
)

// songComfy is the fake ComfyUI with a FLAC file of the length seconds as the
// file of each job.
type songComfy struct {
	*fakeComfy
	seconds uint64
}

func (f songComfy) View(context.Context, graph.File) ([]byte, error) {
	b := make([]byte, 4+4+34)
	copy(b, "fLaC\x80\x00\x00\x22")
	const rate = 48000
	binary.BigEndian.PutUint64(b[4+4+10:], rate<<44|f.seconds*rate)
	return b, nil
}

// TestWorkerRunsAMusicJob: the worker runs a job of generate_music in an image
// slot. A song of the asked length ends as succeeded with its file. A song of
// 2 seconds ends as failed: the job row keeps the code and the next step of
// the run, and there is no file. A payload that is no plan is INTERNAL.
func TestWorkerRunsAMusicJob(t *testing.T) {
	for _, c := range []struct {
		name    string
		seconds uint64
		payload string // "": the plan of CheckMusic
		state   jobdata.State
		code    string
		next    string
	}{
		{"a full song", 60, "", jobdata.Succeeded, "", ""},
		{"a short song", 2, "", jobdata.Failed, "GENERATION_FAILED", "Call generate_music again with no seed or with another seed"},
		{"no plan", 60, "{}", jobdata.Failed, "INTERNAL", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := setup(t, options{})
			e.gen = generate.New(songComfy{e.fake, c.seconds}, noStart{t})
			p, err := e.gen.CheckMusic(generate.MusicRequest{Workflow: "music-fast", Style: "Folk", DurationSeconds: json.Number("60")})
			if err != nil {
				t.Fatal(err)
			}
			raw, err := json.Marshal(p)
			if err != nil {
				t.Fatal(err)
			}
			if c.payload != "" {
				raw = []byte(c.payload)
			}
			j, err := e.jobs.Submit(context.Background(), jobdata.Job{Tool: jobdata.ToolMusic, Workflow: p.Workflow, Backend: worker.Backend, Payload: raw})
			if err != nil {
				t.Fatal(err)
			}
			e.start(t, e.config("w1", 1, nil))
			waitFor(t, "the end of the job", func() bool { s := e.state(t, j.ID); return s == jobdata.Succeeded || s == jobdata.Failed })
			got := e.get(t, j.ID)
			if got.State != c.state {
				t.Fatalf("state %s, want %s: %+v", got.State, c.state, got.Error)
			}
			_, statErr := os.Stat(p.Path)
			if (statErr == nil) != (c.state == jobdata.Succeeded) {
				t.Errorf("the file %s: %v", p.Path, statErr)
			}
			if c.state == jobdata.Succeeded {
				var r generate.MusicResult
				if err := json.Unmarshal(got.Result, &r); err != nil || r.DurationSeconds != 60 || r.Path != p.Path {
					t.Errorf("the result %+v, %v", r, err)
				}
				return
			}
			if got.Error == nil || got.Error.Code != c.code || !strings.HasPrefix(got.Error.NextStep, c.next) {
				t.Errorf("the error of the job: %+v, want %s and the next step %q", got.Error, c.code, c.next)
			}
		})
	}
}
