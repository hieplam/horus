// The upload route POST /uploads of horus api (spec
// docs/specs/2026-12-22-edit-image.md; ADR 0061). It takes the bytes of one
// image and answers with the id of the upload. A caller that has no file in
// common with horus (an agent of the stack, an agent on another device) gives
// that id to edit_image as the argument image.
//
// The route is on the main listener and on the LAN listener, behind the
// checks of the download route, in the same order: the Host header (403), the
// Origin header (403) and the bearer token (401). The body is the image
// itself: horus reads its type from its bytes. A body above
// HORUS_UPLOAD_MAX_BYTES gets 413, and a body that is not a PNG, a JPEG or a
// WebP file gets 415. The route takes no file name and no path.
package mcpserver

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/hieplam/horus/internal/generate"
	"github.com/hieplam/horus/internal/jobs"
	"github.com/hieplam/horus/internal/settings"
)

// UploadsPath is the path of the upload route.
const UploadsPath = "/uploads"

// uploadURL is the URL of the upload route at host, for the text of a
// next_step.
func uploadURL(host string) string { return "http://" + host + UploadsPath }

// NewUploads gives the handler of the upload route on the listener of c.
func NewUploads(c HTTPConfig) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if code, why := refuseUpload(r, c); code != 0 {
			if code == http.StatusUnauthorized {
				w.Header().Set("WWW-Authenticate", `Bearer realm="horus"`)
			}
			http.Error(w, why, code)
			return
		}
		if r.URL.Path != UploadsPath {
			http.NotFound(w, r)
			return
		}
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			http.Error(w, "horus api: the upload route takes POST with the bytes of one image as the body", http.StatusMethodNotAllowed)
			return
		}
		id, err := jobs.NewID(time.Now(), rand.Reader)
		if err != nil {
			http.Error(w, "horus api: "+err.Error(), http.StatusInternalServerError)
			return
		}
		limit := settings.UploadMaxBytes()
		in, err := generate.SaveInput(id, http.MaxBytesReader(w, r.Body, limit+1), limit)
		var tooLarge *http.MaxBytesError
		switch {
		case errors.Is(err, generate.ErrInputTooLarge) || errors.As(err, &tooLarge):
			http.Error(w, "horus api: the image has more bytes than HORUS_UPLOAD_MAX_BYTES ("+wholeNumber(limit)+")", http.StatusRequestEntityTooLarge)
			return
		case errors.Is(err, generate.ErrInputNotImage):
			http.Error(w, "horus api: the body is not a PNG, a JPEG or a WebP file. Send the bytes of the image as the body, not a form", http.StatusUnsupportedMediaType)
			return
		case err != nil:
			logf("WARNING", "the upload %s failed: %v", id, err)
			http.Error(w, "horus api: horus could not save the image: "+err.Error(), http.StatusInternalServerError)
			return
		}
		logf("INFO", "upload %s: %d bytes, %d x %d", in.ID, in.Bytes, in.Width, in.Height)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(in)
	})
}

// refuseUpload gives the status code and the text of the first check of the
// upload route that fails, or 0: the checks of the download route.
func refuseUpload(r *http.Request, c HTTPConfig) (int, string) {
	if code, why := refuseHost(r, c, "the upload route"); code != 0 {
		return code, why
	}
	return refuseToken(r, c, "the upload route")
}
