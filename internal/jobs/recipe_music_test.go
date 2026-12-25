package jobs

import (
	"strings"
	"testing"
)

// TestMusicRecipeRelations: what makes two calls of generate_music the same
// request, and what does not. Each text is in the fingerprint as the caller
// wrote it, and the three texts stay apart.
func TestMusicRecipeRelations(t *testing.T) {
	seed, bpm := uint64(7), int64(96)
	lang, key := "vi", "G major"
	base := MusicRequest{Workflow: "music-fast", WorkflowRev: "rev", Style: "Acoustic folk", Theme: "a river", Lyrics: "[Verse]\nXin chào\n",
		Seed: &seed, DurationSeconds: 60, Language: &lang, BPM: &bpm, Key: &key}
	fp := func(r MusicRequest) Fingerprint {
		t.Helper()
		f, err := MusicRecipe(r)
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	want := `{"v":2,"tool":"generate_music","workflow":"music-fast","workflow_rev":"rev","style":"Acoustic folk","theme":"a river",` +
		`"lyrics":"[Verse]\nXin chào\n","seed":"7","duration_seconds":60,"language":"vi","bpm":96,"key":"G major"}`
	b := fp(base)
	if b.Text != want || b.Key != "f1:"+b.Hash || len(b.Hash) != 64 {
		t.Fatalf("the fingerprint text:\n got  %s\n want %s\n key %s", b.Text, want, b.Key)
	}
	for name, change := range map[string]func(r *MusicRequest){
		"one more space in the style": func(r *MusicRequest) { r.Style = "Acoustic  folk" },
		"no last line end":            func(r *MusicRequest) { r.Lyrics = "[Verse]\nXin chào" },
		"the theme in the style":      func(r *MusicRequest) { r.Style, r.Theme = "Acoustic folk\na river", "" },
		"another length":              func(r *MusicRequest) { r.DurationSeconds = 61 },
		"no language":                 func(r *MusicRequest) { r.Language = nil },
		"no bpm":                      func(r *MusicRequest) { r.BPM = nil },
		"no key":                      func(r *MusicRequest) { r.Key = nil },
		"another seed":                func(r *MusicRequest) { s := uint64(8); r.Seed = &s },
		"no seed":                     func(r *MusicRequest) { r.Seed = nil },
		"another workflow":            func(r *MusicRequest) { r.Workflow = "music-clear-voice" },
		"a changed workflow":          func(r *MusicRequest) { r.WorkflowRev = "rev2" },
	} {
		r := base
		change(&r)
		if got := fp(r); got.Hash == b.Hash {
			t.Errorf("%s: the same fingerprint", name)
		}
	}
	noSeed := base
	noSeed.Seed = nil
	if got := fp(noSeed); got.Key != "" {
		t.Errorf("no seed and no key of the caller: key %q, want none", got.Key)
	}
	// The key of the caller wins, and it is not the key of generate_image for the same text.
	keyed := base
	keyed.CallerKey = "k"
	image, _ := Recipe(Request{Tool: "generate_image", Workflow: "music-fast", CallerKey: "k"})
	if got := fp(keyed); !strings.HasPrefix(got.Key, "k1:") || got.Key == image.Key || got.Hash != b.Hash {
		t.Errorf("a key of the caller: key %q (generate_image: %q), hash equal %v", got.Key, image.Key, got.Hash == b.Hash)
	}
}
