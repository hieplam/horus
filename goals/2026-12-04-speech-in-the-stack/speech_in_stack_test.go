//go:build goal

package goal

import (
	"fmt"
	"strings"
	"testing"
)

// TestSpeechInStack is the oracle of the row speech-in-stack: an agent of the
// stack calls generate_speech of vi-speech over stdio and over HTTP. It gets
// the audio file at a host path in a shared folder, with its transcript. The
// Horus UI lists the speech job.
//
// The suite makes one call over stdio (docker exec -i horus-api horus mcp)
// and one over /mcp of the main listener, each with a sentence of
// tests/speech/sentences.json. For each call it checks: ok is true; the path
// of the result is a host path in a shared folder, the file is there with the
// size of bytes, and it starts with the header of a WAV file; the share of
// wrong words of the transcript is at most the limit of the row speech-real;
// the job row of job_id in horus-db has the tool generate_speech, the work
// queue jobs.speech and the state succeeded. Then /api/summary of the main
// listener must list both jobs.
func TestSpeechInStack(t *testing.T) {
	checkWrongShare(t)
	limit := wrongWordLimit(t)
	needReady(t)
	token := stackToken(t)

	overHTTP, err := openSession(mainURL(t), token)
	if err != nil {
		t.Fatalf("/mcp of the main listener gives no session: %v", err)
	}
	defer overHTTP.close()
	overStdio, err := openStdio()
	if err != nil {
		t.Fatalf("docker exec -i %s horus mcp gives no session: %v", apiContainer, err)
	}
	defer overStdio.close()

	calls := []struct {
		way      string
		client   mcpClient
		sentence string
	}{
		{"stdio (docker exec -i horus-api horus mcp)", overStdio, "plain"},
		{"HTTP (/mcp of the main listener)", overHTTP, "commas"},
	}
	made := 0
	jobsOf := map[string]string{} // the job id of each call that ended with ok, by its way
	for _, c := range calls {
		text := sentence(t, c.sentence)
		needText(t, overHTTP, text)
		a, took, err := speak(c.client, text)
		if err != nil {
			t.Errorf("generate_speech over %s: %v", c.way, err)
			continue
		}
		if !a.OK {
			t.Error(failText("generate_speech", c.way, a))
			continue
		}
		r := a.Result
		path, bad := audioFile(t, r)
		keepOnFailure(t, path)
		transcript, _ := r["transcript"].(string)
		share := wrongShare(text, transcript)
		if share > limit {
			bad = append(bad, fmt.Sprintf("the share of wrong words of the transcript is %.3f, above the limit %.3f", share, limit))
		}
		id, _ := r["job_id"].(string)
		switch row, err := readJob(t, id); {
		case id == "":
			bad = append(bad, "the result has no job_id, so the suite finds no job row: "+keysOf(r))
		case err != nil:
			bad = append(bad, "the job row: "+err.Error())
		default:
			jobsOf[c.way] = id
			if row.tool != "generate_speech" || row.workQueue != "jobs.speech" || row.state != "succeeded" {
				bad = append(bad, fmt.Sprintf("the job row %s has the tool %q, the work queue %q and the state %q, want generate_speech, jobs.speech and succeeded",
					id, row.tool, row.workQueue, row.state))
			}
		}
		t.Logf("generate_speech over %s: ok after %.1f s, job_id %s, file %s, %v bytes, share of wrong words %.3f (limit %.3f)\n  text:       %s\n  transcript: %s",
			c.way, took.Seconds(), id, shown(path), r["bytes"], share, limit, text, transcript)
		if len(bad) > 0 {
			t.Errorf("generate_speech over %s: %s", c.way, strings.Join(bad, "; "))
			continue
		}
		made++
	}

	// The Horus UI lists both jobs.
	if len(jobsOf) > 0 {
		listed := summaryJobs(t)
		for _, c := range calls {
			id, ok := jobsOf[c.way]
			if !ok {
				continue
			}
			if list, has := listed[id]; has {
				t.Logf("/api/summary lists the job %s of the call over %s in %s", id, c.way, list)
			} else {
				t.Errorf("/api/summary of the main listener does not list the job %s of the call over %s", id, c.way)
			}
		}
	}
	t.Logf("speech calls in the stack that ended with an audio file: %d of %d", made, len(calls))
}
