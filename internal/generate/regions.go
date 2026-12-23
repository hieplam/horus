// The regions of an edit (ADR 0062, ADR 0063): the boxes of the input image
// whose text must be right in the result. This file is pure: the layout
// table that horus adds to the instruction, the words of two texts that
// differ, and the box of a region in an image of another size. edit.go does
// the input and the output.
package generate

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"golang.org/x/text/unicode/norm"
)

// Region is one box of the input image and the text that the result must
// show in it.
type Region struct {
	// Box is [x0, y0, x1, y1] in pixels of the input image.
	Box [4]int `json:"box"`
	// Text is the text of the region. "": the reader reads it in the box of
	// the input image before the run.
	Text string `json:"text"`
	// Description is what the caller says about the region, for example
	// "printed black text". horus adds no word of its own.
	Description string `json:"description,omitempty"`
}

// MaxRegions is the most regions of one call.
const MaxRegions = 40

// ParseRegions reads the argument regions of edit_image: nil, or a list of
// objects with box and, optional, text and description. width and height
// are the pixels of the input image: a box must be inside it and not empty.
// The error text names the first problem.
func ParseRegions(v any, width, height int) ([]Region, error) {
	if v == nil {
		return nil, nil
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var in []struct {
		Box         []float64 `json:"box"`
		Text        *string   `json:"text"`
		Description *string   `json:"description"`
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		return nil, fmt.Errorf("regions must be a list of objects with box, text and description")
	}
	if len(in) > MaxRegions {
		return nil, fmt.Errorf("regions has %d entries; the most is %d", len(in), MaxRegions)
	}
	out := make([]Region, 0, len(in))
	for i, r := range in {
		n := i + 1
		if len(r.Box) != 4 {
			return nil, fmt.Errorf("region %d: box must be [x0, y0, x1, y1] in pixels of the input image", n)
		}
		var box [4]int
		for k, f := range r.Box {
			if f != math.Trunc(f) || f < 0 || f > 1e9 {
				return nil, fmt.Errorf("region %d: box must hold 4 whole numbers of 0 or more", n)
			}
			box[k] = int(f)
		}
		if box[0] >= box[2] || box[1] >= box[3] {
			return nil, fmt.Errorf("region %d: box [%d, %d, %d, %d] is empty: x0 must be below x1, and y0 below y1", n, box[0], box[1], box[2], box[3])
		}
		if width > 0 && height > 0 && (box[2] > width || box[3] > height) {
			return nil, fmt.Errorf("region %d: box [%d, %d, %d, %d] is not inside the input image of %d x %d pixels", n, box[0], box[1], box[2], box[3], width, height)
		}
		reg := Region{Box: box}
		if r.Text != nil {
			reg.Text = *r.Text
		}
		if r.Description != nil {
			reg.Description = strings.TrimSpace(*r.Description)
		}
		out = append(out, reg)
	}
	return out, nil
}

// LayoutTable gives the layout table of FLUX 3 for the regions of an input
// image of width x height pixels: one row for each region, in the order of
// the list. The row N has the id obj_N, the box on a grid of 0 to 1000 as
// [ymin, xmin, ymax, xmax], and a description: the description of the
// region, then its text in double quotes. Each word comes from the caller.
// The text has the form that the ComfyUI node Flux3LayoutPrompt writes
// (json.dumps of Python: one space after each comma and each colon, and each
// character as it is). No region gives "".
func LayoutTable(regions []Region, width, height int) string {
	if len(regions) == 0 || width <= 0 || height <= 0 {
		return ""
	}
	grid := func(v, size int) int {
		// A half goes to the even number, as round of Python does in the node.
		return max(0, min(1000, int(math.RoundToEven(float64(v)*1000/float64(size)))))
	}
	rows := make([]string, 0, len(regions))
	for i, r := range regions {
		desc, _ := compactJSON(strings.TrimSpace(r.Description + ` "` + r.Text + `"`))
		rows = append(rows, fmt.Sprintf(`{"id": "obj_%d", "bbox": [%d, %d, %d, %d], "desc": %s}`, i+1,
			grid(r.Box[1], height), grid(r.Box[0], width), grid(r.Box[3], height), grid(r.Box[2], width), desc))
	}
	return "[" + strings.Join(rows, ", ") + "]"
}

// Caption gives the prompt of an edit: the instruction as written, and for a
// call with regions one space and the layout table.
func Caption(instruction string, regions []Region, width, height int) string {
	if t := LayoutTable(regions, width, height); t != "" {
		return instruction + " " + t
	}
	return instruction
}

// WordPair is one word of the wanted text and the word that the reader read
// in its place. "" on one side: the word is missing on that side.
type WordPair struct {
	Want string `json:"want"`
	Got  string `json:"got"`
}

// textWords gives the words of a text: the Unicode form NFC, split at white
// space. Case, tone marks, digits and punctuation count.
func textWords(s string) []string { return strings.Fields(norm.NFC.String(s)) }

// Differ gives the pairs of words that differ between the wanted text and
// the text that the reader read, in the order of the wanted text. It aligns
// the two word lists by their longest common part, so one changed word gives
// one pair, and a missing word does not shift the words after it.
func Differ(want, got string) []WordPair {
	a, b := textWords(want), textWords(got)
	// lcs[i][j] is the length of the longest common part of a[i:] and b[j:].
	lcs := make([][]int, len(a)+1)
	for i := range lcs {
		lcs[i] = make([]int, len(b)+1)
	}
	for i := len(a) - 1; i >= 0; i-- {
		for j := len(b) - 1; j >= 0; j-- {
			if a[i] == b[j] {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else {
				lcs[i][j] = max(lcs[i+1][j], lcs[i][j+1])
			}
		}
	}
	out := []WordPair{}
	var onlyA, onlyB []string
	flush := func() {
		for k := 0; k < max(len(onlyA), len(onlyB)); k++ {
			var p WordPair
			if k < len(onlyA) {
				p.Want = onlyA[k]
			}
			if k < len(onlyB) {
				p.Got = onlyB[k]
			}
			out = append(out, p)
		}
		onlyA, onlyB = nil, nil
	}
	i, j := 0, 0
	for i < len(a) && j < len(b) {
		switch {
		case a[i] == b[j]:
			flush()
			i, j = i+1, j+1
		case lcs[i+1][j] >= lcs[i][j+1]:
			onlyA = append(onlyA, a[i])
			i++
		default:
			onlyB = append(onlyB, b[j])
			j++
		}
	}
	onlyA, onlyB = append(onlyA, a[i:]...), append(onlyB, b[j:]...)
	flush()
	return out
}

// RegionCheck is the check of one region: the text that the caller gave (or
// that the reader read in the input image), the text that the reader read in
// that box of the result, and the pairs of words that differ.
type RegionCheck struct {
	Box    [4]int     `json:"box"`
	Text   string     `json:"text"`
	Read   string     `json:"read"`
	Differ []WordPair `json:"differ"`
}

// TextCheck is the check of the text of a result (ADR 0063). horus gives no
// verdict: the caller reads the pairs.
type TextCheck struct {
	// Reader names the reader that read the result.
	Reader  string        `json:"reader"`
	Regions []RegionCheck `json:"regions"`
	// Words is the count of the words of the wanted texts, and
	// WordsThatDiffer the count of the pairs.
	Words           int `json:"words"`
	WordsThatDiffer int `json:"words_that_differ"`
}

// CheckText makes the check from the texts that the reader read, one for
// each region.
func CheckText(reader string, regions []Region, read []string) *TextCheck {
	c := &TextCheck{Reader: reader, Regions: []RegionCheck{}}
	for i, r := range regions {
		got := ""
		if i < len(read) {
			got = strings.Join(textWords(read[i]), " ")
		}
		d := Differ(r.Text, got)
		c.Regions = append(c.Regions, RegionCheck{Box: r.Box, Text: r.Text, Read: got, Differ: d})
		c.Words += len(textWords(r.Text))
		c.WordsThatDiffer += len(d)
	}
	return c
}

// cropPad is the part of the longer side of an image that a crop of a region
// adds on each side: the edit moves a kept part by some pixels (source: the
// measurement of 2026-12-22, 20 pixels on an image of 3870 pixels).
const cropPad = 20.0 / 3870.0

// CropBox gives the box of a region in an image of width x height pixels,
// when the box of the region is in pixels of an image of fromWidth x
// fromHeight: scaled, with the pad on each side, and inside the image.
func CropBox(box [4]int, fromWidth, fromHeight, width, height int) [4]int {
	sx, sy := float64(width)/float64(fromWidth), float64(height)/float64(fromHeight)
	pad := cropPad * float64(max(fromWidth, fromHeight))
	return [4]int{
		max(0, int(math.Floor((float64(box[0])-pad)*sx))),
		max(0, int(math.Floor((float64(box[1])-pad)*sy))),
		min(width, int(math.Ceil((float64(box[2])+pad)*sx))),
		min(height, int(math.Ceil((float64(box[3])+pad)*sy))),
	}
}

// compactJSON is the JSON text of v, with <, > and & as they are: the model
// reads the table as text.
func compactJSON(v any) (string, error) {
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return "", err
	}
	return strings.TrimSuffix(b.String(), "\n"), nil
}
