package speak

import (
	"fmt"
	"math/rand"
	"reflect"
	"strings"
	"testing"
)

func heardOf(words string, times ...float64) []Heard {
	var h []Heard
	for i, w := range strings.Fields(words) {
		h = append(h, Heard{Word: w, Start: times[2*i], End: times[2*i+1]})
	}
	return h
}

func TestWordTimes(t *testing.T) {
	cases := []struct {
		name   string
		text   string
		heard  []Heard
		pauses []Pause
		audio  float64
		want   []Word
	}{
		{"each word is in the transcript: the times of the speech recognition model, and the word as written",
			"Xin chào. Hôm nay!", heardOf("xin chào, hôm nay.", 0.1, 0.3, 0.3, 0.6, 1.2, 1.4, 1.4, 1.7), nil, 2,
			[]Word{{"Xin", 0.1, 0.3, true}, {"chào", 0.3, 0.6, true}, {"Hôm", 1.2, 1.4, true}, {"nay", 1.4, 1.7, true}}},
		{"a [tag] is not a word, and a time before 0 or after the end of the file moves into the file",
			"[cười] Một hai", heardOf("Một hai", -0.5, 0.4, 0.4, 1.3), nil, 1,
			[]Word{{"Một", 0, 0.4, true}, {"hai", 0.4, 1, true}}},
		{"another word at the place: its times, and aligned false",
			"hàng đợi job trong", heardOf("hàng đợi joc trong", 0, 0.2, 0.2, 0.5, 0.5, 0.8, 0.8, 1.1), nil, 2,
			[]Word{{"hàng", 0, 0.2, true}, {"đợi", 0.2, 0.5, true}, {"job", 0.5, 0.8, false}, {"trong", 0.8, 1.1, true}}},
		{"two heard words for one word of the text: the word gets the time of both",
			"trong Postgres", heardOf("trong quốc cơ.", 0, 0.3, 0.3, 0.6, 0.6, 0.9), nil, 1,
			[]Word{{"trong", 0, 0.3, true}, {"Postgres", 0.3, 0.9, false}}},
		{"two words of the text for one heard word: they share its time by their letters",
			"lên cloud nhé", heardOf("LinCloud nhé", 0, 0.8, 0.8, 1), nil, 1,
			[]Word{{"lên", 0, 0.3, false}, {"cloud", 0.3, 0.8, false}, {"nhé", 0.8, 1, true}}},
		{"no heard word at the place: the time between the words around it",
			"một hai ba", heardOf("một ba", 0, 0.2, 0.6, 0.9), nil, 1,
			[]Word{{"một", 0, 0.2, true}, {"hai", 0.2, 0.6, false}, {"ba", 0.6, 0.9, true}}},
		{"no heard word at all: each word keeps its entry, and the words share the file",
			"ab cd", nil, nil, 2,
			[]Word{{"ab", 0, 1, false}, {"cd", 1, 2, false}}},
		{"a heard word with a pause in it starts after the pause",
			"cloud. Khi lưu", heardOf("cloud khi lưu", 3.38, 3.9, 3.9, 4.6, 4.6, 4.78), []Pause{{3.96, 4.51}}, 5,
			[]Word{{"cloud", 3.38, 3.9, true}, {"Khi", 4.51, 4.6, true}, {"lưu", 4.6, 4.78, true}}},
		{"a heard word that starts or ends in a pause moves out of the pause",
			"dùng. Thật", heardOf("dùng. Thật", 3.18, 3.6, 4.08, 4.26), []Pause{{3.48, 4.154}}, 5,
			[]Word{{"dùng", 3.18, 3.48, true}, {"Thật", 4.154, 4.26, true}}},
		{"a heard word of two runs of digits is two words",
			"3.5 giây", heardOf("3.5 giây", 0, 0.4, 0.4, 0.7), nil, 1,
			[]Word{{"3", 0, 0.2, true}, {"5", 0.2, 0.4, true}, {"giây", 0.4, 0.7, true}}},
		{"times that go back do not go back in the result",
			"a b c", heardOf("a b c", 0.5, 0.9, 0.3, 0.6, 0.6, 0.8), nil, 1,
			[]Word{{"a", 0.5, 0.9, true}, {"b", 0.9, 0.9, true}, {"c", 0.9, 0.9, true}}},
		// source of the span, the pause and the two times at the pause: the measured file of issue #350. The words after
		// "Mỗi" share the sound after the pause by their letters (ADR 0055): 0.88 s, 4 words of 3 letters.
		{"words with no equal heard word across a sentence end: the next sentence starts at the end of the pause",
			"trong Postgres. Mỗi job chờ đến lượt", heardOf("trong pốt gét mõi rốp chò đén lượt",
				3.9, 4.18, 4.18, 4.6, 4.6, 5, 5, 5.72, 5.72, 5.94, 5.94, 6.16, 6.16, 6.38, 6.38, 6.6), []Pause{{4.97, 5.5}}, 7,
			[]Word{{"trong", 3.9, 4.18, true}, {"Postgres", 4.18, 4.97, false}, {"Mỗi", 5.5, 5.72, false}, {"job", 5.72, 5.94, false},
				{"chờ", 5.94, 6.16, false}, {"đến", 6.16, 6.38, false}, {"lượt", 6.38, 6.6, true}}}, // source: issue #350
		{"a word that is longer to say than to write: the pause is still at the sentence end",
			"k8s. Mỗi job", heardOf("ca tám ét mõi", 0, 0.4, 0.4, 0.8, 0.8, 1.2, 1.5, 2), []Pause{{1.2, 1.5}}, 2,
			[]Word{{"k8s", 0, 1.2, false}, {"Mỗi", 1.5, 1.75, false}, {"job", 1.75, 2, false}}}, // assumed
		{"no sentence end in the run: the pause is between the two words that are nearest to it by the letters",
			"một hai ba bốn", heardOf("x y", 0, 0.9, 1.2, 2), []Pause{{0.9, 1.2}}, 2,
			[]Word{{"một", 0, 0.45, false}, {"hai", 0.45, 0.9, false}, {"ba", 1.2, 1.52, false}, {"bốn", 1.52, 2, false}}}, // assumed
		{"one word and a pause at its place: the word is in the longer part",
			"một hai ba", heardOf("một ba", 0, 0.2, 1, 1.2), []Pause{{0.25, 0.7}}, 2,
			[]Word{{"một", 0, 0.2, true}, {"hai", 0.7, 1, false}, {"ba", 1, 1.2, true}}}, // assumed
		{"only silence at the place: the word has no time, at the end of the pause",
			"một hai ba", heardOf("một ba", 0, 0.5, 1, 1.5), []Pause{{0.5, 1}}, 2,
			[]Word{{"một", 0, 0.5, true}, {"hai", 1, 1, false}, {"ba", 1, 1.5, true}}}, // assumed
	}
	for _, c := range cases {
		got := WordTimes(c.text, c.heard, c.pauses, c.audio)
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s:\n got %+v\nwant %+v", c.name, got, c.want)
		}
	}
	if got := WordTimes("[cười]", nil, nil, 1); got == nil || len(got) != 0 {
		t.Errorf("a text with no word: got %#v, want an empty list that is not nil", got)
	}
}

