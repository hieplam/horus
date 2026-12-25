// The file of a job for the download route GET /files/<job id> of horus api
// (spec docs/specs/2026-12-03-home-network.md, "The download route"; ADR
// 0046; ADR 0049 for the audio file of a speech job; ADR 0068 for the one of a
// music job). The route gives a job id, never a path. Image checks the form
// of the id, reads the job, checks that it is a job of generate_image,
// edit_image, generate_speech or generate_music that succeeded, that the end
// of its file name is .png, .wav, .mp3 or .flac, and that the file is in a
// shared folder, and only then opens the file. The names Image, ImagePath and
// ImageError stay from ADR 0046: they now cover the audio file too.

package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/hieplam/horus/internal/jobdata"
)

// Image is the file of one job of generate_image or edit_image (a PNG),
// generate_speech (a .wav or .mp3 file) or generate_music (a .flac file) that
// succeeded.
type Image struct {
	// Name is the file name, for the header Content-Disposition.
	Name string
	// ContentType is the type of the file, from the end of its name.
	ContentType string
	// Size is the size of the file in bytes.
	Size int64
	// File is the open file. The caller closes it.
	File io.ReadCloser
}

// ImageError is why Image gives no PNG. Its text says which check failed.
type ImageError struct {
	// Down tells that the job store does not answer. Else the job has no
	// PNG that the route can send.
	Down bool
	Why  string
}

func (e *ImageError) Error() string { return e.Why }

// idForm is the form of an id of NewID: a UUIDv7 in lower case.
var idForm = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

// IsID tells if id has the form of an id that NewID makes.
func IsID(id string) bool { return idForm.MatchString(id) }

// contentTypes is the closed list of the ends of a file name that the
// download route sends, with the Content-Type of each (ADR 0049, ADR 0068).
var contentTypes = map[string]string{".png": "image/png", ".wav": "audio/wav", ".mp3": "audio/mpeg", ".flac": "audio/flac"}

// ContentType gives the Content-Type for the end of the file name name, and
// false for an end that is not in the closed list.
func ContentType(name string) (string, bool) {
	t, ok := contentTypes[strings.ToLower(path.Ext(name))]
	return t, ok
}

// ImagePath gives the container path of the file of the job j, after the
// clean of the path: j is a job of generate_image, edit_image,
// generate_speech or generate_music in the state succeeded, and the path of
// its result is in a shared folder of p. Else it gives an *ImageError that says
// which check failed. It reads no file.
func ImagePath(j jobdata.Job, p Paths) (string, error) {
	kind := "PNG"
	switch {
	case j.Tool == jobdata.ToolImage, j.Tool == jobdata.ToolEdit:
	case j.Tool == jobdata.ToolSpeech, j.Tool == jobdata.ToolMusic:
		kind = "audio file"
	default:
		return "", &ImageError{Why: fmt.Sprintf("the job %s is a job of %s, not of generate_image, edit_image, generate_speech or generate_music", j.ID, j.Tool)}
	}
	if j.State != jobdata.Succeeded {
		return "", &ImageError{Why: fmt.Sprintf("the job %s is %s, not succeeded: download its %s after its tool returns", j.ID, j.State, kind)}
	}
	var r struct {
		Path string `json:"path"`
	}
	if err := json.Unmarshal(j.Result, &r); err != nil || r.Path == "" {
		return "", &ImageError{Why: fmt.Sprintf("the result of the job %s has no path of a %s", j.ID, kind)}
	}
	// The same clean as filepath.Clean in the Linux container, with "/" on
	// each system.
	c := path.Clean(filepath.ToSlash(r.Path))
	for _, d := range p.Dirs {
		dir := strings.TrimSuffix(path.Clean(filepath.ToSlash(d.Container)), "/")
		abs := strings.HasPrefix(dir, "/") || filepath.IsAbs(filepath.FromSlash(dir)) // a Linux path, or a folder of this system in a test
		if abs && strings.HasPrefix(c, dir+"/") {
			return c, nil
		}
	}
	return "", &ImageError{Why: fmt.Sprintf("the file of the job %s is not in a shared folder of HORUS_SHARED_DIRS", j.ID)}
}

// PNGPath gives the container path of the PNG of the job id, for a tool that
// takes the image of an earlier job as its input (ADR 0061): a job of
// generate_image or edit_image that succeeded, with its file in a shared
// folder of p. Else it gives an *ImageError, as Image does. It opens no file.
func (s *Service) PNGPath(ctx context.Context, id string, p Paths) (string, error) {
	if !IsID(id) {
		return "", &ImageError{Why: "this is not the id of a job of horus (a UUIDv7 in lower case)"}
	}
	j, err := s.store.Get(ctx, id)
	switch {
	case errors.Is(err, jobdata.ErrNotFound):
		return "", &ImageError{Why: fmt.Sprintf("no job has the id %s: horus deletes a job after HORUS_JOB_RETENTION_DAYS", id)}
	case err != nil:
		return "", &ImageError{Down: true, Why: fmt.Sprintf("horus-db does not answer, so horus cannot read the job %s", id)}
	}
	if j.Tool != jobdata.ToolImage && j.Tool != jobdata.ToolEdit {
		return "", &ImageError{Why: fmt.Sprintf("the job %s is a job of %s: it has no image", id, j.Tool)}
	}
	return ImagePath(j, p)
}

// Image gives the file of the job id, open, for the download route. An id
// that is not in the form of NewID, an unknown job, a job that is not a
// job of one of the 4 tools that make a file in the state succeeded, a file
// name with another end than .png, .wav, .mp3 or .flac, a path out of the shared
// folders of p, and a missing file each give an *ImageError, and only the
// last one reads the disk. A job store that does not answer gives an
// *ImageError with Down.
func (s *Service) Image(ctx context.Context, id string, p Paths) (Image, error) {
	if !IsID(id) {
		return Image{}, &ImageError{Why: "the download route takes the id of a job of horus (a UUIDv7 in lower case), and this is not one"}
	}
	j, err := s.store.Get(ctx, id)
	switch {
	case errors.Is(err, jobdata.ErrNotFound):
		return Image{}, &ImageError{Why: fmt.Sprintf("no job has the id %s: horus deletes a job after HORUS_JOB_RETENTION_DAYS", id)}
	case err != nil:
		return Image{}, &ImageError{Down: true, Why: fmt.Sprintf("horus-db does not answer, so the download route cannot read the job %s. "+
			"Try again when docker exec horus-api horus ready shows horus-db up", id)}
	}
	c, err := ImagePath(j, p)
	if err != nil {
		return Image{}, err
	}
	st, err := os.Stat(filepath.FromSlash(c))
	if err != nil {
		return Image{}, &ImageError{Why: fmt.Sprintf("the file of the job %s is not on the disk", id)}
	}
	if !st.Mode().IsRegular() {
		return Image{}, &ImageError{Why: fmt.Sprintf("the path of the job %s is not a file", id)}
	}
	// The end of the name gives the Content-Type, and a file with another
	// end is never opened (ADR 0049).
	ct, ok := ContentType(c)
	if !ok {
		return Image{}, &ImageError{Why: fmt.Sprintf("the file of the job %s does not end with .png, .wav, .mp3 or .flac, and the download route sends only those", id)}
	}
	f, err := os.Open(filepath.FromSlash(c))
	if err != nil {
		return Image{}, &ImageError{Why: fmt.Sprintf("the file of the job %s is not on the disk", id)}
	}
	return Image{Name: path.Base(c), ContentType: ct, Size: st.Size(), File: f}, nil
}
