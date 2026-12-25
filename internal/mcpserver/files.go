// The download route GET /files/<job id> of horus api (spec
// docs/specs/2026-12-03-home-network.md, "The download route"; ADR 0046). It
// sends the file of one job of a tool that makes a file, when the job
// succeeded (ADR 0049 and ADR 0068), so that an agent on another device gets the PNG or
// the audio file on its own disk. It is on the main
// listener and on the LAN listener, behind the checks of /mcp of its
// listener, in the same order: the Host header (403), the Origin header
// (403) and the bearer token (401). It has no readiness gate, but it reads
// the job store: 503 when horus-db does not answer. Each other refusal is
// 404 with a text that says which check failed, and horus reads no file
// before the checks of the job pass (jobs.Service.Image). The route takes a
// job id, never a path, and never lists a folder.
package mcpserver

import (
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/hieplam/horus/internal/httpguard"
	"github.com/hieplam/horus/internal/jobs"
)

// FilesPrefix is the path of the download route before the job id.
const FilesPrefix = "/files/"

// downloadURL is the value of download_url of a call over HTTP: the URL of
// the download route for the job id at host, the Host header of the call.
// nil without a host: a call over stdio, or on the direct path.
func downloadURL(host, id string) *string {
	if host == "" || id == "" {
		return nil
	}
	return ptr("http://" + host + FilesPrefix + id)
}

// NewFiles gives the handler of the download route on the listener of c,
// for the jobs of q (the job queue of the stack).
func NewFiles(q *Queue, c HTTPConfig) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+FilesPrefix+"{id}", func(w http.ResponseWriter, r *http.Request) { q.serveImage(w, r, r.PathValue("id")) })
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if code, why := refuseFile(r, c); code != 0 {
			if code == http.StatusUnauthorized {
				w.Header().Set("WWW-Authenticate", `Bearer realm="horus"`)
			}
			http.Error(w, why, code)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

// refuseFile gives the status code and the text of the first check of the
// download route that fails, or 0. The checks of the Host header and the
// Origin header are those of /mcp. The bearer token is checked only when
// HORUS_API_TOKEN is set: with no token, the route serves each file (ADR
// 0054).
func refuseFile(r *http.Request, c HTTPConfig) (int, string) {
	if code, why := refuseHost(r, c, "the download route"); code != 0 {
		return code, why
	}
	return refuseToken(r, c, "the download route")
}

// refuseToken is the token check of the download route and of the upload
// route: 401 for a request without the bearer token, when HORUS_API_TOKEN is
// set.
func refuseToken(r *http.Request, c HTTPConfig, route string) (int, string) {
	if c.Token != "" && !httpguard.BearerMatches(r.Header.Get("Authorization"), c.Token) {
		return http.StatusUnauthorized, "horus api: " + route + " needs the header Authorization: Bearer <HORUS_API_TOKEN>"
	}
	return 0, ""
}

// wholeNumber is n as decimal text.
func wholeNumber(n int64) string { return strconv.FormatInt(n, 10) }

// serveImage sends the file of the job id, or the refusal of
// jobs.Service.Image.
func (q *Queue) serveImage(w http.ResponseWriter, r *http.Request, id string) {
	if q == nil || q.Jobs == nil {
		http.Error(w, "horus api: the download route needs the job queue of the stack", http.StatusNotFound)
		return
	}
	img, err := q.Jobs.Image(r.Context(), id, q.Paths)
	var ie *jobs.ImageError
	switch {
	case errors.As(err, &ie) && ie.Down:
		http.Error(w, "horus api: "+ie.Why, http.StatusServiceUnavailable)
		return
	case err != nil:
		http.Error(w, "horus api: "+err.Error(), http.StatusNotFound)
		return
	}
	defer img.File.Close()
	h := w.Header()
	h.Set("Content-Type", img.ContentType)
	h.Set("Content-Length", strconv.FormatInt(img.Size, 10))
	h.Set("Content-Disposition", `attachment; filename="`+fileName(img.Name)+`"`)
	w.WriteHeader(http.StatusOK)
	if r.Method == http.MethodHead {
		return
	}
	n, err := io.CopyN(w, img.File, img.Size)
	logf("INFO", "download of the file of job %s: %d of %d bytes sent %v", id, n, img.Size, errText(err))
}

// fileName is the file name of a PNG for a quoted string of the header
// Content-Disposition: each '"', '\' and control character becomes '_'.
func fileName(name string) string {
	return strings.Map(func(r rune) rune {
		if r == '"' || r == '\\' || r < 0x20 || r == 0x7f {
			return '_'
		}
		return r
	}, name)
}

// errText is "" for no error, else the error after a colon.
func errText(err error) string {
	if err == nil {
		return ""
	}
	return ": " + err.Error()
}
