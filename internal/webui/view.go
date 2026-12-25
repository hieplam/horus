package webui

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/hieplam/horus/internal/catalog"
	"github.com/hieplam/horus/internal/generate"
	"github.com/hieplam/horus/internal/jobdata"
	"github.com/hieplam/horus/internal/jobs"
	"github.com/hieplam/horus/internal/speak"
)

// View is what the Horus UI shows: the page renders it, and GET /api/summary
// gives it as JSON. Build makes it from the reads of one request.
type View struct {
	At    time.Time         `json:"at"`
	Ready jobdata.Readiness `json:"ready"`
	// Zone is the time zone of the clock times of the page and of "today":
	// the IANA name that the browser gave (ZoneFrom "browser"), else the
	// offset of the process of horus api, for example UTC (ZoneFrom
	// "horus api"). TodayFrom is 00:00 of the day of At in that zone: the
	// counts of today start there.
	Zone      string    `json:"zone"`
	ZoneFrom  string    `json:"zone_from"`
	TodayFrom time.Time `json:"today_from"`
	// Pills are the readiness strip: the count, then the 4 dependencies.
	Pills []Pill `json:"-"`

	// The counts of the 5 tiles. Waiting, Running, SucceededToday and
	// FailedToday are the counts of the job store, for image jobs and speech
	// jobs together. Slots are the image slots (HORUS_WORKER_CONCURRENCY) and
	// SpeechSlots the speech slots (HORUS_SPEECH_CONCURRENCY): the tile
	// "running" shows the sum.
	Waiting        int `json:"waiting"`
	Running        int `json:"running"`
	Slots          int `json:"slots"`
	SpeechSlots    int `json:"speech_slots"`
	SucceededToday int `json:"succeeded_today"`
	FailedToday    int `json:"failed_today"`
	WorkflowCount  int `json:"workflow_count"`
	Installed      int `json:"installed"`
	SameKeyToday   int `json:"same_key_today"`

	RunningJobs []RunningRow  `json:"running_jobs"` // oldest start first
	Queue       []QueueRow    `json:"queue"`        // oldest first
	Recent      []RecentRow   `json:"recent"`       // the last 10 ended jobs, newest first
	Worker      WorkerView    `json:"worker"`
	Workflows   []WorkflowRow `json:"workflows"`

	// Errors are the reads that failed: the page shows them, and the counts
	// of a failed read are 0.
	Errors []string `json:"errors"`

	// The texts of the page. DayText ends the hover text of a count of
	// today: it names the time zone of 00:00. AllSlots is the sum of the
	// image slots and the speech slots, and SlotTitle its hover text.
	AllSlots     int    `json:"-"`
	SlotText     string `json:"-"`
	SlotTitle    string `json:"-"`
	WorkflowText string `json:"-"`
	DayText      string `json:"-"`
}

// Zone is the time zone of one request of the page.
type Zone struct {
	Loc *time.Location
	// Name is the IANA name that the browser gave, else the offset of the
	// process of horus api: UTC, UTC+7 or UTC-3:30.
	Name string
	// FromBrowser tells that the browser gave the zone. Else the page puts
	// Name next to each clock time, because the person who looks at the page
	// can be in another zone.
	FromBrowser bool
}

// processZone is the zone of the process of horus api: the location of now.
func processZone(now time.Time) Zone {
	_, off := now.Zone()
	name := "UTC"
	if off != 0 {
		sign := '+'
		if off < 0 {
			sign, off = '-', -off
		}
		name = fmt.Sprintf("UTC%c%d", sign, off/3600)
		if m := off % 3600 / 60; m != 0 {
			name += fmt.Sprintf(":%02d", m)
		}
	}
	return Zone{Loc: now.Location(), Name: name}
}

// label is the text after each clock time: nothing in the zone of the
// browser, else the name of the zone of the process.
func (z Zone) label() string {
	if z.FromBrowser {
		return ""
	}
	return z.Name
}