// TestWordTimesKeepsTheContract gives WordTimes heard words that the text
// does not have, in a wrong order and with wrong times. The result still has
// one entry for each word of the text, in the order of the text, and its
// times never go back and stay in the file.
func TestWordTimesKeepsTheContract(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	vocab := strings.Fields("một hai ba bốn năm sáu bảy tám chín mười Docker 3.5 [cười] job, Postgres.")
	pick := func(n int) []string {
		out := make([]string, n)
		for i := range out {
			out[i] = vocab[r.Intn(len(vocab))]
		}
		return out
	}
	for run := 0; run < 500; run++ {
		text := strings.Join(pick(1+r.Intn(30)), " ")
		audio := 0.5 + r.Float64()*20
		var heard []Heard
		for _, w := range pick(r.Intn(35)) {
			a, b := r.Float64()*audio*1.2-1, r.Float64()*audio*1.2-1
			heard = append(heard, Heard{Word: w, Start: a, End: b})
		}
		var pauses []Pause
		for i := r.Intn(4); i > 0; i-- {
			a := r.Float64() * audio
			pauses = append(pauses, Pause{a, a + r.Float64()})
		}
		got := WordTimes(text, heard, pauses, audio)
		want := words(text)
		if len(got) != len(want) {
			t.Fatalf("run %d: %d entries for %d words of %q", run, len(got), len(want), text)
		}
		last := 0.0
		for i, w := range got {
			if strings.ToLower(w.Word) != want[i] {
				t.Fatalf("run %d: entry %d is %q, want the word %q", run, i, w.Word, want[i])
			}
			if w.Start < last || w.End < w.Start || w.End > audio {
				t.Fatalf("run %d: entry %d %+v after the end %v, in a file of %v s", run, i, w, last, audio)
			}
			last = w.End
		}
	}
}

