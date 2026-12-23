// The edit of one image by an instruction (the tool edit_image, ADR 0060).
//
// An edit is a run of the graph of a workflow of the kind image-edit: the
// steps of the package comment, with an input image in place of a size. The
// caller writes the whole caption of the result, with the edit in it, and
// horus sends it as written. The output has the aspect ratio of the input,
// and megapixels gives its size.
package generate

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"time"
	"unicode/utf8"

	"github.com/hieplam/horus/internal/catalog"
	"github.com/hieplam/horus/internal/settings"
)

// EditRequest holds the arguments of edit_image. Megapixels is nil or a
// json.Number, and Seed is nil, an int64 or a *big.Int, as the argument check
// of the server gives them.
type EditRequest struct {
	Workflow string
	// Image is the absolute path of the input image: a PNG, a JPEG or a
	// WebP file.
	Image       string
	Instruction string
	Megapixels  any
	Seed        any
}

// EditPlan is a request of edit_image that passed the argument check. The job
// queue keeps it as the payload of a job, so its JSON keeps each value.
type EditPlan struct {
	Workflow    string  `json:"workflow"`
	Instruction string  `json:"instruction"`
	Seed        uint64  `json:"seed"`
	Megapixels  float64 `json:"megapixels"`
	// Image is the absolute path of the input image, and ImageSHA256 is the
	// SHA-256 of its bytes at the check. A file that changed after the check
	// fails the run.
	Image       string `json:"image"`
	ImageSHA256 string `json:"image_sha256"`
	// Path is the absolute path of the PNG.
	Path string `json:"path"`
}

// EditResult is the result of edit_image: the result of a run, then the
// megapixels that the caller asked for.
type EditResult struct {
	Result
	Megapixels float64 `json:"megapixels"`
}

type editOutputRules struct {
	DefaultMegapixels float64 `json:"default_megapixels"`
	MinMegapixels     float64 `json:"min_megapixels"`
	MaxMegapixels     float64 `json:"max_megapixels"`
}

// ImageType gives the file name ending of an image by its first bytes:
// ".png", ".jpg" or ".webp". ok is false for another file. It reads no name,
// because a name can lie.
func ImageType(head []byte) (ext string, ok bool) {
	switch {
	case bytes.HasPrefix(head, []byte("\x89PNG\r\n\x1a\n")):
		return ".png", true
	case bytes.HasPrefix(head, []byte("\xff\xd8\xff")):
		return ".jpg", true
	case len(head) >= 12 && string(head[:4]) == "RIFF" && string(head[8:12]) == "WEBP":
		return ".webp", true
	}
	return "", false
}

// megapixelsOf reads the argument megapixels: nil gives def. ok is false for
// a value that is not a number.
func megapixelsOf(v any, def float64) (float64, bool) {
	switch x := v.(type) {
	case nil:
		return def, true
	case json.Number:
		f, err := x.Float64()
		return f, err == nil && !math.IsNaN(f) && !math.IsInf(f, 0)
	case float64:
		return x, !math.IsNaN(x) && !math.IsInf(x, 0)
	case int64:
		return float64(x), true
	}
	return 0, false
}

// validateEdit checks the arguments against the manifest of w. It reads the
// input image one time, for its type, its size and its SHA-256.
func validateEdit(w *catalog.Workflow, r EditRequest) (EditPlan, error) {
	var out editOutputRules
	var rules subjectRules
	if err := w.Manifest.Decode("output", &out); err != nil {
		return EditPlan{}, fmt.Errorf("manifest.json of %s: output: %w", w.Name, err)
	}
	if err := w.Manifest.Decode("instruction", &rules); err != nil {
		return EditPlan{}, fmt.Errorf("manifest.json of %s: instruction: %w", w.Name, err)
	}
	lo, hi := int64(1), int64(4000)
	if rules.MinChars != nil {
		lo = *rules.MinChars
	}
	if rules.MaxChars != nil {
		hi = *rules.MaxChars
	}
	if n := int64(utf8.RuneCountInString(r.Instruction)); n < lo || n > hi {
		var list any = []any{}
		if len(rules.Rules) > 0 {
			_ = json.Unmarshal(rules.Rules, &list)
		}
		return EditPlan{}, invalid(fmt.Sprintf("instruction has %d characters; allowed: %d to %d", n, lo, hi),
			map[string]any{"field": "instruction", "min_chars": lo, "max_chars": hi, "got": n, "rules": list})
	}
	p := EditPlan{Workflow: w.Name, Instruction: r.Instruction}
	mp, ok := megapixelsOf(r.Megapixels, out.DefaultMegapixels)
	if !ok || mp < out.MinMegapixels || mp > out.MaxMegapixels {
		return EditPlan{}, invalid(fmt.Sprintf("megapixels %v is not allowed", r.Megapixels),
			map[string]any{"field": "megapixels", "min": out.MinMegapixels, "max": out.MaxMegapixels, "default": out.DefaultMegapixels})
	}
	p.Megapixels = mp
	seed := r.Seed
	if seed == nil {
		seed = randomSeed()
	}
	sb, ok := toBig(seed)
	if !ok || sb.Sign() < 0 || sb.Cmp(maxSeed) >= 0 {
		return EditPlan{}, invalid("seed must be an integer from 0 to 2^64-1", map[string]any{"field": "seed"})
	}
	p.Seed = sb.Uint64()
	if !filepath.IsAbs(r.Image) {
		e := invalid("image must be the absolute path of an image file on this machine", map[string]any{"field": "image", "got": r.Image})
		e.NextStep = "Give the absolute path of a PNG, a JPEG or a WebP file. Then call edit_image again."
		return EditPlan{}, e
	}
	p.Image = filepath.Clean(r.Image)
	data, err := readImage(p.Image)
	if err != nil {
		return EditPlan{}, err
	}
	sum := sha256.Sum256(data)
	p.ImageSHA256 = hex.EncodeToString(sum[:])
	stamp := time.Now().UTC().Format("20060102T150405Z")
	p.Path = freeName(filepath.Join(settings.OutputDir(), w.Name, fmt.Sprintf("%s-%d.png", stamp, p.Seed)))
	return p, nil
}

