//go:build goal

// Package goal holds the goal rows of
// docs/specs/2026-12-09-caller-contract.md: one test function for each row.
// Run it with
//
//	go test -tags goal -v -timeout 60m ./goals/2026-12-09-caller-contract
//
// The suite runs on the PC against the real stack horus (the spec, "Ratified
// goal"): the real ComfyUI on port 8188, the real speech models and the main
// listener. It needs Docker Desktop with the real stack up, Go, and the horus
// program on the PATH (horus start-comfyui and horus stop-comfyui).
//
// The row session-starts-when-not-ready stops the ComfyUI on port 8188 with
// horus stop-comfyui, and starts it again with horus start-comfyui. At the
// end, ComfyUI is in the state that it had before the suite.
//
// Each row deletes the files that it made when it passes. When a check
// fails, the row keeps them and prints their paths.
package goal

// Each row has its oracle in its own file: <row>_test.go.
