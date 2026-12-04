package webui

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/hieplam/horus/internal/brokertest"
	"github.com/hieplam/horus/internal/jobdata"
	"github.com/hieplam/horus/internal/jobs"
	"github.com/hieplam/horus/internal/settings"
)

// runJobOf gives the HTML of the block of the running job id in the panel
// "Running", up to the next block or the end of the panel.
func runJobOf(html, id string) string {
	panel := partOf(html, "panel-running")
	i := strings.Index(panel, `<div class="run-job" data-job="`+id+`"`)
	if i < 0 {
		return ""
	}
	rest := panel[i:]
	if j := strings.Index(rest[1:], `<div class="run-job"`); j >= 0 {
		return rest[:j+1]
	}
	return rest
}

// speechPageJob is one job of TestSpeechJobsOnThePage.
type speechPageJob struct {
	n                          byte
	tool                       string
	state                      jobdata.State
	created, started, finished time.Time
	payload, result            string
	progress                   *jobdata.Progress
	caller                     string
}

// insertJob inserts the job j into the store and gives its id.
func insertJob(t *testing.T, store *brokertest.Store, j speechPageJob) string {
	t.Helper()
	id, err := jobs.NewID(j.created, strings.NewReader(strings.Repeat(string(rune(j.n)), 10)))
	if err != nil {
		t.Fatal(err)
	}
	backend, workflow := jobdata.BackendComfyUI, "it-illustration"
	if j.tool == jobdata.ToolSpeech {
		backend, workflow = jobdata.BackendSpeech, "vi-speech"
	}
	row := jobdata.Job{ID: id, Tool: j.tool, Workflow: workflow, Backend: backend, WorkQueue: jobs.WorkQueue(backend),
		Payload: json.RawMessage(j.payload), State: j.state, CreatedAt: j.created, StartedAt: j.started, FinishedAt: j.finished,
		WaiterSeenAt: j.created, Deadline: j.created.Add(jobs.DefaultQueueTimeout), Progress: j.progress, Caller: j.caller}
	if !j.started.IsZero() {
		row.Attempt = 1
	}
	if j.result != "" {
		row.Result = json.RawMessage(j.result)
	}
	if err := store.Insert(context.Background(), row); err != nil {
		t.Fatal(err)
	}
	return id
}