// readImage reads the input image at path. A file that is not there, that is
// larger than HORUS_UPLOAD_MAX_BYTES, or that is not a PNG, a JPEG or a WebP
// file gives INVALID_ARGUMENT.
func readImage(path string) ([]byte, error) {
	bad := func(msg string, details map[string]any) error {
		details["field"], details["got"] = "image", path
		return invalid(msg, details)
	}
	st, err := os.Stat(path)
	if err != nil || !st.Mode().IsRegular() {
		return nil, bad("image is not a file that horus can read: "+path, map[string]any{})
	}
	if limit := settings.UploadMaxBytes(); st.Size() > limit {
		return nil, bad(fmt.Sprintf("image has %d bytes; the most is %d", st.Size(), limit), map[string]any{"bytes": st.Size(), "max_bytes": limit})
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, bad("image is not a file that horus can read: "+path, map[string]any{})
	}
	if _, ok := ImageType(data); !ok {
		return nil, bad("image is not a PNG, a JPEG or a WebP file", map[string]any{"allowed": []string{"png", "jpeg", "webp"}})
	}
	return data, nil
}

// checkEdit is step 1 of an edit: the workflow, its kind and the arguments.
func checkEdit(r EditRequest) (*catalog.Workflow, EditPlan, error) {
	w, err := catalog.Get(r.Workflow)
	if err != nil {
		return nil, EditPlan{}, err
	}
	if w.Kind() != catalog.KindImageEdit {
		return nil, EditPlan{}, wrongKind(w, "edit_image", "edits images", catalog.KindImageEdit)
	}
	p, err := validateEdit(w, r)
	if err != nil {
		return nil, EditPlan{}, err
	}
	return w, p, nil
}

// Edit edits one image: CheckEdit, then RunEdit.
func (s *Service) Edit(ctx context.Context, r EditRequest, o Options) (*EditResult, error) {
	t0 := time.Now()
	w, p, err := checkEdit(r)
	if err != nil {
		return nil, err
	}
	return s.runEdit(ctx, w, p, o, t0)
}

// CheckEdit checks the arguments of edit_image against the manifest of the
// workflow, and gives the plan of the run. It does not call ComfyUI.
func (s *Service) CheckEdit(r EditRequest) (EditPlan, error) {
	_, p, err := checkEdit(r)
	return p, err
}

// RunEdit runs a plan that CheckEdit made.
func (s *Service) RunEdit(ctx context.Context, p EditPlan, o Options) (*EditResult, error) {
	t0 := time.Now()
	w, err := catalog.Get(p.Workflow)
	if err != nil {
		return nil, err
	}
	return s.runEdit(ctx, w, p, o, t0)
}

func (s *Service) runEdit(ctx context.Context, w *catalog.Workflow, p EditPlan, o Options, t0 time.Time) (*EditResult, error) {
	res, data, err := s.run(ctx, w, render{
		tool:   "edit_image",
		values: map[string]any{"caption": p.Instruction, "seed": p.Seed, "megapixels": p.Megapixels},
		before: func(ctx context.Context) (map[string]any, error) {
			in, err := readImage(p.Image)
			if err != nil {
				return nil, err
			}
			sum := sha256.Sum256(in)
			if got := hex.EncodeToString(sum[:]); got != p.ImageSHA256 {
				return nil, invalid("the image changed after the check of the call", map[string]any{"field": "image", "got": p.Image})
			}
			ext, _ := ImageType(in)
			// The name holds the hash, so one image is one file of ComfyUI,
			// and two images never share a name.
			name, err := s.comfy.Upload(ctx, "horus-"+p.ImageSHA256[:16]+ext, in)
			if err != nil {
				return nil, err
			}
			return map[string]any{"image": name}, nil
		},
		path: p.Path,
	}, o, t0)
	if err != nil {
		return nil, err
	}
	res.Seed = p.Seed
	if cfg, err := png.DecodeConfig(bytes.NewReader(data)); err == nil {
		res.Width, res.Height = int64(cfg.Width), int64(cfg.Height)
	}
	return &EditResult{Result: *res, Megapixels: p.Megapixels}, nil
}
