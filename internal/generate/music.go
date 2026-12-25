// The music of generate_music (ADR 0066).
//
// A song is a run of the graph of a workflow of the kind music: the steps of
// the package comment, with the style, the theme, the lyrics and a length in
// place of a subject and a size. horus sends each text of the caller as
// written. A result that is much shorter than the request is an error: a
// music model can end a song early.
package generate

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/hieplam/horus/internal/catalog"
	"github.com/hieplam/horus/internal/graph"
	"github.com/hieplam/horus/internal/herr"
	"github.com/hieplam/horus/internal/settings"
)

// minLengthPercent is the shortest result that horus takes, in percent of the
// length of the request (the limits of the audio check of the spec).
const minLengthPercent = 80

// MusicRequest holds the arguments of generate_music. Theme and Lyrics are ""
// and Language and Key are nil when the call gives none. DurationSeconds is
// nil or a json.Number. BPM and Seed are nil, an int64 or a *big.Int.
type MusicRequest struct {
	Workflow        string
	Style           string
	Theme           string
	Lyrics          string
	DurationSeconds any
	Language        *string
	BPM             any
	Key             *string
	Seed            any
}

// MusicPlan is a request of generate_music that passed the argument check:
// the texts of the caller, and each value after the defaults of the workflow.
// The job queue keeps it as the payload of a job, so its JSON keeps each value.
type MusicPlan struct {
	Workflow        string  `json:"workflow"`
	Style           string  `json:"style"`
	Theme           string  `json:"theme"`
	Lyrics          string  `json:"lyrics"`
	DurationSeconds float64 `json:"duration_seconds"`
	// Language, BPM and Key are nil when the model gets no such value.
	Language *string `json:"language"`
	BPM      *int64  `json:"bpm"`
	Key      *string `json:"key"`
	Seed     uint64  `json:"seed"`
	// Path is the absolute path of the audio file.
	Path string `json:"path"`
}

// MusicResult is the result of generate_music, in the key order that the tool
// shows. Result gives the meaning of the fields that both have.
type MusicResult struct {
	Workflow string `json:"workflow"`
	Path     string `json:"path"`
	Bytes    int64  `json:"bytes"`
	// DurationSeconds is the length of the file, and RequestedSeconds is the
	// length that the model got.
	DurationSeconds  float64  `json:"duration_seconds"`
	RequestedSeconds float64  `json:"requested_seconds"`
	Language         *string  `json:"language"`
	BPM              *int64   `json:"bpm"`
	Key              *string  `json:"key"`
	Seed             uint64   `json:"seed"`
	Seconds          float64  `json:"seconds"`
	BackendSeconds   *float64 `json:"backend_seconds"`
	StartedBackend   bool     `json:"started_backend"`
	JobID            string   `json:"job_id"`
	BackendJobID     string   `json:"backend_job_id"`
	QueueSeconds     *float64 `json:"queue_seconds"`
}

// styleText joins the texts of the caller into the one style text of the
// model. Each part is the value of its argument between the fixed labels of
// the manifest. A part with no value is left out with its labels, and no
// text of the caller changes.
func styleText(parts []catalog.TextPart, p MusicPlan) string {
	values := map[string]string{"style": p.Style, "theme": p.Theme}
	if p.BPM != nil {
		values["bpm"] = strconv.FormatInt(*p.BPM, 10)
	}
	if p.Key != nil {
		values["key"] = *p.Key
	}
	var b strings.Builder
	for _, x := range parts {
		if v := values[x.Arg]; v != "" || x.Arg == "" {
			b.WriteString(x.Before + v + x.After)
		}
	}
	return b.String()
}

// refuse is INVALID_ARGUMENT for one argument of generate_music, with what to
// change. details holds the limit.
func refuse(field, msg string, got any, change string, details map[string]any) *herr.Error {
	details["field"], details["got"] = field, got
	e := invalid(msg, details)
	e.NextStep = change + " Then call generate_music again."
	return e
}

