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

func TestLanSession(t *testing.T) {
	t.Fatal("not built: the LAN listener of horus api, and tests/mcp_contract.py --http at the LAN address of the test stack")
}

func TestLanGuard(t *testing.T) {
	t.Fatal("not built: the LAN listener with HORUS_API_HOSTS, HORUS_API_LAN_BIND and HORUS_API_LAN_PORT, and the 8 requests of the row")
}

func TestPngToClient(t *testing.T) {
	t.Fatal("not built: the download route GET /files/<job id>, download_url in the result of generate_image, and the 4 bad downloads")
}

func TestRegisterRemote(t *testing.T) {
	t.Fatal("not built: horus register -http -url for Claude Code and Codex")
}
