//go:build goal

// Package goal holds the goal rows of
// docs/specs/2026-12-04-speech-in-the-stack.md: one test function for each
// row. Run it with
//
//	go test -tags goal -v ./goals/2026-12-04-speech-in-the-stack
//
// The suite runs on the PC against the real stack horus (the spec, "Ratified
// goal"): the real speech models, the real ComfyUI on port 8188, the main
// listener and the LAN listener. It never stops, restarts or rebuilds the
// stack, and it only reads horus-db. It needs Docker Desktop with the real
// stack up, Go, and the horus program on the PATH (horus start-comfyui).
//
// The row speech-setup-in-stack also runs a Go test of this repo that the
// build task adds: TestInstallSpeechWorkflowInStack in internal/mcpserver.
// speech_setup_in_stack_test.go gives what that test does and the two log
// lines that this suite reads.
//
// Each row deletes the audio files and the PNG that it made when it passes.
// When a check fails, the row keeps them and prints their paths.
package goal

// Each row has its oracle in its own file: <row>_test.go.
