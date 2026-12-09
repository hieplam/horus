//go:build goal

package goal

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// TestSessionStartsWhenNotReady is the oracle of the row
// session-starts-when-not-ready: with ComfyUI down, a new session starts over
// stdio and over HTTP. list_workflows answers with ready false. generate_image
// gets NOT_READY with action_by human and a next_step that says to start
// ComfyUI. When ComfyUI is up again, the next call of the same session makes
// the image, with no new session.
//
// The suite makes the stack ready, then stops ComfyUI with horus
// stop-comfyui and waits until horus ready names comfyui as down. It opens
// one session over stdio and one over /mcp of the main listener, each within
// 10 s. In each session: list_workflows, then generate_image, each within
// 10 s. Then it starts ComfyUI with horus start-comfyui, waits until horus
// ready exits 0, and calls generate_image again in each of the two sessions.
func TestSessionStartsWhenNotReady(t *testing.T) {
	needReady(t)
	token := stackToken(t)
	url := mainURL(t)

	// 1. ComfyUI down. The suite starts it again at the end, also when a
	// check fails.
	comfyMu.Lock()
	code, out := runProgram(t, comfyDir(), nil, "horus", "stop-comfyui")
	comfyMu.Unlock()
	if code != 0 {
		t.Fatalf("horus stop-comfyui: exit code %d\n%s\nThe row stops only a ComfyUI that horus started. Stop the ComfyUI on port 8188, run horus start-comfyui in the main checkout, then run the suite again. %s", code, out, comfyDirHint)
	}
	restarted := false
	start := func() {
		comfyMu.Lock()
		defer comfyMu.Unlock()
		if code, out := runProgram(t, comfyDir(), nil, "horus", "start-comfyui"); code != 0 {
			t.Fatalf("horus start-comfyui: exit code %d\n%s\n%s", code, out, comfyDirHint)
		}
		restarted = true
	}
	t.Cleanup(func() {
		if !restarted {
			start()
		}
	})
	waitReady(t, false, 60*time.Second)

	// 2. Two new sessions, while ComfyUI is down.
	type session struct {
		way    string
		client mcpClient
	}
	var sessions []session
	began := time.Now()
	if s, err := openStdio(); err != nil {
		t.Errorf("not built: with ComfyUI down, docker exec -i %s horus mcp gives no session: %v", apiContainer, err)
	} else {
		defer s.close()
		sessions = append(sessions, session{"stdio (docker exec -i horus-api horus mcp)", s})
	}
	if took := time.Since(began); took > 10*time.Second {
		t.Errorf("the session over stdio took %.1f s to start, want at most 10 s", took.Seconds())
	}
	began = time.Now()
	if s, err := openSession(url, token); err != nil {
		t.Errorf("not built: with ComfyUI down, /mcp of the main listener gives no session: %v", err)
	} else {
		defer s.close()
		sessions = append(sessions, session{"HTTP (/mcp of the main listener)", s})
	}
	if took := time.Since(began); took > 10*time.Second {
		t.Errorf("the session over HTTP took %.1f s to start, want at most 10 s", took.Seconds())
	}
	if len(sessions) == 0 {
		t.FailNow()
	}

	// 3. In each session: list_workflows answers, generate_image gets NOT_READY.
	for _, s := range sessions {
		a, took, err := call(s.client, "list_workflows", map[string]any{}, 10*time.Second)
		switch {
		case err != nil:
			t.Errorf("list_workflows over %s with ComfyUI down: %v", s.way, err)
		case !a.OK:
			t.Errorf("list_workflows with ComfyUI down: %s", failText("list_workflows", s.way, a))
		default:
			ready, _ := a.Result["ready"].(map[string]any)
			down := fmt.Sprint(ready["down"])
			if ready == nil || ready["ready"] != false || !strings.Contains(down, "comfyui") {
				t.Errorf("list_workflows over %s with ComfyUI down: ready is %v, want ready false and comfyui in down", s.way, a.Result["ready"])
			} else {
				t.Logf("list_workflows over %s with ComfyUI down: ok after %.1f s, ready false, down %s", s.way, took.Seconds(), down)
			}
		}
		a, took, err = call(s.client, "generate_image", imageArgs(seedOf(2)), 10*time.Second)
		switch {
		case err != nil:
			t.Errorf("generate_image over %s with ComfyUI down: %v", s.way, err)
		case a.OK:
			t.Errorf("generate_image over %s with ComfyUI down: ok is true, want NOT_READY", s.way)
		case a.Error == nil || a.Error.Code != "NOT_READY" || a.Error.ActionBy != "human":
			t.Errorf("generate_image with ComfyUI down: want NOT_READY with action_by human, got: %s", failText("generate_image", s.way, a))
		case !strings.Contains(strings.ToLower(a.Error.NextStep), "start") || !strings.Contains(strings.ToLower(a.Error.NextStep), "comfyui"):
			t.Errorf("generate_image over %s with ComfyUI down: next_step %q does not say to start ComfyUI", s.way, a.Error.NextStep)
		default:
			t.Logf("generate_image over %s with ComfyUI down: NOT_READY after %.1f s, next_step: %s", s.way, took.Seconds(), a.Error.NextStep)
		}
	}

	// 4. ComfyUI up again: the next call of the same session makes the image.
	start()
	waitReady(t, true, 3*time.Minute)
	made := 0
	for i, s := range sessions {
		a, took, err := call(s.client, "generate_image", imageArgs(seedOf(int64(3+i))), imageWithin)
		switch {
		case err != nil:
			t.Errorf("generate_image over %s after ComfyUI is up again: %v", s.way, err)
		case !a.OK:
			t.Errorf("after ComfyUI is up again: %s", failText("generate_image", s.way, a))
		default:
			path, _ := a.Result["path"].(string)
			keepOnFailure(t, path)
			t.Logf("generate_image over %s after ComfyUI is up again, in the same session: ok after %.1f s, %s", s.way, took.Seconds(), shown(path))
			made++
		}
	}
	t.Logf("sessions that started with ComfyUI down and made an image after it was up: %d of 2", made)
}

// waitReady waits until docker exec horus-api horus ready exits 0 (want
// true), or names comfyui as down (want false), within limit.
func waitReady(t *testing.T, want bool, limit time.Duration) {
	t.Helper()
	deadline := time.Now().Add(limit)
	for {
		code, out := runProgram(t, suiteDir, nil, "docker", "exec", apiContainer, "horus", "ready")
		if want && code == 0 {
			return
		}
		if !want && code != 0 && strings.Contains(out, "FAIL comfyui:") {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("horus ready is not in the wanted state (ready %v) after %s:\n%s", want, limit, out)
		}
		time.Sleep(2 * time.Second)
	}
}