// TestWordTimesKeepsUnalignedWordsOutOfPauses gives WordTimes a file with
// sound, pauses between the sounds, and a transcript that has other words for
// a part of the text, as the speech worker gives it. No word with aligned
// false starts or ends in a pause, the times never go back, and nothing is
// after the end of the file. source: issue #350, "a word starts and ends only
// in sound".
func TestWordTimesKeepsUnalignedWordsOutOfPauses(t *testing.T) {
	const seed = 350
	r := rand.New(rand.NewSource(seed))
	vocab := strings.Fields("một hai ba bốn. năm sáu, bảy tám. chín mười! Docker Postgres. job k8s 3.5 [cười]")
	// The timeline is in whole milliseconds, as the result is.
	between := func(lo, hi int) int { return lo + r.Intn(hi-lo+1) }
	sec := func(ms int) float64 { return float64(ms) / 1000 }
	unaligned := 0
	for run := 0; run < 2000; run++ {
		var text []string
		var heard []Heard
		var pauses []Pause
		at := 0
		for i := 1 + r.Intn(20); i > 0; i-- {
			w := vocab[r.Intn(len(vocab))]
			text = append(text, w)
			if r.Intn(3) == 0 {
				end := at + between(120, 700)
				pauses = append(pauses, Pause{sec(at), sec(end)})
				at = end
			}
			end := at + between(50, 600)
			switch r.Intn(4) {
			case 0: // the transcript has no word for this sound
			case 1:
				heard = append(heard, Heard{Word: "khác", Start: sec(at), End: sec(end)})
			case 2: // the model gives the silence before a word to the word
				heard = append(heard, Heard{Word: w, Start: sec(max(0, at-between(0, 100))), End: sec(end)})
			default:
				heard = append(heard, Heard{Word: w, Start: sec(at), End: sec(end)})
			}
			at = end
		}
		in, audio := strings.Join(text, " "), sec(at)
		got := WordTimes(in, heard, pauses, audio)
		fail := func(why string, w Word) {
			t.Fatalf("seed %d, run %d: %s: %+v\n text   %q\n heard  %+v\n pauses %+v\n audio  %v\n got    %+v", seed, run, why, w, in, heard, pauses, audio, got)
		}
		last := 0.0
		for _, w := range got {
			if w.Start < last || w.End < w.Start || w.End > audio {
				fail("a time goes back or is after the end of the file", w)
			}
			last = w.End
			if w.Aligned {
				continue
			}
			unaligned++
			for _, p := range pauses {
				// The times are in milliseconds, so an edge of a pause has a tolerance of 1 ms.
				if in := func(x float64) bool { return p.Start+0.001 < x && x < p.End-0.001 }; in(w.Start) || in(w.End) {
					fail(fmt.Sprintf("a word starts or ends in the pause %+v", p), w)
				}
				if w.Start < p.Start+0.001 && w.Start > p.Start-0.001 && w.End > p.End {
					fail(fmt.Sprintf("a word starts with the pause %+v", p), w)
				}
				if w.End < p.End+0.001 && w.End > p.End-0.001 && w.Start < p.Start {
					fail(fmt.Sprintf("a word ends with the pause %+v", p), w)
				}
			}
		}
	}
	if unaligned < 1000 {
		t.Fatalf("only %d words with aligned false: the test looks at too few words", unaligned)
	}
}
