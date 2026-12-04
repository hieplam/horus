package speak

import "testing"

// The cases are the cases of checkWrongShare of the goal suite
// goals/2026-11-20-text-to-speech, which tests/speech/baseline.py gave.
func TestWrongWordShare(t *testing.T) {
	cases := []struct {
		text, transcript string
		want             float64
	}{
		{"Máy chủ nhận yêu cầu, xử lý.", "máy chủ nhận yêu cầu xử lý", 0},
		{"Máy chủ nhận yêu cầu, xử lý.", "Mấy chủ nhận yêu cầu xử lý", 0.143},
		{"[cười] Thật ra lỗi này", "Thật ra lối này", 0.25},
		{"Máy chủ", "Máy chủ", 0}, // the transcript in the form NFD
		{"Máy chủ", "", 1},
		{"Xin chào", "chào chào chào", 0.5},
		{"[cười]", "cười", 1}, // a text with no word
	}
	for _, c := range cases {
		if got := WrongWordShare(c.text, c.transcript); got != c.want {
			t.Errorf("WrongWordShare(%q, %q) = %v, want %v", c.text, c.transcript, got, c.want)
		}
	}
}
