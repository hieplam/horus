package speak

import (
	"math"
	"regexp"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

var tagRe = regexp.MustCompile(`\[[^\]]*\]`)

// words gives the words of a text: no [tag], the form NFC, lower case, and
// each run of letters and digits is one word.
func words(text string) []string {
	text = strings.ToLower(norm.NFC.String(tagRe.ReplaceAllString(text, " ")))
	return strings.FieldsFunc(text, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) })
}

// WrongWordShare is the words of the text that the transcript does not have,
// divided by the words of the text, rounded to 3 digits. A word that is 2
// times in the text must be 2 times in the transcript. A text with no word
// gives 1. It is the measure of the limit in text.rules of a speech workflow
// (wrong_share of tests/speech/baseline.py).
func WrongWordShare(text, transcript string) float64 {
	want := words(text)
	if len(want) == 0 {
		return 1
	}
	have := map[string]int{}
	for _, w := range words(transcript) {
		have[w]++
	}
	wrong := 0
	for _, w := range want {
		if have[w] > 0 {
			have[w]--
		} else {
			wrong++
		}
	}
	return math.Round(float64(wrong)/float64(len(want))*1000) / 1000
}
