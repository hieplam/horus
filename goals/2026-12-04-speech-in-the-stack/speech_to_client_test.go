//go:build goal

package goal

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestSpeechToClient is the oracle of the row speech-to-client: an agent on
// another device gets the audio file on its own disk, byte for byte the file
// that horus wrote on the PC.
//
// The suite calls generate_speech of vi-speech over the LAN listener of the
// real stack, at the LAN address of the PC. download_url of the result must
// be the download route of the job on the LAN listener. The suite downloads
// it with the token into a scratch folder, and compares the SHA-256 of the
// download with the SHA-256 of the file at path on the PC. The answer must
// have Content-Type: audio/wav.
func TestSpeechToClient(t *testing.T) {
	needReady(t)
	token := stackToken(t)
	lan := lanAddress(t)
	lanBase := "http://" + lan + ":" + portOf(t, "HORUS_API_LAN_PORT", "8191")
	hide := func(s string) string { return strings.ReplaceAll(s, lan, "<LAN address>") }

	sess, err := openSession(lanBase+"/mcp", token)
	if err != nil {
		t.Fatalf("the LAN listener at the LAN address of the PC gives no session: %v. The .env of the stack needs HORUS_API_LAN_BIND=0.0.0.0 and HORUS_API_HOSTS (docs/setup.md#serve-the-home-network)", err)
	}
	defer sess.close()
	text := sentence(t, "english-words")
	needText(t, sess, text)

	const way = "the LAN listener"
	a, took, err := speak(sess, text)
	if err != nil {
		t.Fatalf("generate_speech over %s: %v", way, hide(err.Error()))
	}
	if !a.OK {
		t.Fatal(hide(failText("generate_speech", way, a)))
	}
	r := a.Result
	pcPath, bad := audioFile(t, r)
	keepOnFailure(t, pcPath)
	if len(bad) > 0 {
		t.Fatalf("generate_speech over %s: %s", way, strings.Join(bad, "; "))
	}
	jobID, _ := r["job_id"].(string)
	t.Logf("generate_speech over %s: ok after %.1f s, job_id %s, %v bytes", way, took.Seconds(), jobID, r["bytes"])
	if !jobIDForm.MatchString(jobID) {
		t.Fatalf("the result has no job_id in the form of a UUID: %v (%s)", r["job_id"], keysOf(r))
	}
	raw, has := r["download_url"]
	if !has {
		t.Fatalf("the result of generate_speech has no field download_url: %s", keysOf(r))
	}
	downloadURL, _ := raw.(string)
	if want := lanBase + "/files/" + jobID; downloadURL != want {
		t.Fatalf("download_url is %q, want %q", hide(fmt.Sprint(raw)), hide(want))
	}
	t.Logf("download_url: %s", hide(downloadURL))

	// The download: the audio file on the disk of the client, then the
	// SHA-256 of both files.
	req, err := http.NewRequest(http.MethodGet, downloadURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := (&http.Client{Timeout: 2 * time.Minute}).Do(req)
	if err != nil {
		t.Fatalf("GET download_url: no HTTP answer: %v", withoutAddress(err))
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("GET download_url: %v", withoutAddress(err))
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET download_url with the token: HTTP %d: %.300s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	reached := 0
	if got := resp.Header.Get("Content-Type"); got != "audio/wav" {
		t.Errorf("the answer of download_url has Content-Type %q, want audio/wav", got)
	}
	dir, err := os.MkdirTemp("", "speech-to-client-")
	if err != nil {
		t.Fatal(err)
	}
	client := filepath.Join(dir, "download.wav")
	keepOnFailure(t, client, dir) // the file first, then its folder
	if err := os.WriteFile(client, body, 0o644); err != nil {
		t.Fatal(err)
	}
	onPC, onClient := sha256Of(t, pcPath), sha256Of(t, client)
	t.Logf("the SHA-256 of the audio file that horus wrote on the PC: %s", onPC)
	t.Logf("the SHA-256 of the audio file on the disk of the client:  %s (%d bytes)", onClient, len(body))
	if onPC != onClient {
		t.Errorf("the download is not the audio file that horus wrote on the PC")
	} else if !t.Failed() {
		reached++
	}
	t.Logf("audio files that reached the client through the download route: %d", reached)
}

// sha256Of gives the SHA-256 of the file at p as hex.
func sha256Of(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read %s: %v", filepath.Base(p), err)
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