// midnight is 00:00 of the day of now, in the zone of now.
func midnight(now time.Time) time.Time {
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
}

// Pill is one pill of the readiness strip.
type Pill struct {
	Text, Class, Title string
}

// RunningRow is one running job.
type RunningRow struct {
	ID       string `json:"id"`
	Workflow string `json:"workflow"`
	Caller   string `json:"caller"`
	// Subject is the subject of an image job, the text of a speech job, or
	// the style of a music job.
	Subject string `json:"subject"`
	// Step and Steps: the step of the sampler node that ComfyUI reports,
	// and the total. Both are 0 while ComfyUI reports no step, and for a
	// speech job.
	Step  float64 `json:"step"`
	Steps float64 `json:"steps"`
	// RunSeconds is the time since the start, WaitedSeconds the time in the
	// queue before the start.
	RunSeconds    int `json:"run_seconds"`
	WaitedSeconds int `json:"waited_seconds"`

	// Bar: the row shows the bar of the steps. A speech job has no steps,
	// so its row has no bar, and LineTitle says why.
	Bar                                                bool   `json:"-"`
	ShortID, Percent, BarTitle, Line, LineTitle, Limit string `json:"-"`
}

// QueueRow is one queued job.
type QueueRow struct {
	// Position is the place of the job in its work queue: jobs.comfyui for an
	// image job, jobs.speech for a speech job. The progress text of the call
	// gives the same place.
	Position int    `json:"position"`
	ID       string `json:"id"`
	Workflow string `json:"workflow"`
	Caller   string `json:"caller"`
	// Subject is the subject of an image job, or the text of a speech job.
	Subject       string `json:"subject"`
	WaitedSeconds int    `json:"waited_seconds"`
	// StartInSeconds is the estimated start, rounded to 10 s.
	StartInSeconds int `json:"start_in_seconds"`

	Waited, StartIn, PlaceTitle string `json:"-"`
}

// RecentRow is one ended job.
type RecentRow struct {
	ID       string        `json:"id"`
	State    jobdata.State `json:"state"`
	Workflow string        `json:"workflow"`
	// Path is the path of the file of a succeeded job (the PNG of an image
	// job, the audio file of a speech job or a music job), on the machine of the owner: the
	// host path of a container path in a shared folder.
	Path         string    `json:"path,omitempty"`
	FinishedAt   time.Time `json:"finished_at"`
	QueueSeconds int       `json:"queue_seconds"`
	// RunSeconds is -1 for a job that never started.
	RunSeconds int `json:"run_seconds"`

	Ended, Pill, PillClass, PillTitle, Detail, DetailTitle, Queue, Run string `json:"-"`
	DetailMono                                                         bool   `json:"-"`
}

// WorkerView is the panel "worker".
type WorkerView struct {
	ID    string `json:"id"`
	Up    bool   `json:"up"`
	Slots int    `json:"slots"`
	// SpeechSlots is HORUS_SPEECH_CONCURRENCY.
	SpeechSlots int `json:"speech_slots"`
	// Messages and SpeechMessages are the messages of the work queues
	// jobs.comfyui and jobs.speech that wait for a delivery.
	Messages       int `json:"messages"`
	SpeechMessages int `json:"speech_messages"`

	State, Models, Broker, SpeechBroker, JobStore, ComfyUI, SameKey string `json:"-"`
}

// WorkflowRow is one workflow that list_workflows shows to agents.
type WorkflowRow struct {
	Name         string `json:"name"`
	Kind         string `json:"kind"`
	InstallState string `json:"install_state"`
	// Today is the count of its jobs that ended as succeeded or failed since
	// 00:00 (View.TodayFrom).
	Today int `json:"today"`

	Backend, Pill, PillClass, PillTitle string `json:"-"`
}

// Flow is one workflow and its install state, as list_workflows gives them.
type Flow struct {
	Name, Kind, InstallState string
}

