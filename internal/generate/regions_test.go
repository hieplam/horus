package generate

import (
	"fmt"
	"math/rand"
	"reflect"
	"strings"
	"testing"

	"golang.org/x/text/unicode/norm"
)

// TestLayoutTableMatchesTheNodeOfComfyUI: the expected text is the output of
// the formula of the ComfyUI node Flux3LayoutPrompt (nodes_flux.py of ComfyUI
// 0.44.0: json.dumps(rows, ensure_ascii=False), a box as [ymin, xmin, ymax,
// xmax] on a grid of 0 to 1000), run in Python on these 3 regions of an
// image of 3872 x 1760 pixels.
func TestLayoutTableMatchesTheNodeOfComfyUI(t *testing.T) {
	regions := []Region{
		{Box: [4]int{2530, 230, 3200, 410}, Text: "TIN CẢNG", Description: "printed black text"},
		{Box: [4]int{545, 1000, 918, 1104}, Text: `QUÁN "NHỎ" <b> & c`},
		{Box: [4]int{0, 0, 3872, 1760}, Text: `a\b`, Description: "x"},
	}
	want := `[{"id": "obj_1", "bbox": [131, 653, 233, 826], "desc": "printed black text \"TIN CẢNG\""}, ` +
		`{"id": "obj_2", "bbox": [568, 141, 627, 237], "desc": "\"QUÁN \"NHỎ\" <b> & c\""}, ` +
		`{"id": "obj_3", "bbox": [0, 0, 1000, 1000], "desc": "x \"a\\b\""}]`
	if got := LayoutTable(regions, 3872, 1760); got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
	const instruction = "Keep  <obj_1>.\n"
	if got := Caption(instruction, regions, 3872, 1760); got != instruction+" "+want {
		t.Errorf("the caption is not the instruction as written, one space and the table: %q", got)
	}
	if got := Caption(instruction, nil, 3872, 1760); got != instruction {
		t.Errorf("the caption of a call with no region is not the instruction: %q", got)
	}
}

// TestParseRegions: the argument as the server gives it, and each refusal.
func TestParseRegions(t *testing.T) {
	ok := []any{map[string]any{"box": []any{10.0, 20.0, 110.0, 60.0}, "text": "Số 27"}, map[string]any{"box": []any{0.0, 0.0, 200.0, 100.0}, "description": " a sign "}}
	got, err := ParseRegions(ok, 200, 100)
	want := []Region{{Box: [4]int{10, 20, 110, 60}, Text: "Số 27"}, {Box: [4]int{0, 0, 200, 100}, Description: "a sign"}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v %v", got, err)
	}
	if got, err := ParseRegions(nil, 200, 100); got != nil || err != nil {
		t.Fatalf("no regions: %v %v", got, err)
	}
	box := func(b ...float64) any {
		list := []any{}
		for _, v := range b {
			list = append(list, v)
		}
		return []any{map[string]any{"box": list}}
	}
	many := []any{}
	for i := 0; i <= MaxRegions; i++ {
		many = append(many, map[string]any{"box": []any{0.0, 0.0, 1.0, 1.0}})
	}
	for name, c := range map[string]struct {
		v    any
		want string
	}{
		"not a list":                 {"x", "regions must be a list"},
		"3 numbers":                  {box(1, 2, 3), "box must be [x0, y0, x1, y1]"},
		"a fraction":                 {box(1.5, 2, 3, 4), "4 whole numbers"},
		"below 0":                    {box(-1, 2, 3, 4), "4 whole numbers"},
		"an empty box":               {box(10, 10, 10, 20), "is empty"},
		"one pixel out of the image": {box(0, 0, 201, 100), "is not inside the input image of 200 x 100"},
		"too many":                   {many, "the most is 40"},
	} {
		if _, err := ParseRegions(c.v, 200, 100); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: error %v, want %q", name, err, c.want)
		}
	}
}

