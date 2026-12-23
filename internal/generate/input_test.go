package generate

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/hieplam/horus/internal/settings"
)

// TestImageSizeOfEachType: the size of files that Pillow wrote as 37 x 23
// pixels (source: the file names of testdata, made with Image.new((37, 23))).
func TestImageSizeOfEachType(t *testing.T) {
	for _, name := range []string{"size-37x23.png", "size-37x23.jpg", "size-37x23-lossy.webp", "size-37x23-lossless.webp", "size-37x23-alpha.webp"} {
		data, err := os.ReadFile(filepath.Join("testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		if w, h := ImageSize(data); w != 37 || h != 23 {
			t.Errorf("%s: %d x %d, want 37 x 23", name, w, h)
		}
	}
	if w, h := ImageSize([]byte("RIFF\x00\x00\x00\x00WEBPVP8 short")); w != 0 || h != 0 {
		t.Errorf("a WebP file that ends too soon: %d x %d, want 0 x 0", w, h)
	}
}

func useOutputDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("HORUS_OUTPUT_DIR", dir)
	settings.Reset()
	t.Cleanup(settings.Reset)
	return dir
}

// TestSaveInputKeepsTheBytesUnderTheID: the file has the id as its name and
// the type of its bytes as its ending, FindInput finds it, and the answer has
// the SHA-256 and the size.
func TestSaveInputKeepsTheBytesUnderTheID(t *testing.T) {
	dir := useOutputDir(t)
	data, err := os.ReadFile(filepath.Join("testdata", "size-37x23.jpg"))
	if err != nil {
		t.Fatal(err)
	}
	const id = "01941f2a-0000-7000-8000-000000000001"
	in, err := SaveInput(id, bytes.NewReader(data), int64(len(data))) // the last size that passes
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	want := Input{ID: id, Bytes: int64(len(data)), SHA256: hex.EncodeToString(sum[:]), Width: 37, Height: 23, Path: filepath.Join(dir, "uploads", id+".jpg")}
	if in != want {
		t.Fatalf("got  %+v\nwant %+v", in, want)
	}
	if got, _ := os.ReadFile(in.Path); !bytes.Equal(got, data) {
		t.Fatalf("the file does not hold the bytes of the upload")
	}
	if p, ok := FindInput(id); !ok || p != in.Path {
		t.Fatalf("FindInput: %q %v", p, ok)
	}
	if _, ok := FindInput("01941f2a-0000-7000-8000-000000000002"); ok {
		t.Fatalf("FindInput finds an id with no upload")
	}

	// The first size that fails, and a body that is not an image: no file.
	for name, c := range map[string]struct {
		body  []byte
		limit int64
		want  error
	}{
		"one byte above the limit": {data, int64(len(data)) - 1, ErrInputTooLarge},
		"text":                     {[]byte("this is text"), 100, ErrInputNotImage},
		"no bytes":                 {nil, 100, ErrInputNotImage},
	} {
		const other = "01941f2a-0000-7000-8000-000000000003"
		if _, err := SaveInput(other, bytes.NewReader(c.body), c.limit); !errors.Is(err, c.want) {
			t.Errorf("%s: error %v, want %v", name, err, c.want)
		}
		if _, ok := FindInput(other); ok {
			t.Errorf("%s: a refused upload left a file", name)
		}
	}
}

// TestDeleteOldInputs: only a file that is older than the age goes.
func TestDeleteOldInputs(t *testing.T) {
	useOutputDir(t)
	data, _ := os.ReadFile(filepath.Join("testdata", "size-37x23.png"))
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	ids := map[string]time.Duration{ // the id and the age of its file
		"01941f2a-0000-7000-8000-00000000000a": 30*24*time.Hour + time.Second, // the first age that goes
		"01941f2a-0000-7000-8000-00000000000b": 30 * 24 * time.Hour,           // the last age that stays
		"01941f2a-0000-7000-8000-00000000000c": time.Minute,
	}
	for id, age := range ids {
		in, err := SaveInput(id, bytes.NewReader(data), 1000)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(in.Path, now.Add(-age), now.Add(-age)); err != nil {
			t.Fatal(err)
		}
	}
	n, err := DeleteOldInputs(30*24*time.Hour, now)
	if err != nil || n != 1 {
		t.Fatalf("deleted %d files, error %v; want 1", n, err)
	}
	for id, age := range ids {
		if _, ok := FindInput(id); ok != (age <= 30*24*time.Hour) {
			t.Errorf("the upload of the age %s: there=%v", age, ok)
		}
	}
	if n, err := DeleteOldInputs(time.Hour, now.Add(-365*24*time.Hour)); err != nil || n != 0 {
		t.Errorf("a clock before the files: deleted %d, error %v", n, err)
	}
}