// Reads are the results of the reads of one request.
type Reads struct {
	Ready      jobdata.Readiness
	Summary    jobdata.Summary
	SummaryErr error
	// Depth and SpeechDepth are the messages of the work queues jobs.comfyui
	// and jobs.speech.
	Depth          int
	DepthErr       error
	SpeechDepth    int
	SpeechDepthErr error
	Flows          []Flow
	FlowsErr       error
	// ComfyVersion is the version that ComfyUI reports, or "".
	ComfyVersion string
	// Zone is the time zone of the request (ZoneOf). The summary counts
	// "today" from 00:00 of that zone. Without a location, the zone is the
	// zone of the process: the location of the time now of Build.
	Zone Zone
}

// Settings are the settings that the page shows.
type Settings struct {
	// DatabaseURL is HORUS_DATABASE_URL. The page shows its host and its
	// database, and never its password.
	DatabaseURL string
	// ComfyURL is HORUS_COMFYUI_URL.
	ComfyURL string
	// Slots is HORUS_WORKER_CONCURRENCY: the page uses it before the worker
	// writes its row.
	Slots int
	// SpeechSlots is HORUS_SPEECH_CONCURRENCY. The worker row holds no count
	// of speech slots, so the page always uses this setting of horus api.
	// compose.yaml gives the same value to horus-api and horus-worker. 0
	// means the default, 1.
	SpeechSlots int
	// RunLimit is HORUS_GENERATE_TIMEOUT.
	RunLimit time.Duration
	// Broker is the name of the broker, for example Postgres.
	Broker string
	// Paths are the shared folders of the stack (HORUS_SHARED_DIRS). The
	// page shows the host path of a PNG whose job row holds a container
	// path. Without a shared folder, the page shows the path of the row.
	Paths jobs.Paths
}

// Backend is the backend of the jobs of generate_image.
const Backend = "comfyui"

// speechQueue is the work queue of the jobs of generate_speech.
var speechQueue = jobs.WorkQueue(jobdata.BackendSpeech)

// pillOrder is the order of the dependencies in the readiness strip, with
// their names on the page.
var pillOrder = []struct{ dep, name string }{
	{jobdata.DependencyDB, "horus-db"},
	{jobdata.DependencyWorker, "horus-worker"},
	{jobdata.DependencyAPI, "horus-api"},
	{jobdata.DependencyComfyUI, "ComfyUI"},
}