// TestDifferNamesTheWords: the 4 kinds of error of the measurement of
// issue #365 (a letter without its bar, a lost tone mark, a digit, a
// punctuation mark), a missing word and an added word.
func TestDifferNamesTheWords(t *testing.T) {
	for _, c := range []struct {
		want, got string
		pairs     []WordPair
	}{
		{"TÀU LẠ ĐẾN BẾN", "TÀU LẠ ĐẾN BẾN", []WordPair{}},
		{"TÀU LẠ ĐẾN BẾN", "TÀU LẠ DẾN BẾN", []WordPair{{"ĐẾN", "DẾN"}}},
		{"AI ĐÃ THẤY NGỌN ĐÈN XANH?", "AI ĐÃ THẤY NGON ĐÈN XANH!", []WordPair{{"NGỌN", "NGON"}, {"XANH?", "XANH!"}}},
		{"Số 27", "Số 21", []WordPair{{"27", "21"}}},
		{"đừng sợ, hãy chờ", "đừng hãy chờ", []WordPair{{"sợ,", ""}}},
		{"hãy chờ", "hãy cứ chờ", []WordPair{{"", "cứ"}}},
		{"Số 27", "", []WordPair{{"Số", ""}, {"27", ""}}},
		{"", "", []WordPair{}},
		{"a  b\nc", "a b c", []WordPair{}},
	} {
		if got := Differ(c.want, c.got); !reflect.DeepEqual(got, c.pairs) {
			t.Errorf("Differ(%q, %q) = %v, want %v", c.want, c.got, got, c.pairs)
		}
	}
}

// TestDifferKeepsTheContract is a property test: for 500 texts of Vietnamese
// words from a fixed seed, a text against itself gives no pair, its NFD form
// gives no pair, one changed word gives that pair and no other, and one
// removed word gives that word and no other. A failure prints the texts.
func TestDifferKeepsTheContract(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	vocab := strings.Fields("TÀU LẠ ĐẾN BẾN LÚC RẠNG ĐÔNG Người gác đèn chưa từng gặp chuyện gì như vậy! Số 27, 1902 sợ, sáng. XANH? QUÁN NHỎ")
	for i := 0; i < 500; i++ {
		n := 1 + rng.Intn(12)
		words := make([]string, n)
		for k := range words {
			words[k] = vocab[rng.Intn(len(vocab))]
		}
		text := strings.Join(words, " ")
		if d := Differ(text, text); len(d) != 0 {
			t.Fatalf("Differ(%q, itself) = %v", text, d)
		}
		if d := Differ(text, norm.NFD.String(text)); len(d) != 0 {
			t.Fatalf("Differ(%q, its NFD form) = %v", text, d)
		}
		at := rng.Intn(n)
		changed := append([]string(nil), words...)
		changed[at] = fmt.Sprintf("≠%d", i) // a word that no text has
		if d, want := Differ(text, strings.Join(changed, " ")), []WordPair{{words[at], changed[at]}}; !reflect.DeepEqual(d, want) {
			t.Fatalf("one changed word:\n text %q\n read %q\n got  %v\n want %v", text, strings.Join(changed, " "), d, want)
		}
		removed := strings.Join(append(append([]string(nil), words[:at]...), words[at+1:]...), " ")
		d := Differ(text, removed)
		if len(d) != 1 || d[0].Got != "" || d[0].Want != words[at] {
			t.Fatalf("one removed word:\n text %q\n read %q\n got  %v\n want the word %q and no other", text, removed, d, words[at])
		}
	}
}

// TestCheckTextCountsTheWords: the words and the pairs of each region.
func TestCheckTextCountsTheWords(t *testing.T) {
	regions := []Region{{Box: [4]int{0, 0, 10, 10}, Text: "Số 27"}, {Box: [4]int{0, 20, 10, 30}, Text: "QUÁN NHỎ"}}
	c := CheckText("the reader", regions, []string{"Số  21\n", "QUÁN NHỎ"})
	if c.Reader != "the reader" || c.Words != 4 || c.WordsThatDiffer != 1 || c.Regions[0].Read != "Số 21" ||
		!reflect.DeepEqual(c.Regions[0].Differ, []WordPair{{"27", "21"}}) || len(c.Regions[1].Differ) != 0 {
		t.Fatalf("%+v", c)
	}
}

// TestCropBox: the box of the fixture in the result of 3024 x 1376 pixels,
// with the pad of 20 pixels of the input image on each side, and a box at
// the corner, which stays inside the image.
func TestCropBox(t *testing.T) {
	// (2530-20)*3024/3872 = 1960.3, (230-20)*1376/1760 = 164.2, (3200+20)*3024/3872 = 2514.8, (410+20)*1376/1760 = 336.2
	if got, want := CropBox([4]int{2530, 230, 3200, 410}, 3872, 1760, 3024, 1376), [4]int{1960, 164, 2515, 337}; got != want {
		t.Errorf("got %v, want %v", got, want)
	}
	if got, want := CropBox([4]int{0, 0, 3872, 1760}, 3872, 1760, 3024, 1376), [4]int{0, 0, 3024, 1376}; got != want {
		t.Errorf("the whole image: got %v, want %v", got, want)
	}
}
