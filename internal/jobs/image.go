// The PNG of a job for the download route GET /files/<job id> of horus api
// (spec docs/specs/2026-12-03-home-network.md, "The download route"; ADR
// 0046). The route gives a job id, never a path. Image checks the form of
// the id, reads the job, checks that it is a job of generate_image that
// succeeded and that its PNG is in a shared folder, and only then opens the
// file.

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

// Image is the PNG of one job of generate_image that succeeded.
type Image struct {
	// Name is the file name of the PNG, for the header Content-Disposition.
	Name string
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

// ImagePath gives the container path of the PNG of the job j, after the
// clean of the path: j is a job of generate_image in the state succeeded,
// and the path of its result is in a shared folder of p. Else it gives an
// *ImageError that says which check failed. It reads no file.
func ImagePath(j jobdata.Job, p Paths) (string, error) {
	switch {
	case j.Tool != jobdata.ToolImage:
		return "", &ImageError{Why: fmt.Sprintf("the job %s is a job of %s, not of generate_image", j.ID, j.Tool)}
	case j.State != jobdata.Succeeded:
		return "", &ImageError{Why: fmt.Sprintf("the job %s is %s, not succeeded: download its PNG after generate_image returns", j.ID, j.State)}
	}
	var r struct {
		Path string `json:"path"`
	}
	if err := json.Unmarshal(j.Result, &r); err != nil || r.Path == "" {
		return "", &ImageError{Why: fmt.Sprintf("the result of the job %s has no path of a PNG", j.ID)}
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
	return "", &ImageError{Why: fmt.Sprintf("the PNG of the job %s is not in a shared folder of HORUS_SHARED_DIRS", j.ID)}
}

// Image gives the PNG of the job id, open, for the download route. An id
// that is not in the form of NewID, an unknown job, a job that is not a
// job of generate_image in the state succeeded, a path out of the shared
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
	f, err := os.Open(filepath.FromSlash(c))
	if err != nil {
		return Image{}, &ImageError{Why: fmt.Sprintf("the PNG of the job %s is not on the disk", id)}
	}
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		f.Close()
		return Image{}, &ImageError{Why: fmt.Sprintf("the path of the job %s is not a file", id)}
	}
	return Image{Name: path.Base(c), Size: st.Size(), File: f}, nil
}