// Build makes the view from the reads at the time now. It is a pure
// function: the page, the JSON and the tests use it. Each clock time of the
// view is in the zone of the reads.
func Build(r Reads, s Settings, now time.Time) View {
	red := redactor(s.DatabaseURL)
	zone := r.Zone
	if zone.Loc == nil {
		zone = processZone(now)
	}
	now = now.In(zone.Loc)
	label := zone.label()
	v := View{At: now, Ready: r.Ready, Errors: []string{}, Zone: zone.Name, ZoneFrom: "browser", TodayFrom: midnight(now),
		RunningJobs: []RunningRow{}, Queue: []QueueRow{}, Recent: []RecentRow{}, Workflows: []WorkflowRow{}}
	v.DayText = "00:00 of the time zone " + zone.Name + " of this browser"
	if !zone.FromBrowser {
		v.ZoneFrom = "horus api"
		v.DayText = "00:00 " + zone.Name + ", the time zone of horus api: the browser gave no time zone that horus knows"
	}
	v.Ready.Checks = append([]jobdata.CheckResult{}, r.Ready.Checks...)
	for i := range v.Ready.Checks {
		v.Ready.Checks[i].Detail = red(v.Ready.Checks[i].Detail)
	}
	v.Pills = pills(v.Ready)

	sum := r.Summary
	if r.SummaryErr != nil {
		v.Errors = append(v.Errors, red("the job store: "+r.SummaryErr.Error()))
		sum = jobdata.Summary{}
	}
	v.Waiting, v.Running = sum.Queued, sum.Running
	v.SucceededToday, v.FailedToday, v.SameKeyToday = sum.SucceededToday, sum.FailedToday, sum.SameKeyToday
	v.Slots = s.Slots
	if sum.Worker != nil && sum.Worker.Slots > 0 {
		v.Slots = sum.Worker.Slots
	}
	if v.Slots < 1 {
		v.Slots = 1
	}
	v.SpeechSlots = max(s.SpeechSlots, 1)
	v.AllSlots = v.Slots + v.SpeechSlots
	v.SlotTitle = fmt.Sprintf("Jobs in the state running, and the slots: %d for image jobs (HORUS_WORKER_CONCURRENCY) and %d for speech jobs (HORUS_SPEECH_CONCURRENCY)",
		v.Slots, v.SpeechSlots)
	speechRunning := 0
	for _, j := range sum.RunningJobs {
		if j.WorkQueue == speechQueue {
			speechRunning++
		}
		v.RunningJobs = append(v.RunningJobs, runningRow(j, s.RunLimit, now))
	}
	v.SlotText = "image: " + slotText(len(sum.RunningJobs)-speechRunning, v.Slots) + " · speech: " + slotText(speechRunning, v.SpeechSlots)

	// The place and the estimated start of a queued job count the jobs and
	// the slots of its own work queue, as the progress text of the call does
	// (ADR 0048).
	slotsOf := func(queue string) int {
		if queue == speechQueue {
			return v.SpeechSlots
		}
		return v.Slots
	}
	totals := map[string]int{}
	for _, j := range sum.QueuedJobs {
		totals[j.WorkQueue]++
	}
	places := map[string]int{}
	for _, j := range sum.QueuedJobs {
		places[j.WorkQueue]++
		pos := places[j.WorkQueue]
		start := jobs.Estimate(now, pos, j.WorkQueue, slotsOf(j.WorkQueue), sum, jobs.DefaultRunTime)
		v.Queue = append(v.Queue, queueRow(pos, totals[j.WorkQueue], j, start, now))
	}
	for _, j := range sum.Recent {
		v.Recent = append(v.Recent, recentRow(j, now, label, s.Paths, red))
	}

	v.Worker = worker(r, s, sum, red, now, label)
	if r.DepthErr != nil {
		v.Errors = append(v.Errors, red("the broker: "+r.DepthErr.Error()))
	} else if r.SpeechDepthErr != nil {
		v.Errors = append(v.Errors, red("the broker: "+r.SpeechDepthErr.Error()))
	}

	if r.FlowsErr != nil {
		v.Errors = append(v.Errors, red("the workflows: "+r.FlowsErr.Error()))
	}
	for _, f := range r.Flows {
		row := WorkflowRow{Name: f.Name, Kind: f.Kind, InstallState: f.InstallState, Today: sum.WorkflowToday[f.Name]}
		row.Backend = "ComfyUI"
		if f.Kind == catalog.KindSpeech {
			row.Backend = "speech worker"
		}
		switch f.InstallState {
		case "installed":
			row.Pill, row.PillClass = "yes", "ok"
			row.PillTitle = "Each model file of the workflow is on this machine."
			v.Installed++
		case "partially_installed":
			row.Pill, row.PillClass = "partly", "grey"
			row.PillTitle = "Some model files of the workflow are not on this machine. install_workflow downloads them."
		default:
			row.Pill, row.PillClass = "no", "grey"
			row.PillTitle = "The model files of the workflow are not on this machine. install_workflow downloads them."
		}
		v.Workflows = append(v.Workflows, row)
	}
	v.WorkflowCount = len(v.Workflows)
	word := "workflows"
	if v.WorkflowCount == 1 {
		word = "workflow"
	}
	v.WorkflowText = fmt.Sprintf("%s, %d installed", word, v.Installed)
	return v
}

