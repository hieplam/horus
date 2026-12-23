package cli

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"
)

// TestEditImageGivesAnAbsolutePath: the tool takes an absolute path, and a
// script gives a path of its own folder.
func TestEditImageGivesAnAbsolutePath(t *testing.T) {
	f := &fakeTools{answer: okEnvelope}
	var out, errOut bytes.Buffer
	if code := EditImage(context.Background(), []string{"-workflow", "image-edit", "-image", "page.jpg", "-instruction", "x"}, strings.NewReader(""), &out, &errOut, f.call); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	want, _ := filepath.Abs("page.jpg")
	if got := f.calls[0].Args["image"]; got != want {
		t.Errorf("image %q, want %q", got, want)
	}
	if _, has := f.calls[0].Args["megapixels"]; has {
		t.Errorf("megapixels is in the call with no flag: the default is the work of the tool")
	}
}

// TestEditImageRefusesAFlagThatIsNotANumber: exit code 2, and no call.
func TestEditImageRefusesAFlagThatIsNotANumber(t *testing.T) {
	for _, args := range [][]string{{"-megapixels", "big"}, {"-seed", "1.5"}} {
		f := &fakeTools{answer: okEnvelope}
		var out, errOut bytes.Buffer
		all := append([]string{"-workflow", "image-edit", "-image", "a.png", "-instruction", "x"}, args...)
		if code := EditImage(context.Background(), all, strings.NewReader(""), &out, &errOut, f.call); code != 2 || len(f.calls) != 0 || out.Len() != 0 {
			t.Errorf("%v: exit %d, %d calls, output %q; want 2, 0 calls and no output", args, code, len(f.calls), out.String())
		}
	}
}
