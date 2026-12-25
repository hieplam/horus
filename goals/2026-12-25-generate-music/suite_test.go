//go:build goal

// Package goal holds the goal rows of docs/specs/2026-12-25-generate-music.md: one test
// function for each row. Run it with
//
//	go test -tags goal -count=1 -timeout 60m -v ./goals/2026-12-25-generate-music
//
// The suite tests horus from the outside. A row that is not built yet fails.
package goal

import "testing"

// TestMusicByDescription is the row music-by-description.
func TestMusicByDescription(t *testing.T) {
	t.Fatal("not built: the kind music, the tool generate_music and the two music workflows")
}

// TestShortFileIsAnError is the row short-file-is-an-error.
func TestShortFileIsAnError(t *testing.T) {
	t.Fatal("not built: the check of the length of the result")
}

// TestTextAsWritten is the row text-as-written.
func TestTextAsWritten(t *testing.T) {
	t.Fatal("not built: the tool generate_music and its check in tests/mcp_contract.py")
}

// TestRefusalStopsBeforeWork is the row refusal-stops-before-work.
func TestRefusalStopsBeforeWork(t *testing.T) {
	t.Fatal("not built: the check of the arguments of generate_music")
}

// TestMusicInTheStack is the row music-in-the-stack.
func TestMusicInTheStack(t *testing.T) {
	t.Fatal("not built: generate_music in the job queue and the worker")
}

// TestDescribeSaysHowToWrite is the row describe-says-how-to-write.
func TestDescribeSaysHowToWrite(t *testing.T) {
	t.Fatal("not built: the manifest of a music workflow")
}

// TestEachToolRefusesInTheEnvelope is the row each-tool-refuses-in-the-envelope.
func TestEachToolRefusesInTheEnvelope(t *testing.T) {
	t.Fatal("not built: the refusal of an unknown argument and the envelope for a wrong type")
}