func pills(r jobdata.Readiness) []Pill {
	class := "bad"
	if r.Ready {
		class = "ok"
	}
	out := []Pill{{Text: fmt.Sprintf("Ready: %d of %d", r.Up, len(r.Checks)), Class: class,
		Title: "horus serves only when its 4 dependencies are up"}}
	for _, p := range pillOrder {
		c := jobdata.CheckResult{Dependency: p.dep, Detail: "no check result"}
		for _, x := range r.Checks {
			if x.Dependency == p.dep {
				c = x
			}
		}
		pill := Pill{Text: p.name + " down", Class: "bad", Title: c.Detail}
		if c.Up {
			pill.Text, pill.Class = p.name+" up", "ok"
		}
		out = append(out, pill)
	}
	return out
}

// slotText is the note of the panel "running": "slot 1 of 1".
func slotText(running, slots int) string {
	switch running {
	case 0:
		return fmt.Sprintf("0 of %d slots", slots)
	case 1:
		return fmt.Sprintf("slot 1 of %d", slots)
	}
	return fmt.Sprintf("slots 1 to %d of %d", running, slots)
}

// plan reads the payload of a job of generate_image. A payload of another
// tool gives a zero plan.
func plan(j jobdata.Job) generate.Plan {
	var p generate.Plan
	_ = json.Unmarshal(j.Payload, &p)
	return p
}

// isSpeech tells that the job is a job of generate_speech.
func isSpeech(j jobdata.Job) bool { return j.Tool == jobdata.ToolSpeech }

// subjectOf gives the subject of an image job, the text of a speech job, the
// instruction of an edit job, or the style of a music job: the page shows it
// in the place of the subject.
func subjectOf(j jobdata.Job) string {
	switch j.Tool {
	case jobdata.ToolSpeech:
		var p speak.Plan
		_ = json.Unmarshal(j.Payload, &p)
		return p.Text
	case jobdata.ToolEdit:
		var p generate.EditPlan
		_ = json.Unmarshal(j.Payload, &p)
		return p.Instruction
	case jobdata.ToolMusic:
		var p generate.MusicPlan
		_ = json.Unmarshal(j.Payload, &p)
		return p.Style
	}
	return plan(j).Subject
}

// noStepTitle is the hover text of the bar of a running job without a step.
// The bar counts the steps of the sampler node, so it is empty while ComfyUI
// loads the models, and for a job whose steps horus cannot read.
const noStepTitle = "The bar shows the step of the sampler that ComfyUI reports. ComfyUI reports no step of this job now."

// speechLineTitle is the hover text of the line of a running speech job.
const speechLineTitle = "The worker writes this text while the speech worker makes the audio file. A speech job has no steps, so it has no bar."

// runningRow is the row of one running job. A progress with a total above 0
// holds the step of the sampler node that ComfyUI reports: the worker wrote
// it. Then the row shows "step 9 of 15" and a bar of that part. Else the row
// shows the text of the run and an empty bar. A speech job has no steps: its
// row shows the text of the run ("speaking, 3 s") and no bar.
func runningRow(j jobdata.Job, limit time.Duration, now time.Time) RunningRow {
	r := RunningRow{ID: j.ID, Workflow: j.Workflow, Caller: j.Caller, Subject: subjectOf(j), Bar: !isSpeech(j)}
	ran := nonNegative(now.Sub(j.StartedAt))
	waited := nonNegative(j.StartedAt.Sub(j.CreatedAt))
	r.RunSeconds, r.WaitedSeconds = int(ran/time.Second), int(waited/time.Second)
	r.ShortID = shortID(j.ID)
	step := "starting"
	r.Percent = "0%"
	if !r.Bar {
		r.Percent, r.LineTitle = "", speechLineTitle
	}
	if p := j.Progress; p != nil {
		switch {
		case p.Total > 0 && r.Bar:
			r.Step, r.Steps = p.Value, p.Total
			step = fmt.Sprintf("step %g of %g", p.Value, p.Total)
			pct := p.Value / p.Total * 100
			pct = max(0, min(100, pct))
			r.Percent = fmt.Sprintf("%.0f%%", pct)
			r.BarTitle = "ComfyUI reports " + step
		case p.Message != "":
			step = p.Message
		}
	}
	if r.BarTitle == "" && r.Bar {
		r.BarTitle = noStepTitle
	}
	r.Line = fmt.Sprintf("%s · running %s · waited %s", step, words(ran), words(waited))
	if left := limit - ran; limit > 0 && left > 0 {
		r.Limit = fmt.Sprintf("run limit in %d min", int(left/time.Minute))
	} else if limit > 0 {
		r.Limit = "past the run limit"
	}
	return r
}

