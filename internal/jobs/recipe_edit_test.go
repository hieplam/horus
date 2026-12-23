package jobs

import (
	"strings"
	"testing"
)

// TestEditRecipeRelations: what makes two calls of edit_image the same
// request, and what does not. The fingerprint holds the SHA-256 of the
// image, so the same image by a path, an upload id or a job id is the same
// request (ADR 0061).
func TestEditRecipeRelations(t *testing.T) {
	seed := uint64(7)
	base := EditRequest{Workflow: "image-edit", WorkflowRev: "rev", Instruction: "Remove the fold.", Seed: &seed, Megapixels: 4.0, ImageSHA256: "aa"}
	fp := func(r EditRequest) Fingerprint {
		t.Helper()
		f, err := EditRecipe(r)
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	want := `{"v":2,"tool":"edit_image","workflow":"image-edit","workflow_rev":"rev","instruction":"Remove the fold.","seed":"7","megapixels":4,"image_sha256":"aa"}`
	b := fp(base)
	if b.Text != want || b.Key != "f1:"+b.Hash || len(b.Hash) != 64 {
		t.Fatalf("the fingerprint text:\n got  %s\n want %s\n key %s", b.Text, want, b.Key)
	}
	for name, change := range map[string]func(r *EditRequest){
		"another image":      func(r *EditRequest) { r.ImageSHA256 = "bb" },
		"other megapixels":   func(r *EditRequest) { r.Megapixels = 2.0 },
		"one more space":     func(r *EditRequest) { r.Instruction = "Remove  the fold." }, // horus sends each space
		"another seed":       func(r *EditRequest) { s := uint64(8); r.Seed = &s },
		"another workflow":   func(r *EditRequest) { r.Workflow = "other-edit" },
		"a changed workflow": func(r *EditRequest) { r.WorkflowRev = "rev2" },
		"no seed":            func(r *EditRequest) { r.Seed = nil },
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
	image, _ := Recipe(Request{Tool: "generate_image", Workflow: "image-edit", CallerKey: "k"})
	if got := fp(keyed); !strings.HasPrefix(got.Key, "k1:") || got.Key == image.Key || got.Hash != b.Hash {
		t.Errorf("a key of the caller: key %q (generate_image: %q), hash equal %v", got.Key, image.Key, got.Hash == b.Hash)
	}
}
