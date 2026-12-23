// The input images that a caller uploads (ADR 0061). horus api saves an
// upload in the folder uploads of the output folder, which is in a shared
// folder of the stack, so that horus worker reads the same file. The file
// name is the id of the upload and the ending of the image type. The caller
// gives no name and no path.
package generate

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"image"
	_ "image/jpeg" // the size of a JPEG file
	_ "image/png"  // the size of a PNG file
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/hieplam/horus/internal/settings"
)

// Input is one saved input image.
type Input struct {
	ID     string `json:"id"`
	Bytes  int64  `json:"bytes"`
	SHA256 string `json:"sha256"`
	// Width and Height are the pixels of the image, or 0 when horus cannot
	// read them.
	Width  int `json:"width"`
	Height int `json:"height"`
	// Path is the file of the image on the machine of horus. A caller does
	// not get it.
	Path string `json:"-"`
}

// The two refusals of SaveInput.
var (
	// ErrInputTooLarge: the body has more bytes than the limit.
	ErrInputTooLarge = errors.New("the image has more bytes than the limit")
	// ErrInputNotImage: the body is not a PNG, a JPEG or a WebP file.
	ErrInputNotImage = errors.New("the body is not a PNG, a JPEG or a WebP file")
)

// InputDir is the folder of the input images: uploads in the output folder.
func InputDir() string { return filepath.Join(settings.OutputDir(), "uploads") }

// SaveInput reads at most limit bytes of body and saves them as the input
// image id. A longer body gives ErrInputTooLarge, and a body that is not an
// image gives ErrInputNotImage: then no file is written.
func SaveInput(id string, body io.Reader, limit int64) (Input, error) {
	data, err := io.ReadAll(io.LimitReader(body, limit+1))
	if err != nil {
		return Input{}, err
	}
	if int64(len(data)) > limit {
		return Input{}, ErrInputTooLarge
	}
	ext, ok := ImageType(data)
	if !ok {
		return Input{}, ErrInputNotImage
	}
	dir := InputDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return Input{}, err
	}
	p := filepath.Join(dir, id+ext)
	tmp := p + ".part"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return Input{}, err
	}
	if err := os.Rename(tmp, p); err != nil {
		return Input{}, err
	}
	sum := sha256.Sum256(data)
	w, h := ImageSize(data)
	return Input{ID: id, Bytes: int64(len(data)), SHA256: hex.EncodeToString(sum[:]), Width: w, Height: h, Path: p}, nil
}

// FindInput gives the file of the input image id, and false when no upload
// has that id. id is an id of jobs.NewID: the caller of FindInput checks its
// form, so that no part of a path comes from a caller.
func FindInput(id string) (string, bool) {
	for _, ext := range []string{".png", ".jpg", ".webp"} {
		p := filepath.Join(InputDir(), id+ext)
		if st, err := os.Stat(p); err == nil && st.Mode().IsRegular() {
			return p, true
		}
	}
	return "", false
}

// DeleteOldInputs deletes each input image that was saved more than age
// before now, and gives the count. A folder that is not there has no file.
func DeleteOldInputs(age time.Duration, now time.Time) (int, error) {
	entries, err := os.ReadDir(InputDir())
	if os.IsNotExist(err) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	n := 0
	for _, e := range entries {
		info, err := e.Info()
		if err != nil || !info.Mode().IsRegular() || now.Sub(info.ModTime()) <= age {
			continue
		}
		if err := os.Remove(filepath.Join(InputDir(), e.Name())); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

// ImageSize gives the pixels of a PNG, a JPEG or a WebP file from its first
// bytes, or 0 and 0 when it cannot read them. It decodes no pixel.
func ImageSize(data []byte) (width, height int) {
	if ext, _ := ImageType(data); ext == ".webp" {
		return webpSize(data)
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return 0, 0
	}
	return cfg.Width, cfg.Height
}

// webpSize reads the size from the first chunk of a WebP file: VP8 (lossy),
// VP8L (lossless) or VP8X (extended).
func webpSize(d []byte) (int, int) {
	if len(d) < 30 {
		return 0, 0
	}
	switch string(d[12:16]) {
	case "VP8 ":
		if d[23] != 0x9d || d[24] != 0x01 || d[25] != 0x2a {
			return 0, 0
		}
		return int(binary.LittleEndian.Uint16(d[26:28]) & 0x3fff), int(binary.LittleEndian.Uint16(d[28:30]) & 0x3fff)
	case "VP8L":
		if d[20] != 0x2f {
			return 0, 0
		}
		b := binary.LittleEndian.Uint32(d[21:25])
		return int(b&0x3fff) + 1, int((b>>14)&0x3fff) + 1
	case "VP8X":
		w := int(d[24]) | int(d[25])<<8 | int(d[26])<<16
		h := int(d[27]) | int(d[28])<<8 | int(d[29])<<16
		return w + 1, h + 1
	}
	return 0, 0
}
