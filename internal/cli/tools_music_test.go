package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// TestGenerateMusicGivesTheFlagsToTheTool: a flag that is absent is absent in
// the call, and a text of a file keeps its lines.
func TestGenerateMusicGivesTheFlagsToTheTool(t *testing.T) {
	lyrics := filepath.Join(t.TempDir(), "lyrics.txt")
	if err := os.WriteFile(lyrics, []byte("[Verse]\nTrời vừa  sáng\n\n[Chorus]\nƠi\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		args  []string
		stdin string
		want  map[string]any
	}{
		{[]string{"-workflow", "music-fast", "-style", "folk"}, "", map[string]any{"workflow": "music-fast", "style": "folk"}},
		{[]string{"-workflow", "music-fast", "-style-file", "-", "-theme", "hope", "-lyrics-file", lyrics, "-duration-seconds", "62.5", "-language", "vi",
			"-bpm", "96", "-key", "G major", "-seed", "7", "-idempotency-key", "k"}, "folk, guitar\n",
			map[string]any{"workflow": "music-fast", "style": "folk, guitar", "theme": "hope", "lyrics": "[Verse]\nTrời vừa  sáng\n\n[Chorus]\nƠi",
				"duration_seconds": 62.5, "language": "vi", "bpm": int64(96), "key": "G major", "seed": int64(7), "idempotency_key": "k"}},
	} {
		f := &fakeTools{answer: okEnvelope}
		var out, errOut bytes.Buffer
		if code := GenerateMusic(context.Background(), c.args, strings.NewReader(c.stdin), &out, &errOut, f.call); code != 0 {
			t.Fatalf("exit %d: %s", code, errOut.String())
		}
		if got := f.calls[0]; got.Tool != "generate_music" || got.Command != "horus generate-music" || !reflect.DeepEqual(got.Args, c.want) {
			t.Errorf("the call %s %v, want %v", got.Tool, got.Args, c.want)
		}
	}
}

// TestGenerateMusicRefusesWrongFlags: exit code 2, and no call.
func TestGenerateMusicRefusesWrongFlags(t *testing.T) {
	for _, args := range [][]string{
		{"-style", "x", "-duration-seconds", "long"}, {"-style", "x", "-duration-seconds", "NaN"}, {"-style", "x", "-bpm", "96.5"}, {"-style", "x", "-seed", "a"},
		{}, {"-style", "x", "-style-file", "y"}, {"-style", "x", "-theme", "a", "-theme-file", "b"},
		{"-style", "x", "-theme-file", "-", "-lyrics-file", "-"},
	} {
		f := &fakeTools{answer: okEnvelope}
		var out, errOut bytes.Buffer
		all := append([]string{"-workflow", "music-fast"}, args...)
		if code := GenerateMusic(context.Background(), all, strings.NewReader(""), &out, &errOut, f.call); code != 2 || len(f.calls) != 0 || out.Len() != 0 {
			t.Errorf("%v: exit %d, %d calls, output %q; want 2, 0 calls and no output", args, code, len(f.calls), out.String())
		}
	}
}
