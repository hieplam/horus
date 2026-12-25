package graph

import "strconv"

// Round1 rounds x to one decimal. It uses the exact binary value of x and
// rounds half to even.
func Round1(x float64) float64 {
	v, _ := strconv.ParseFloat(strconv.FormatFloat(x, 'f', 1, 64), 64)
	return v
}

// Job is what ComfyUI reports about a graph that it runs: the answer of one
// poll of its history. The adapter internal/comfy reads it from the wire
// format. The service internal/generate decides what to do with it.
type Job struct {
	// Done is true when the job finished with success.
	Done bool
	// Files are the output files of a finished job (images or audio), in the
	// order of the output nodes. Empty while the job runs.
	Files []File
	// BackendSeconds is the time from the start to the end of the job on
	// the server, rounded to 0.1 s. nil when the server did not report it.
	BackendSeconds *float64
}

// File is one output file of a job, as the server names it.
type File struct {
	Filename  string
	Subfolder string
	Type      string
}

// Queue is where ComfyUI keeps one job in its queue. The adapter
// internal/comfy reads it from the wire format. The service
// internal/generate and Cancel read the fields.
type Queue struct {
	// Running is true while the server runs the job.
	Running bool
	// Position is the place of a waiting job in the queue, counted from 1.
	// It is 0 when the job is not waiting.
	Position int
}

// Pending reports whether the job waits in the queue.
func (q Queue) Pending() bool { return q.Position > 0 }

// Absent reports whether the server does not list the job at all.
func (q Queue) Absent() bool { return !q.Running && q.Position == 0 }
