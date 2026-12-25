package generate

import (
	"errors"
	"math/big"
	"strings"
	"testing"
	"testing/quick"

	"github.com/hieplam/horus/internal/catalog"
	"github.com/hieplam/horus/internal/comfy/comfytest"
	"github.com/hieplam/horus/internal/herr"
)

// shippedMusic reads the shipped music workflow name.
func shippedMusic(t *testing.T, name string) catalog.Music {
	t.Helper()
	w, err := catalog.Get(name)
	if err != nil {
		t.Fatal(err)
	}
	mu, err := catalog.MusicOf(w)
	if err != nil {
		t.Fatal(err)
	}
	return mu
}

// TestStyleTextKeepsTheTexts: for any style and theme, the style text of each
// shipped workflow is the two texts byte for byte, and between them only the
// labels of the manifest and the values of the call.
func TestStyleTextKeepsTheTexts(t *testing.T) {
	fast, clear := shippedMusic(t, "music-fast").StyleText, shippedMusic(t, "music-clear-voice").StyleText
	bpm, key := int64(96), "G major"
	same := func(style, theme string) bool {
		p := MusicPlan{Style: style, Theme: theme, BPM: &bpm, Key: &key}
		none := MusicPlan{Style: style, Theme: theme}
		wantFast, wantClear, wantNone := style, "Global Metadata: 96 BPM. G major. "+style, "Global Metadata: "+style
		if theme != "" {
			wantFast = style + "\n" + theme
			wantClear, wantNone = "Global Metadata: 96 BPM. G major. "+theme+"\n"+style, "Global Metadata: "+theme+"\n"+style
		}
		return styleText(fast, p) == wantFast && styleText(clear, p) == wantClear && styleText(clear, none) == wantNone
	}
	if err := quick.Check(same, &quick.Config{MaxCount: 2000}); err != nil {
		t.Error(err)
	}
	if !same("  Two  spaces,\ta tab\nand a line: Đàn tranh, sáo trúc ", "") || !same("nhạc", "\nmột buổi sáng ") {
		t.Error("a text of the caller changed")
	}
}

// TestPlanMusicLimits: the last value that passes and the first that fails, at
// each limit of the shipped manifests.
func TestPlanMusicLimits(t *testing.T) {
	str := func(s string) *string { return &s }
	chars := func(n int64) string { return strings.Repeat("ạ", int(n)) }
	for _, name := range []string{"music-fast", "music-clear-voice"} {
		mu := shippedMusic(t, name)
		type req = MusicRequest
		for _, c := range []struct {
			what  string
			r     req
			field string // "" passes
		}{
			{"a call with a style alone", req{}, ""},
			{"the longest style", req{Style: chars(mu.Style.MaxChars)}, ""},
			{"a style of one character more", req{Style: chars(mu.Style.MaxChars + 1)}, "style"},
			{"a style of spaces", req{Style: " \n "}, "style"},
			{"the longest theme", req{Theme: chars(mu.Theme.MaxChars)}, ""},
			{"a theme of one character more", req{Theme: chars(mu.Theme.MaxChars + 1)}, "theme"},
			{"the longest lyrics", req{Lyrics: chars(mu.Lyrics.MaxChars)}, ""},
			{"lyrics of one character more", req{Lyrics: chars(mu.Lyrics.MaxChars + 1)}, "lyrics"},
			{"the shortest song", req{DurationSeconds: mu.Output.MinSeconds}, ""},
			{"a shorter song", req{DurationSeconds: mu.Output.MinSeconds - 0.1}, "duration_seconds"},
			{"300 seconds", req{DurationSeconds: int64(300)}, ""},
			{"300.1 seconds", req{DurationSeconds: 300.1}, "duration_seconds"},
			{"301 seconds", req{DurationSeconds: int64(301)}, "duration_seconds"},
			{"the least bpm", req{BPM: mu.BPM.Min}, ""},
			{"a lower bpm", req{BPM: mu.BPM.Min - 1}, "bpm"},
			{"the most bpm", req{BPM: mu.BPM.Max}, ""},
			{"a higher bpm", req{BPM: mu.BPM.Max + 1}, "bpm"},
			{"a bpm over 64 bits", req{BPM: maxSeed}, "bpm"},
			{"a key of the list", req{Key: str(mu.Keys[0])}, ""},
			{"H minor", req{Key: str("H minor")}, "key"},
			{"the language xx", req{Language: str("xx")}, "language"},
			{"the largest seed", req{Seed: new(big.Int).Sub(maxSeed, big.NewInt(1))}, ""},
			{"a seed of 2^64", req{Seed: maxSeed}, "seed"},
			{"a seed of -1", req{Seed: int64(-1)}, "seed"},
		} {
			if c.r.Style == "" {
				c.r.Style = "folk"
			}
			_, err := planMusic(mu, c.r)
			var e *herr.Error
			switch {
			case c.field == "" && err != nil:
				t.Errorf("%s, %s: %v, want a pass", name, c.what, err)
			case c.field == "":
			case !errors.As(err, &e) || e.Code != "INVALID_ARGUMENT" || e.Details["field"] != c.field || e.Details["got"] == nil || e.NextStep == "" ||
				(e.Details["allowed"] == nil && (e.Details["min"] == nil || e.Details["max"] == nil)):
				t.Errorf("%s, %s: %v with %v, want INVALID_ARGUMENT with the field %s, got and the limit", name, c.what, err, e, c.field)
			}
		}
	}
}

