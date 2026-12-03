//go:build goal

// Package goal holds the goal rows of docs/specs/2026-12-03-home-network.md:
// one test function for each row. Run it with
//
//	go test -tags goal -v ./goals/2026-12-03-home-network
//
// The suite runs on the PC against the real stack horus. The owner tests the
// Mac by hand (the spec, "The steps of the owner").
package goal

import "testing"

// The task that builds the outcome of a row gives the row its oracle.

func TestPngToClient(t *testing.T) {
	t.Fatal("not built: the download route GET /files/<job id>, download_url in the result of generate_image, and the 4 bad downloads")
}