// queueRow is the row of one queued job at the place pos of the total jobs
// of its work queue.
func queueRow(pos, total int, j jobdata.Job, start, now time.Time) QueueRow {
	waited := nonNegative(now.Sub(j.CreatedAt))
	in := roundTo10s(nonNegative(start.Sub(now)))
	return QueueRow{Position: pos, ID: j.ID, Workflow: j.Workflow, Caller: j.Caller, Subject: subjectOf(j),
		WaitedSeconds: int(waited / time.Second), StartInSeconds: int(in / time.Second),
		Waited: clock(waited), StartIn: clock(in),
		PlaceTitle: fmt.Sprintf("Place %d of %d in the work queue %s. The image jobs and the speech jobs wait in their own work queues, for their own slots.",
			pos, total, j.WorkQueue)}
}

func recentRow(j jobdata.Job, now time.Time, label string, paths jobs.Paths, red func(string) string) RecentRow {
	r := RecentRow{ID: j.ID, State: j.State, Workflow: j.Workflow, FinishedAt: j.FinishedAt, RunSeconds: -1, Run: "–"}
	r.Ended = when(j.FinishedAt, now, label)
	queued := j.FinishedAt.Sub(j.CreatedAt)
	if !j.StartedAt.IsZero() {
		queued = j.StartedAt.Sub(j.CreatedAt)
		ran := nonNegative(j.FinishedAt.Sub(j.StartedAt))
		r.RunSeconds, r.Run = int(ran/time.Second), clock(ran)
	}
	queued = nonNegative(queued)
	r.QueueSeconds, r.Queue = int(queued/time.Second), clock(queued)
	switch j.State {
	case jobdata.Succeeded:
		var res struct {
			Path   string `json:"path"`
			Format string `json:"format"`
		}
		_ = json.Unmarshal(j.Result, &res)
		r.Pill, r.PillClass = "PNG", "ok"
		r.PillTitle = "The job made a PNG file. The path is its path on this machine."
		if isSpeech(j) || j.Tool == jobdata.ToolMusic {
			r.Pill = audioFormat(res.Format, res.Path)
			r.PillTitle = "The job made an audio file in the format " + r.Pill + ". The path is its path on this machine."
		}
		// In the stack, the job row holds the container path. The owner
		// opens the file at its host path, as the result of the tool gives
		// it.
		r.Path = res.Path
		if host, ok := paths.ToHost(res.Path); ok && res.Path != "" {
			r.Path = host
		}
		r.Detail, r.DetailTitle, r.DetailMono = shortPath(r.Path), r.Path, true
	case jobdata.Failed:
		r.Pill, r.PillClass = "failed", "bad"
		r.PillTitle = "The job failed."
		if e := j.Error; e != nil {
			r.Pill = e.Code
			r.PillTitle = "The job failed with the error code " + e.Code + ". The text next to it gives the cause."
			r.Detail = red(e.Message)
			if p := plan(j); e.Code == "OUT_OF_MEMORY" && p.Width > 0 && p.Height > 0 {
				r.Detail = fmt.Sprintf("%d × %d", p.Width, p.Height)
			}
			r.DetailTitle = red(e.Message)
		}
	case jobdata.Cancelled:
		r.Pill, r.PillClass, r.Detail = "cancelled", "grey", "the agent cancelled the call"
		r.PillTitle = "The agent cancelled the call, so the job ended without a file."
	case jobdata.Expired:
		r.Pill, r.PillClass, r.Detail = "expired", "grey", "waited past its deadline"
		r.PillTitle = "The job waited in the queue past its deadline (HORUS_QUEUE_TIMEOUT), so it did not run."
	case jobdata.Abandoned:
		r.Pill, r.PillClass = "abandoned", "grey"
		r.Detail = fmt.Sprintf("no waiter for %d s", int(jobdata.AbandonAfter/time.Second))
		r.PillTitle = "No agent waited for the job, so the job ended without a file."
	default:
		r.Pill, r.PillClass = string(j.State), "grey"
		r.PillTitle = "The job ended in the state " + string(j.State) + "."
	}
	return r
}

