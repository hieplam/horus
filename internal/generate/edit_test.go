package generate

import (
	"bytes"
	"math/rand"
	"testing"
)

// TestImageTypeReadsOnlyTheBytes: the three types by their first bytes.
func TestImageTypeReadsOnlyTheBytes(t *testing.T) {
	for _, c := range []struct {
		head string
		ext  string
	}{
		{"\x89PNG\r\n\x1a\n\x00\x00", ".png"},
		{"\xff\xd8\xff\xe0\x00\x10JFIF", ".jpg"},
		{"RIFF\x24\x00\x00\x00WEBPVP8 ", ".webp"},
		{"RIFF\x24\x00\x00\x00WAVEfmt ", ""},
		{"GIF89a", ""},
		{"%PDF-1.7", ""},
		{"", ""},
	} {
		if ext, ok := ImageType([]byte(c.head)); ext != c.ext || ok != (c.ext != "") {
			t.Errorf("ImageType(%q) = %q %v, want %q", c.head, ext, ok, c.ext)
		}
	}
}

// TestImageTypeKeepsTheContract is a property test: for 2000 byte strings
// from a fixed seed, ImageType says yes exactly when the bytes start with
// one of the three signatures, whatever comes after. A failure prints the
// bytes.
func TestImageTypeKeepsTheContract(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	heads := [][]byte{[]byte("\x89PNG\r\n\x1a\n"), []byte("\xff\xd8\xff"), []byte("RIFF????WEBP")}
	for i := 0; i < 2000; i++ {
		data := make([]byte, rng.Intn(40))
		rng.Read(data)
		want := ""
		switch pick := rng.Intn(6); {
		case pick < 3: // a signature, then the random bytes
			head := append([]byte(nil), heads[pick]...)
			if pick == 2 {
				rng.Read(head[4:8]) // the size field of a RIFF file is any 4 bytes
			}
			data, want = append(head, data...), []string{".png", ".jpg", ".webp"}[pick]
		case pick == 3 && len(data) > 0: // a signature with one wrong byte
			head := append([]byte(nil), heads[rng.Intn(2)]...)
			head[rng.Intn(len(head))] ^= 0x01
			data = append(head, data...)
		}
		if want == "" && (bytes.HasPrefix(data, heads[0]) || bytes.HasPrefix(data, heads[1]) ||
			(len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP")) {
			continue // random bytes that are a signature by chance
		}
		if ext, ok := ImageType(data); ext != want || ok != (want != "") {
			t.Fatalf("ImageType(%q) = %q %v, want %q", data, ext, ok, want)
		}
	}
}