// planMusic checks the arguments against the limits of the workflow. It never
// changes a value to make it fit. It leaves out the seed of a call that gives
// none, and the path. It is a pure function.
func planMusic(mu catalog.Music, r MusicRequest) (MusicPlan, error) {
	p := MusicPlan{Workflow: r.Workflow, Style: r.Style, Theme: r.Theme, Lyrics: r.Lyrics}
	for _, x := range []struct {
		field, text string
		limits      catalog.TextLimits
	}{{"style", r.Style, mu.Style}, {"theme", r.Theme, mu.Theme}, {"lyrics", r.Lyrics, mu.Lyrics}} {
		n := int64(utf8.RuneCountInString(x.text))
		if strings.TrimSpace(x.text) == "" && n <= x.limits.MaxChars {
			n = 0 // spaces alone say nothing
		}
		if n < x.limits.MinChars || n > x.limits.MaxChars {
			return p, refuse(x.field, fmt.Sprintf("%s has %d characters; allowed: %d to %d", x.field, n, x.limits.MinChars, x.limits.MaxChars), n,
				fmt.Sprintf("Write %s with %d to %d characters.", x.field, x.limits.MinChars, x.limits.MaxChars),
				map[string]any{"min": x.limits.MinChars, "max": x.limits.MaxChars})
		}
	}

	out := mu.Output
	secs, ok := numberOf(r.DurationSeconds, out.DefaultSeconds)
	if !ok || secs < out.MinSeconds || secs > out.MaxSeconds {
		return p, refuse("duration_seconds", fmt.Sprintf("duration_seconds %v is not allowed; allowed: %g to %g", r.DurationSeconds, out.MinSeconds, out.MaxSeconds),
			r.DurationSeconds, fmt.Sprintf("Give duration_seconds from %g to %g.", out.MinSeconds, out.MaxSeconds),
			map[string]any{"min": out.MinSeconds, "max": out.MaxSeconds})
	}
	p.DurationSeconds = secs

	var err error
	if p.Language, err = oneOf("language", r.Language, mu.Languages, mu.DefaultLanguage); err != nil {
		return p, err
	}
	p.BPM = mu.BPM.Default
	if r.BPM != nil {
		b, ok := toBig(r.BPM)
		if !ok || !b.IsInt64() || b.Int64() < mu.BPM.Min || b.Int64() > mu.BPM.Max {
			return p, refuse("bpm", fmt.Sprintf("bpm %v is not allowed; allowed: %d to %d", r.BPM, mu.BPM.Min, mu.BPM.Max), jsonNumber(r.BPM),
				fmt.Sprintf("Give bpm from %d to %d.", mu.BPM.Min, mu.BPM.Max), map[string]any{"min": mu.BPM.Min, "max": mu.BPM.Max})
		}
		n := b.Int64()
		p.BPM = &n
	}
	if p.Key, err = oneOf("key", r.Key, mu.Keys, mu.DefaultKey); err != nil {
		return p, err
	}
	if r.Seed != nil {
		b, ok := toBig(r.Seed)
		if !ok || b.Sign() < 0 || b.Cmp(maxSeed) >= 0 {
			most := new(big.Int).Sub(maxSeed, big.NewInt(1)).String()
			return p, refuse("seed", fmt.Sprintf("seed %v is not allowed; allowed: 0 to 2^64-1", r.Seed), jsonNumber(r.Seed),
				"Give a seed from 0 to 2^64-1, or no seed.", map[string]any{"min": 0, "max": json.Number(most)})
		}
		p.Seed = b.Uint64()
	}
	return p, nil
}

// oneOf checks an argument that has a list of its values. nil gives def.
func oneOf(field string, got *string, allowed []string, def *string) (*string, error) {
	if got == nil {
		return def, nil
	}
	if slices.Contains(allowed, *got) {
		return got, nil
	}
	msg, change := fmt.Sprintf("%s %s is not allowed; allowed: %s", field, pyQuote(*got), strings.Join(allowed, ", ")), "Give one value of details.allowed as "+field+"."
	if len(allowed) == 0 {
		msg, change = fmt.Sprintf("%s %s is not allowed: this workflow takes no %s", field, pyQuote(*got), field), "Remove "+field+" from the call."
		allowed = []string{}
	}
	return nil, refuse(field, msg, *got, change, map[string]any{"allowed": allowed})
}

// jsonNumber gives a whole number of any size as the caller wrote it.
func jsonNumber(v any) any {
	if b, ok := toBig(v); ok {
		return json.Number(b.String())
	}
	return v
}

// checkLength refuses a result that is much shorter than the request. It is a
// pure function.
func checkLength(got, requested float64, jobID string) error {
	if got*100 >= requested*minLengthPercent {
		return nil
	}
	e := herr.New("GENERATION_FAILED", fmt.Sprintf("the model ended the song early: %.1f s of the %g s of the request", got, requested),
		map[string]any{"duration_seconds": graph.Round1(got), "requested_seconds": requested, "job_id": jobID})
	e.NextStep = "Call generate_music again with no seed or with another seed: the same seed gives the same short song. " +
		"If it fails again, write more lyrics, or ask for fewer duration_seconds."
	return e
}