// audioFormat is the label of the audio file of a speech job or a music job:
// WAV, MP3 or FLAC.
// It is the format of the result, else the end of the file name.
func audioFormat(format, path string) string {
	if format == "" {
		if i := strings.LastIndex(path, "."); i >= 0 {
			format = path[i+1:]
		}
	}
	if format == "" {
		return "audio"
	}
	return strings.ToUpper(format)
}

func worker(r Reads, s Settings, sum jobdata.Summary, red func(string) string, now time.Time, label string) WorkerView {
	w := WorkerView{Slots: max(s.Slots, 1), SpeechSlots: max(s.SpeechSlots, 1), Messages: r.Depth, SpeechMessages: r.SpeechDepth}
	check := jobdata.CheckResult{Dependency: jobdata.DependencyWorker, Detail: "no check result"}
	for _, c := range r.Ready.Checks {
		if c.Dependency == jobdata.DependencyWorker {
			check = c
		}
	}
	w.Up = check.Up
	w.Models = "none"
	switch row := sum.Worker; {
	case row == nil:
		w.State = "no worker row: horus worker did not start"
	default:
		w.ID = row.ID
		if row.Slots > 0 {
			w.Slots = row.Slots
		}
		if check.Up {
			w.State = "running since " + when(row.StartedAt, now, label)
		} else {
			w.State = "down: " + red(check.Detail)
		}
		if k := row.LoadedResourceKey; k != "" {
			w.Models = "resource key " + shortKey(k)
			if name := workflowOfKey(sum, k); name != "" {
				w.Models = name + " (resource key " + shortKey(k) + ")"
			}
		}
	}
	if sum.Worker == nil && !check.Up {
		w.State = "down: " + red(check.Detail)
	}
	broker := s.Broker
	if broker == "" {
		broker = "Postgres"
	}
	w.Broker = broker + " · " + depthText(jobs.WorkQueue(Backend), r.Depth, r.DepthErr)
	w.SpeechBroker = depthText(speechQueue, r.SpeechDepth, r.SpeechDepthErr)
	w.JobStore = storeName(s.DatabaseURL)
	w.ComfyUI = hostOf(s.ComfyURL)
	switch {
	case r.ComfyVersion != "":
		v := r.ComfyVersion
		if v[0] >= '0' && v[0] <= '9' {
			v = "v" + v
		}
		w.ComfyUI += " · " + v
	case !comfyUp(r.Ready):
		w.ComfyUI += " · no answer"
	}
	keyWord := "jobs"
	if sum.SameKeyToday == 1 {
		keyWord = "job"
	}
	w.SameKey = fmt.Sprintf("%d %s (dedupe is off)", sum.SameKeyToday, keyWord)
	return w
}

// depthText is the count of messages of one work queue in the panel
// "worker": "work queue jobs.comfyui · 3 messages".
func depthText(queue string, depth int, err error) string {
	if err != nil {
		return "work queue " + queue + " · no answer"
	}
	word := "messages"
	if depth == 1 {
		word = "message"
	}
	return fmt.Sprintf("work queue %s · %d %s", queue, depth, word)
}

func comfyUp(r jobdata.Readiness) bool {
	for _, c := range r.Checks {
		if c.Dependency == jobdata.DependencyComfyUI {
			return c.Up
		}
	}
	return false
}