// TestPlanMusicDefaults: a call with a style alone gets the defaults of the
// manifest, and music-clear-voice refuses each language.
func TestPlanMusicDefaults(t *testing.T) {
	p, err := planMusic(shippedMusic(t, "music-fast"), MusicRequest{Style: "folk"})
	if err != nil || p.DurationSeconds != 120 || *p.BPM != 120 || *p.Key != "C major" || *p.Language != "unknown" {
		t.Errorf("music-fast: %+v, %v", p, err)
	}
	mu := shippedMusic(t, "music-clear-voice")
	p, err = planMusic(mu, MusicRequest{Style: "folk"})
	if err != nil || p.DurationSeconds != 60 || p.BPM != nil || p.Key != nil || p.Language != nil {
		t.Errorf("music-clear-voice: %+v, %v", p, err)
	}
	vi := "vi"
	var e *herr.Error
	if _, err := planMusic(mu, MusicRequest{Style: "folk", Language: &vi}); !errors.As(err, &e) || !strings.Contains(e.NextStep, "Remove language") {
		t.Errorf("a language for a workflow that takes none: %v", err)
	}
}

// TestFlacSeconds reads the length of a FLAC header. The first header is of a
// file that ComfyUI 0.50.0 wrote for a song of 120 seconds.
func TestFlacSeconds(t *testing.T) {
	real := append([]byte("fLaC\x00\x00\x00\x22\x12\x00\x12\x00\x00\x09\xb9\x00\x37\xc2\x0b\xb8\x02\xf0\x00\x57\xe4\x00"), make([]byte, 16)...)
	if s, err := flacSeconds(real); err != nil || s != 120 {
		t.Errorf("the header of ComfyUI: %v s, %v; want 120", s, err)
	}
	for _, want := range []float64{2, 48, 59.96, 300} {
		if s, err := flacSeconds(comfytest.FLAC(want)); err != nil || s != want {
			t.Errorf("%v s, %v; want %v", s, err, want)
		}
	}
	unknown := append([]byte(nil), real...)
	copy(unknown[22:], []byte{0, 0, 0, 0})
	for name, data := range map[string][]byte{
		"an empty file": nil, "an MP3 file": append([]byte("ID3\x04"), make([]byte, 60)...), "a cut header": real[:30],
		"another first block": append([]byte("fLaC\x04"), real[5:]...), "an unknown count": unknown,
	} {
		if s, err := flacSeconds(data); err == nil {
			t.Errorf("%s: %v s, want an error", name, s)
		}
	}
}

// TestCheckLengthLimit is the lower limit of the length of the spec (the
// limits of the audio check): 80.0 % passes, 79.9 % fails.
func TestCheckLengthLimit(t *testing.T) {
	for _, c := range []struct {
		got, requested float64
		short          bool
	}{{48, 60, false}, {47.94, 60, true}, {240, 300, false}, {239.7, 300, true}, {8, 10, false}, {7.99, 10, true}, {2, 60, true}, {61, 60, false}} {
		err := checkLength(c.got, c.requested, "job-1")
		var e *herr.Error
		if c.short != (err != nil) || (err != nil && (!errors.As(err, &e) || e.Code != "GENERATION_FAILED" || e.Info().ActionBy != "retry" || e.Details["requested_seconds"] != c.requested)) {
			t.Errorf("%g of %g s: %v, want short %v", c.got, c.requested, err, c.short)
		}
	}
}