// checkMusic is step 1 of a song: the workflow, its kind and the arguments.
func checkMusic(r MusicRequest) (*catalog.Workflow, MusicPlan, error) {
	w, err := catalog.Get(r.Workflow)
	if err != nil {
		return nil, MusicPlan{}, err
	}
	if w.Kind() != catalog.KindMusic {
		return nil, MusicPlan{}, wrongKind(w, "generate_music", "makes music", catalog.KindMusic)
	}
	mu, err := catalog.MusicOf(w)
	if err != nil {
		return nil, MusicPlan{}, err
	}
	p, err := planMusic(mu, r)
	if err != nil {
		return nil, MusicPlan{}, err
	}
	if r.Seed == nil {
		p.Seed = uint64(randomSeed())
	}
	stamp := time.Now().UTC().Format("20060102T150405Z")
	p.Path = freeName(filepath.Join(settings.OutputDir(), w.Name, fmt.Sprintf("%s-%d.%s", stamp, p.Seed, mu.Output.Format)))
	return w, p, nil
}

// Music makes one song: CheckMusic, then RunMusic.
func (s *Service) Music(ctx context.Context, r MusicRequest, o Options) (*MusicResult, error) {
	t0 := time.Now()
	w, p, err := checkMusic(r)
	if err != nil {
		return nil, err
	}
	return s.runMusic(ctx, w, p, o, t0)
}

// CheckMusic checks the arguments of generate_music against the manifest of
// the workflow, and gives the plan of the run. It does not call ComfyUI.
func (s *Service) CheckMusic(r MusicRequest) (MusicPlan, error) {
	_, p, err := checkMusic(r)
	return p, err
}

// RunMusic runs a plan that CheckMusic made.
func (s *Service) RunMusic(ctx context.Context, p MusicPlan, o Options) (*MusicResult, error) {
	t0 := time.Now()
	w, err := catalog.Get(p.Workflow)
	if err != nil {
		return nil, err
	}
	return s.runMusic(ctx, w, p, o, t0)
}

func (s *Service) runMusic(ctx context.Context, w *catalog.Workflow, p MusicPlan, o Options, t0 time.Time) (*MusicResult, error) {
	mu, err := catalog.MusicOf(w)
	if err != nil {
		return nil, err
	}
	lyrics := p.Lyrics
	if strings.TrimSpace(lyrics) == "" {
		lyrics = mu.NoLyrics
	}
	values := map[string]any{"style_text": styleText(mu.StyleText, p), "lyrics": lyrics, "duration_seconds": p.DurationSeconds, "seed": p.Seed}
	if p.Language != nil {
		values["language"] = *p.Language
	}
	if p.BPM != nil {
		values["bpm"] = *p.BPM
	}
	if p.Key != nil {
		values["key"] = *p.Key
	}
	var length float64
	res, _, err := s.run(ctx, w, render{
		tool:   "generate_music",
		makes:  "an audio file",
		values: values,
		accept: func(data []byte, jobID string) error {
			var err error
			if length, err = flacSeconds(data); err != nil {
				return herr.New("GENERATION_FAILED", "horus cannot read the length of the result: "+err.Error(), map[string]any{"job_id": jobID})
			}
			return checkLength(length, p.DurationSeconds, jobID)
		},
		freeFirst: mu.FreeFirst,
		path:      p.Path,
	}, o, t0)
	if err != nil {
		return nil, MusicError(err)
	}
	return &MusicResult{
		Workflow: res.Workflow, Path: res.Path, Bytes: res.Bytes,
		DurationSeconds: graph.Round1(length), RequestedSeconds: p.DurationSeconds,
		Language: p.Language, BPM: p.BPM, Key: p.Key, Seed: p.Seed,
		Seconds: res.Seconds, BackendSeconds: res.BackendSeconds, StartedBackend: res.StartedBackend,
		JobID: res.JobID, BackendJobID: res.BackendJobID, QueueSeconds: res.QueueSeconds,
	}, nil
}

// MusicError gives an error of a run, or of the job of a run, the next step of
// a song, where the next step of its code speaks of an image.
func MusicError(err error) error {
	var e *herr.Error
	if !errors.As(err, &e) || e.NextStep != "" {
		return err
	}
	switch e.Code {
	case "GENERATION_FAILED":
		e.NextStep = "Call generate_music again with the same arguments. If it fails twice, report details to the user."
	case "OUT_OF_MEMORY":
		e.NextStep = "Call generate_music again. If it fails again, ask for fewer duration_seconds."
	case "CANCELLED":
		e.NextStep = "The job was cancelled on the backend. Call generate_music again if you still need the song."
	}
	return e
}