// workflowOfKey gives the workflow of a job of the summary with the resource
// key k, or "".
func workflowOfKey(sum jobdata.Summary, k string) string {
	for _, list := range [][]jobdata.Job{sum.RunningJobs, sum.Recent, sum.QueuedJobs} {
		for _, j := range list {
			if j.ResourceKey == k && j.Workflow != "" {
				return j.Workflow
			}
		}
	}
	return ""
}

// storeName is the host and the database of a database URL: "horus-db /
// horus". It never holds the user or the password. The port shows only when
// it is not 5432.
func storeName(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return "not set"
	}
	host := u.Hostname()
	if p := u.Port(); p != "" && p != "5432" {
		host += ":" + p
	}
	return host + " / " + strings.TrimPrefix(u.Path, "/")
}

// hostOf is the host and port of a URL: "host.docker.internal:8188".
func hostOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return raw
	}
	return u.Host
}

// redactor gives a function that replaces the password of the database URL
// in a text. A URL without a password gives a function that changes nothing.
func redactor(databaseURL string) func(string) string {
	u, err := url.Parse(databaseURL)
	if err != nil || u.User == nil {
		return func(s string) string { return s }
	}
	pw, ok := u.User.Password()
	if !ok || pw == "" {
		return func(s string) string { return s }
	}
	return func(s string) string {
		s = strings.ReplaceAll(s, pw, "***")
		if esc := url.QueryEscape(pw); esc != pw {
			s = strings.ReplaceAll(s, esc, "***")
		}
		return s
	}
}

// shortID is the last 8 characters of a job id. A job id is a UUIDv7: its
// first 8 characters change only every 65.5 s, so jobs of the same minute
// share them. The last 8 characters are random.
func shortID(id string) string {
	if len(id) > 8 {
		return id[len(id)-8:]
	}
	return id
}

// shortKey is the first 4 characters of a resource key and "…".
func shortKey(k string) string {
	if len(k) > 4 {
		return k[:4] + "…"
	}
	return k
}

// shortPath is the last 3 parts of a path, after "…": "…\outputs\it-illustration\x.png".
func shortPath(p string) string {
	sep := "/"
	if strings.Contains(p, `\`) {
		sep = `\`
	}
	parts := strings.Split(p, sep)
	if len(parts) <= 4 {
		return p
	}
	return "…" + sep + strings.Join(parts[len(parts)-3:], sep)
}

func nonNegative(d time.Duration) time.Duration { return max(d, 0) }

// roundTo10s rounds d to the nearest 10 s: the estimated start is an estimate.
func roundTo10s(d time.Duration) time.Duration {
	return (d + 5*time.Second) / (10 * time.Second) * (10 * time.Second)
}

// clock is a duration as m:ss, or h:mm:ss from 1 hour.
func clock(d time.Duration) string {
	s := int(d / time.Second)
	if s >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", s/3600, s%3600/60, s%60)
	}
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

// words is a duration as "31 s", "2 min 31 s" or "1 h 5 min".
func words(d time.Duration) string {
	s := int(d / time.Second)
	switch {
	case s < 60:
		return fmt.Sprintf("%d s", s)
	case s < 3600:
		return fmt.Sprintf("%d min %d s", s/60, s%60)
	}
	return fmt.Sprintf("%d h %d min", s/3600, s%3600/60)
}

// when is a time in the zone of now: as 15:04 on the day of now, else as
// Jan 2 15:04. A label names the zone after the time: "19:37 UTC".
func when(t, now time.Time, label string) string {
	if t.IsZero() {
		return "–"
	}
	if label != "" {
		label = " " + label
	}
	t = t.In(now.Location())
	if y, m, d := t.Date(); y == now.Year() && m == now.Month() && d == now.Day() {
		return t.Format("15:04") + label
	}
	return t.Format("Jan 2 15:04") + label
}
