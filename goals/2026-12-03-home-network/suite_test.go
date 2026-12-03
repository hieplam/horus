//go:build goal

// Package goal holds the goal rows of docs/specs/2026-12-03-home-network.md:
// one test function for each row. Run it with
//
//	go test -tags goal -v ./goals/2026-12-03-home-network
//
// The suite runs on the PC against the real stack horus. The owner tests the
// Mac by hand (the spec, "The steps of the owner").
package goal

// Each row has its oracle in its own file: <row>_test.go.
