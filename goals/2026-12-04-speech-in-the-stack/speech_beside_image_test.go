//go:build goal

package goal

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// imageSubject is the subject of the image of the row: a short flat vector
// scene in the form of the examples of describe_workflow of it-illustration.
const imageSubject = "A clean flat vector illustration with dark navy outlines and flat pastel fills. On the left, a mint-green " +
	"server box sends sun-yellow envelopes onto a lilac conveyor belt. On the right, a sky-blue laptop takes them off the belt. " +
	"The background is plain very pale blue. The picture contains no text of any kind: no letters, no digits, no symbols and no logos."

// imageSide is the width and the height of the image: the smallest side of
// it-illustration.
const imageSide = 512

// besideLimit is the longest time of the speech call while the image job
// runs (the spec, row speech-beside-image).
const besideLimit = 60 * time.Second

// TestSpeechBesideImage is the oracle of the row speech-beside-image: a
// speech call does not wait for a running image job.
//
// First the suite checks that the stack makes speech at all: one call of
// generate_speech. When the stack refuses it, the row fails before the suite
// starts an image, so that a run before the build costs no GPU time. Then
// the suite starts generate_image of it-illustration over /mcp of the main
// listener, with the real ComfyUI, and waits until its job is running. Then
// it sends generate_speech of one sentence in a second session. The speech
// call must end with ok and a WAV file, in at most 60 s from its start, and
// at its end the image job must still be running: its call has not ended,
// and its job row in horus-db has the state running. The suite then waits
// until the image call ends, and deletes the PNG and the audio files.
func TestSpeechBesideImage(t *testing.T) {
	needReady(t)
	token := stackToken(t)
	url := mainURL(t)
	speechSess, err := openSession(url, token)
	if err != nil {
		t.Fatalf("/mcp of the main listener gives no session: %v", err)
	}
	defer speechSess.close()
	const way = "HTTP (/mcp of the main listener)"

	// 1. The stack makes speech at all. This call also starts the speech
	// worker of the slot, so the timed call below is a call of an agent
	// whose speech worker runs.
	probe, text := sentence(t, "plain"), sentence(t, "commas")
	needText(t, speechSess, probe)
	needText(t, speechSess, text)
	a, took, err := speak(speechSess, probe)
	if err != nil {
		t.Fatalf("generate_speech over %s: %v. The suite starts no image", way, err)
	}
	if !a.OK {
		t.Fatal(failText("generate_speech", way, a) + ". The suite starts no image")
	}
	probePath, bad := audioFile(t, a.Result)
	keepOnFailure(t, probePath)
	if len(bad) > 0 {
		t.Fatalf("the first generate_speech: %s. The suite starts no image", strings.Join(bad, "; "))
	}
	t.Logf("the first generate_speech: ok after %.1f s, started_worker %v", took.Seconds(), a.Result["started_worker"])

	// 2. The image job, in the background, until it runs.
	imageSess, err := openSession(url, token)
	if err != nil {
		t.Fatalf("/mcp of the main listener gives no second session: %v", err)
	}
	defer imageSess.close()
	before := activeJobs(t)
	type answer struct {
		raw json.RawMessage
		err error
	}
	answers := make(chan answer, 1)
	var ended atomic.Bool
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	go func() {
		raw, err := imageSess.callTool(ctx, "generate_image", map[string]any{"workflow": "it-illustration", "subject": imageSubject,
			"width": imageSide, "height": imageSide})
		ended.Store(true)
		answers <- answer{raw, err}
	}()
	imageID := runningJob(t, before, &ended)
	t.Logf("the image job %s runs", imageID)

	// 3. The speech call while the image job runs.
	s, took, err := speak(speechSess, text)
	imageEnded := ended.Load()
	row, rowErr := readJob(t, imageID)
	beside := 0
	switch {
	case err != nil:
		t.Errorf("generate_speech over %s while the image job runs: %v", way, err)
	case !s.OK:
		t.Error(failText("generate_speech", way, s) + " (while the image job runs)")
	default:
		speechPath, bad := audioFile(t, s.Result)
		keepOnFailure(t, speechPath)
		if took > besideLimit {
			bad = append(bad, fmt.Sprintf("the call took %.1f s, more than %.0f s", took.Seconds(), besideLimit.Seconds()))
		}
		if imageEnded {
			bad = append(bad, "the call of generate_image ended before the speech call")
		}
		switch {
		case rowErr != nil:
			bad = append(bad, "the job row of the image: "+rowErr.Error())
		case row.state != "running":
			bad = append(bad, fmt.Sprintf("at the end of the speech call, the image job %s has the state %q, want running", imageID, row.state))
		}
		t.Logf("generate_speech while the image job runs: ok after %.1f s (limit %.0f s), image job %s, file %s",
			took.Seconds(), besideLimit.Seconds(), row.state, shown(speechPath))
		if len(bad) > 0 {
			t.Errorf("generate_speech while the image job runs: %s", strings.Join(bad, "; "))
		} else {
			beside++
		}
	}
	t.Logf("speech calls that ended while an image job runs: %d", beside)

	// 4. The end of the image call.
	img := <-answers
	if img.err != nil {
		t.Logf("generate_image: %v", img.err)
		return
	}
	if ia, err := answerOf("generate_image", img.raw); err == nil && ia.OK {
		png, _ := ia.Result["path"].(string)
		keepOnFailure(t, png)
		t.Logf("generate_image: ok, job_id %v", ia.Result["job_id"])
	} else if err == nil {
		t.Log(failText("generate_image", way, ia))
	}
}

// activeJobs gives the state (queued or running) of each job that waits or
// runs now, by its id, from /api/summary of the main listener of the real
// stack.
func activeJobs(t *testing.T) map[string]string {
	t.Helper()
	out := map[string]string{}
	for id, list := range summaryJobs(t) {
		switch list {
		case "queue":
			out[id] = "queued"
		case "running_jobs":
			out[id] = "running"
		}
	}
	return out
}

// runningJob waits until a job that was not in before runs, and gives its
// id. It ends the test when the call ended first, when more than one new job
// shows, or after 15 minutes: the row needs the stack without other calls.
func runningJob(t *testing.T, before map[string]string, ended *atomic.Bool) string {
	t.Helper()
	deadline := time.Now().Add(15 * time.Minute)
	for {
		var found []string
		now := activeJobs(t)
		for id := range now {
			if _, old := before[id]; !old {
				found = append(found, id)
			}
		}
		switch {
		case len(found) == 1 && now[found[0]] == "running":
			return found[0]
		case len(found) > 1:
			t.Fatalf("%d new jobs wait or run in the real stack: the row needs the stack without other calls", len(found))
		case ended.Load():
			t.Fatal("the call of generate_image ended before its job ran")
		case time.Now().After(deadline):
			t.Fatal("the job of the call of generate_image does not run after 15 minutes")
		}
		time.Sleep(200 * time.Millisecond)
	}
}