// TestSpeechJobsOnThePage (the goal row speech-in-stack, issue #313): the
// page shows a speech job as it shows an image job. One image job and one
// speech job run, one image job and one speech job wait, and two speech jobs
// ended with a WAV file and an MP3 file.
//
//   - The panel "Running" shows the text of the speech job in the place of
//     the subject, no step bar for it, and the run text that the worker
//     wrote ("speaking, 3 s") in its line. The image job keeps its bar.
//   - The panel "Queue" shows the text of the queued speech job, its place in
//     the work queue jobs.speech, and its start from the speech slots and
//     the run time of the speech jobs.
//   - The panel "Recent" shows WAV and MP3, with the host path of each file.
//   - The panel "Worker" shows both counts of slots, and the tile and the
//     panel "Running" count both.
//
// The test prints one line with the count of panels that show the speech job
// right (the ratchet of #313).
func TestSpeechJobsOnThePage(t *testing.T) {
	now := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	store := brokertest.NewStore()
	const (
		say   = "Xin chào, đây là bản tin buổi sáng."
		later = "Hôm nay trời nắng đẹp."
	)
	speechPayload := func(text, path string) string {
		b, _ := json.Marshal(map[string]any{"workflow": "vi-speech", "text": text, "voice": "Hải Đăng", "format": "wav", "path": path})
		return string(b)
	}
	imagePayload := `{"workflow":"it-illustration","subject":"A flat vector illustration of a message queue","width":1024,"height":1024,"path":"/shared/outputs/it-illustration/x.png"}`
	// Two speech jobs that ended: each ran 20 s, so a speech job runs 20 s
	// on average. No image job succeeded: the estimate of an image job uses
	// the default run time.
	wav := insertJob(t, store, speechPageJob{n: 1, tool: jobdata.ToolSpeech, state: jobdata.Succeeded,
		created: now.Add(-10 * time.Minute), started: now.Add(-10*time.Minute + time.Second), finished: now.Add(-10*time.Minute + 21*time.Second),
		payload: speechPayload(say, "/shared/outputs/vi-speech/a.wav"),
		result:  `{"workflow":"vi-speech","path":"/shared/outputs/vi-speech/a.wav","format":"wav","transcript":"Xin chào"}`})
	mp3 := insertJob(t, store, speechPageJob{n: 2, tool: jobdata.ToolSpeech, state: jobdata.Succeeded,
		created: now.Add(-8 * time.Minute), started: now.Add(-8*time.Minute + time.Second), finished: now.Add(-8*time.Minute + 21*time.Second),
		payload: speechPayload(say, "/shared/outputs/vi-speech/b.mp3"),
		result:  `{"workflow":"vi-speech","path":"/shared/outputs/vi-speech/b.mp3","format":"mp3","transcript":"Xin chào"}`})
	image := insertJob(t, store, speechPageJob{n: 3, tool: jobdata.ToolImage, state: jobdata.Running,
		created: now.Add(-151 * time.Second), started: now.Add(-151 * time.Second), payload: imagePayload,
		progress: &jobdata.Progress{Value: 9, Total: 15, Message: "rendering, step 9 of 15, 151 s"}, caller: "Claude Code · folder horus"})
	speech := insertJob(t, store, speechPageJob{n: 4, tool: jobdata.ToolSpeech, state: jobdata.Running,
		created: now.Add(-4 * time.Second), started: now.Add(-3 * time.Second), payload: speechPayload(say, "/shared/outputs/vi-speech/c.wav"),
		progress: &jobdata.Progress{Value: 3, Message: "speaking, 3 s"}, caller: "Claude Code · folder blog"})
	insertJob(t, store, speechPageJob{n: 5, tool: jobdata.ToolImage, state: jobdata.Queued, created: now.Add(-30 * time.Second),
		payload: imagePayload, caller: "Codex · folder docs"})
	queued := insertJob(t, store, speechPageJob{n: 6, tool: jobdata.ToolSpeech, state: jobdata.Queued, created: now.Add(-5 * time.Second),
		payload: speechPayload(later, "/shared/outputs/vi-speech/d.wav"), caller: "Codex · folder podcast"})
	if err := store.Heartbeat(context.Background(), jobdata.Worker{ID: "w", Slots: 1, StartedAt: now.Add(-time.Hour)}); err != nil {
		t.Fatal(err)
	}
	s := settingsOf()
	s.Paths = jobs.PathsOf([]settings.SharedDir{{Host: `C:\Users\you\horus\outputs`, Container: "/shared/outputs"}}, "windows")
	h := stackHandler(t, store, s, now)
	_, html := send(t, h, "GET", "127.0.0.1:8190", "/?tz=UTC")

	right := 0
	check := func(panel string, ok bool, format string, args ...any) bool {
		t.Helper()
		if !ok {
			t.Errorf("the panel "+panel+": "+format, args...)
		}
		return ok
	}

	// The panel "Running".
	sb, ib := runJobOf(html, speech), runJobOf(html, image)
	ok := check("Running", sb != "", "no block of the running speech job %s", speech)
	ok = check("Running", !strings.Contains(sb, `class="bar-outer"`), "the speech job has a step bar:\n%s", sb) && ok
	ok = check("Running", strings.Contains(ib, `class="bar-outer"`) && strings.Contains(ib, `style="width:60%"`),
		"the image job has no step bar of 60%%:\n%s", ib) && ok
	ok = check("Running", strings.Contains(sb, `title="`+say+`"`), "the speech job has no hover text with its text %q:\n%s", say, sb) && ok
	for _, w := range []string{"vi-speech job " + speech[len(speech)-8:] + " · Claude Code · folder blog " + say,
		"speaking, 3 s · running 3 s · waited 1 s run limit in 29 min"} {
		ok = check("Running", strings.Contains(text(sb), w), "the block of the speech job:\n got  %q\n want it to contain %q", text(sb), w) && ok
	}
	ok = check("Running", strings.Contains(sb, "A speech job has no steps"), "the line of the speech job has no hover text that says why it has no bar:\n%s", sb) && ok
	ok = check("Running", strings.Contains(text(partOf(html, "panel-running")), "Running image: slot 1 of 1 · speech: slot 1 of 1"),
		"the note of the slots: %q", text(partOf(html, "panel-running"))) && ok
	if ok {
		right++
	}

	// The panel "Queue": the place and the start of the speech job count the
	// work queue jobs.speech only. The speech slot is free in 17 s (20 s of
	// run time, 3 s ran), rounded to 10 s: 0:20.
	row := rowOf(html, queued)
	want := "1 vi-speech Codex · folder podcast " + later + " 0:05 0:20"
	ok = check("Queue", text(row) == want, "the row of the speech job:\n got  %q\n want %q", text(row), want)
	ok = check("Queue", strings.Contains(row, `title="`+later+`"`), "the text of the speech job has no hover text:\n%s", row) && ok
	ok = check("Queue", strings.Contains(row, `title="Place 1 of 1 in the work queue jobs.speech`), "the place has no hover text:\n%s", row) && ok
	if ok {
		right++
	}

	// The panel "Recent": the format of the audio file and its host path.
	ok = true
	for _, c := range []struct{ id, pill, cell, path string }{
		{wav, "WAV", `…\outputs\vi-speech\a.wav`, `C:\Users\you\horus\outputs\vi-speech\a.wav`},
		{mp3, "MP3", `…\outputs\vi-speech\b.mp3`, `C:\Users\you\horus\outputs\vi-speech\b.mp3`},
	} {
		row := rowOf(html, c.id)
		ok = check("Recent", strings.Contains(text(row), "vi-speech "+c.pill+" "+c.cell),
			"the row of the speech job:\n got  %q\n want it to contain %q", text(row), "vi-speech "+c.pill+" "+c.cell) && ok
		ok = check("Recent", strings.Contains(row, `<span class="mono" title="`+c.path+`">`), "the row has no hover text with the host path %s:\n%s", c.path, row) && ok
		ok = check("Recent", strings.Contains(row, `title="The job made an audio file in the format `+c.pill), "the pill %s has no hover text:\n%s", c.pill, row) && ok
	}
	if ok {
		right++
	}
	t.Logf("speech-ui: %d of 3 panels show the speech job right (Running, Queue, Recent)", right)

	// The panel "Worker" and the tile: both counts of slots. Without the
	// setting, HORUS_SPEECH_CONCURRENCY is 1, as in horus worker.
	worker := text(partOf(html, "panel-worker"))
	if w := "Slots 1 ( HORUS_WORKER_CONCURRENCY ) for image jobs 1 ( HORUS_SPEECH_CONCURRENCY ) for speech jobs"; !strings.Contains(worker, w) {
		t.Errorf("the panel Worker:\n got  %q\n want it to contain %q", worker, w)
	}
	if w := "Broker Postgres · work queue jobs.comfyui · 0 messages work queue jobs.speech · 0 messages"; !strings.Contains(worker, w) {
		t.Errorf("the panel Worker:\n got  %q\n want it to contain %q", worker, w)
	}
	if got := text(partOf(html, "tile-running")); !strings.Contains(got, "> 2 / 2 running / slots") {
		t.Errorf("the tile running: %q, want %q", got, "2 / 2 running / slots")
	}
	if tile := partOf(html, "tile-running"); !strings.Contains(tile, "1 for image jobs (HORUS_WORKER_CONCURRENCY) and 1 for speech jobs (HORUS_SPEECH_CONCURRENCY)") {
		t.Errorf("the hover text of the tile running does not name both counts of slots:\n%s", tile)
	}
}
