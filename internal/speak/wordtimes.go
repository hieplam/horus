package speak

import (
	"math"
	"strings"
	"unicode/utf8"
)

// Heard is one word that the speech recognition model read from the audio
// file, with its times in seconds from the start of the file.
type Heard struct {
	Word       string
	Start, End float64
}

// Pause is a time of silence in the audio file, in seconds from its start.
type Pause struct{ Start, End float64 }

// Word is one word of the text of the caller with its times in the audio
// file, in seconds from the start of the file (ADR 0055).
type Word struct {
	// Word is the word as the caller wrote it.
	Word  string  `json:"word"`
	Start float64 `json:"start"`
	End   float64 `json:"end"`
	// Aligned is true when the transcript has this word at this place: the
	// times are those of the speech recognition model. It is false when the
	// transcript has another word or no word there: WordTimes calculated the
	// times from the heard words around the place.
	Aligned bool `json:"aligned"`
}

// WordTimes gives the times of each word of the text in an audio file of
// audioSeconds: one entry for each word that WrongWordShare counts, in the
// order of the text. heard is the words that the speech recognition model
// read from the file, and pauses is the silences of the file. The times never
// go back: each start is at or after the end before it, and the last end is
// at most audioSeconds, in milliseconds. The result is never nil.
//
// A word that the transcript has at the same place gets the times of its
// heard word. The other words of the text share the time of the heard words
// at their place, by their count of letters. With no heard word there, they
// share the time between the words around them.
func WordTimes(text string, heard []Heard, pauses []Pause, audioSeconds float64) []Word {
	limit := math.Floor(audioSeconds*1000+1e-6) / 1000
	spelled := spellings(text)
	out := make([]Word, len(spelled))
	if len(out) == 0 {
		return out
	}
	want := make([]string, len(spelled))
	for i, w := range spelled {
		want[i] = strings.ToLower(w)
	}
	toks := heardWords(heard, pauses, limit)
	pair := pairs(want, toks)
	for i := 0; i < len(out); {
		if j := pair[i]; j >= 0 {
			out[i] = Word{Word: spelled[i], Start: toks[j].Start, End: toks[j].End, Aligned: true}
			i++
			continue
		}
		// The words i to end-1 have no equal heard word. between is the
		// heard words at their place.
		end := i
		for end < len(out) && pair[end] < 0 {
			end++
		}
		from, to, first, last := 0.0, limit, 0, len(toks)
		if i > 0 {
			first, from = pair[i-1]+1, toks[pair[i-1]].End
		}
		if end < len(out) {
			last, to = pair[end], toks[pair[end]].Start
		}
		if between := toks[first:last]; len(between) > 0 {
			from, to = between[0].Start, between[len(between)-1].End
		}
		share(out[i:end], spelled[i:end], from, math.Max(from, to))
		i = end
	}
	last := 0.0
	for i := range out {
		w := &out[i]
		w.Start = math.Max(last, math.Round(w.Start*1000)/1000)
		w.End = math.Max(w.Start, math.Round(w.End*1000)/1000)
		last = w.End
	}
	return out
}

// spellings gives the words of a text as the text writes them: the words of
// the function words before the lower case.
func spellings(text string) []string {
	return strings.FieldsFunc(normal(text), notInWord)
}

// share gives the words the time from to to, each word a part by its count of
// letters.
func share(out []Word, spelled []string, from, to float64) {
	total := 0
	for _, w := range spelled {
		total += utf8.RuneCountInString(w)
	}
	done := 0
	for i, w := range spelled {
		start := from + (to-from)*float64(done)/float64(total)
		done += utf8.RuneCountInString(w)
		out[i] = Word{Word: w, Start: start, End: from + (to-from)*float64(done)/float64(total)}
	}
}

// heardWords gives the heard words by the word rule of the function words:
// a heard word of 2 runs of letters and digits is 2 words that share its
// time, and a heard word with no letter and no digit is no word. Each time is
// in 0 to limit, and outside a pause.
func heardWords(heard []Heard, pauses []Pause, limit float64) []Heard {
	var out []Heard
	for _, h := range heard {
		parts := words(h.Word)
		if len(parts) == 0 {
			continue
		}
		h.Start = math.Min(math.Max(h.Start, 0), limit)
		h.End = math.Min(math.Max(h.End, h.Start), limit)
		h = outOfPauses(h, pauses)
		shared := make([]Word, len(parts))
		share(shared, parts, h.Start, h.End)
		for _, w := range shared {
			out = append(out, Heard{Word: w.Word, Start: w.Start, End: w.End})
		}
	}
	return out
}

// outOfPauses moves the times of a heard word out of each pause. The speech
// recognition model often gives the silence before a word to that word. A
// start in a pause moves to the end of the pause, and an end in a pause moves
// to its start. A word with a pause in it is in its longer part.
func outOfPauses(h Heard, pauses []Pause) Heard {
	for _, p := range pauses {
		startIn := p.Start <= h.Start && h.Start < p.End
		endIn := p.Start < h.End && h.End <= p.End
		switch {
		case startIn && endIn, p.End <= h.Start, h.End <= p.Start:
			// The whole word is in the pause, or the pause is not in the word.
		case startIn:
			h.Start = p.End
		case endIn:
			h.End = p.Start
		case p.Start-h.Start <= h.End-p.End:
			h.Start = p.End
		default:
			h.End = p.Start
		}
	}
	return h
}

// pairs gives, for each word of want, the index of the heard word that is the
// same word at the same place, or -1. The place comes from the fewest changes
// that turn the heard words into want (the edit distance), so a word that is
// 2 times in the text pairs with the heard word of its own place.
func pairs(want []string, heard []Heard) []int {
	n, m := len(want), len(heard)
	cost := make([][]int, n+1)
	for i := range cost {
		cost[i] = make([]int, m+1)
		cost[i][0] = i
	}
	for j := 0; j <= m; j++ {
		cost[0][j] = j
	}
	for i := 1; i <= n; i++ {
		for j := 1; j <= m; j++ {
			c := cost[i-1][j-1]
			if want[i-1] != heard[j-1].Word {
				c = 1 + min(c, cost[i-1][j], cost[i][j-1])
			}
			cost[i][j] = c
		}
	}
	pair := make([]int, n)
	for i, j := n, m; i > 0; {
		switch {
		case j > 0 && want[i-1] == heard[j-1].Word && cost[i][j] == cost[i-1][j-1]:
			i, j = i-1, j-1
			pair[i] = j
		case j > 0 && cost[i][j] == cost[i-1][j-1]+1:
			i, j = i-1, j-1
			pair[i] = -1
		case cost[i][j] == cost[i-1][j]+1:
			i--
			pair[i] = -1
		default:
			j--
		}
	}
	return pair
}
