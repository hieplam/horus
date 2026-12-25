package jobs_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hieplam/horus/internal/brokertest"
	"github.com/hieplam/horus/internal/jobdata"
	"github.com/hieplam/horus/internal/jobs"
	"github.com/hieplam/horus/internal/settings"
)

// imageJob is a job of generate_image that succeeded with the PNG at p.
func imageJob(id, p string) jobdata.Job {
	result, _ := json.Marshal(map[string]any{"path": p})
	return jobdata.Job{ID: id, Tool: jobdata.ToolImage, State: jobdata.Succeeded, Result: result}
}

// TestImagePath: the pure checks of the download route. Only a job of
// generate_image in the state succeeded, whose PNG is in a shared folder
// after the clean of the path, gives a path.
func TestImagePath(t *testing.T) {
	p := jobs.PathsOf([]settings.SharedDir{{Host: `C:\Users\you\Pictures\horus`, Container: "/shared/horus"}}, "windows")
	const id = "01a1f866-0d00-7fff-bfff-ffffffffffff"
	speech := imageJob(id, "/shared/horus/a.png")
	speech.Tool = "generate_other"
	running := imageJob(id, "/shared/horus/a.png")
	running.State = jobdata.Running
	noResult := imageJob(id, "")
	noResult.Result = nil
	for _, c := range []struct {
		name string
		job  jobdata.Job
		want string // "" for a refusal
		why  string
	}{
		{"a PNG in the shared folder", imageJob(id, "/shared/horus/covers/a.png"), "/shared/horus/covers/a.png", ""},
		{"a path with . and //", imageJob(id, "/shared/horus/./covers//a.png"), "/shared/horus/covers/a.png", ""},
		{"a job of another tool", speech, "", "is a job of generate_other, not of generate_image, edit_image, generate_speech or generate_music"},
		{"a running job", running, "", "is running, not succeeded"},
		{"no result", noResult, "", "has no path of a PNG"},
		{"a path outside", imageJob(id, "/etc/passwd"), "", "is not in a shared folder"},
		{"a path that leaves with ..", imageJob(id, "/shared/horus/../../etc/passwd"), "", "is not in a shared folder"},
		{"a folder whose name starts with the shared folder", imageJob(id, "/shared/horus-other/a.png"), "", "is not in a shared folder"},
		{"the shared folder itself", imageJob(id, "/shared/horus"), "", "is not in a shared folder"},
		{"a relative path", imageJob(id, "shared/horus/a.png"), "", "is not in a shared folder"},
	} {
		got, err := jobs.ImagePath(c.job, p)
		var ie *jobs.ImageError
		switch {
		case c.want != "" && (err != nil || got != c.want):
			t.Errorf("%s: %q %v, want %q", c.name, got, err, c.want)
		case c.want == "" && (!errors.As(err, &ie) || ie.Down || !strings.Contains(ie.Why, c.why) || got != ""):
			t.Errorf("%s: %q %v, want an *ImageError that says %q", c.name, got, err, c.why)
		}
	}
	if _, err := jobs.ImagePath(imageJob(id, "/shared/horus/a.png"), jobs.Paths{}); err == nil {
		t.Error("no shared folder: a path, want a refusal")
	}
}

// TestIsID: the form of an id of NewID, and nothing else.
func TestIsID(t *testing.T) {
	id, err := jobs.NewID(t0, bytes.NewReader(make([]byte, 10)))
	if err != nil || !jobs.IsID(id) {
		t.Fatalf("an id of NewID %q: not an id (%v)", id, err)
	}
	for _, bad := range []string{"", strings.ToUpper(id), id + "/", "../" + id, id[:35], "01a1f866-0d00-4fff-bfff-ffffffffffff",
		"01a1f866-0d00-7fff-7fff-ffffffffffff", "..%2F..%2Fetc%2Fpasswd", "/shared/horus/a.png"} {
		if jobs.IsID(bad) {
			t.Errorf("%q is an id, want not", bad)
		}
	}
}

// countGets is a job store that counts the calls of Get.
type countGets struct {
	jobs.Store
	n int
}

func (c *countGets) Get(ctx context.Context, id string) (jobdata.Job, error) {
	c.n++
	return c.Store.Get(ctx, id)
}

// TestServiceImage: Image opens the PNG of a job that passed the checks, and
// gives its name and size. An id that is not in the form of NewID reads
// neither the job store nor the disk. An unknown job, a missing file and a
// folder each give a refusal.
func TestServiceImage(t *testing.T) {
	dir := filepath.ToSlash(t.TempDir())
	p := jobs.PathsOf([]settings.SharedDir{{Host: "/home/you/horus", Container: dir}}, "linux")
	png := []byte("\x89PNG\r\n\x1a\nbody")
	if err := os.WriteFile(dir+"/a.png", png, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(dir+"/sub", 0o755); err != nil {
		t.Fatal(err)
	}
	store := &countGets{Store: brokertest.NewStore()}
	svc := jobs.New(store, brokertest.NewBroker(), jobs.Config{})
	ctx := context.Background()
	ids := map[string]string{}
	for _, name := range []string{"a.png", "gone.png", "sub"} {
		id, err := jobs.NewID(t0, bytes.NewReader([]byte(name+"0123456789")))
		if err != nil {
			t.Fatal(err)
		}
		if err := store.Insert(ctx, imageJob(id, dir+"/"+name)); err != nil {
			t.Fatal(err)
		}
		ids[name] = id
	}

	img, err := svc.Image(ctx, ids["a.png"], p)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(img.File)
	img.File.Close()
	if img.Name != "a.png" || img.Size != int64(len(png)) || !bytes.Equal(body, png) {
		t.Errorf("the image %q %d %q", img.Name, img.Size, body)
	}

	before := store.n
	if _, err := svc.Image(ctx, "../../etc/passwd", p); err == nil || store.n != before {
		t.Errorf("an id with path characters: %v, %d reads of the job store, want a refusal and none", err, store.n-before)
	}
	unknown, _ := jobs.NewID(t0, bytes.NewReader(make([]byte, 10)))
	for _, c := range []struct{ name, id, why string }{
		{"an unknown job", unknown, "no job has the id"},
		{"a missing file", ids["gone.png"], "is not on the disk"},
		{"a folder", ids["sub"], "is not a file"},
	} {
		_, err := svc.Image(ctx, c.id, p)
		var ie *jobs.ImageError
		if !errors.As(err, &ie) || ie.Down || !strings.Contains(ie.Why, c.why) {
			t.Errorf("%s: %v, want a refusal that says %q", c.name, err, c.why)
		}
	}
}
