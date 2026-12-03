//go:build goal

package goal

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// fakeClientSource is the fake claude and the fake codex (the same program).
// It appends its arguments, as one JSON list, to the file of FAKE_RECORD.
// "mcp get" exits 1 (the client does not know horus yet), "mcp add" exits 0.
const fakeClientSource = `package main

import (
	"encoding/json"
	"os"
)

func main() {
	line, _ := json.Marshal(os.Args[1:])
	f, err := os.OpenFile(os.Getenv("FAKE_RECORD"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err == nil {
		f.Write(append(line, '\n'))
		f.Close()
	}
	if len(os.Args) > 2 && os.Args[2] == "get" {
		os.Exit(1)
	}
}
`

// repoRoot is the folder with go.mod, found from the folder of the test.
func repoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("no go.mod above the folder of the test")
		}
		dir = parent
	}
}

func goBuild(t *testing.T, dir, out string, args ...string) {
	t.Helper()
	cmd := exec.Command("go", append([]string{"build", "-o", out}, args...)...)
	cmd.Dir = dir
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build %s: %v\n%s", out, err, b)
	}
}

// TestRegisterRemote: on another device, one horus command adds horus at a LAN
// URL to Claude Code and to Codex. The config names the variable of the token,
// never the token. A URL with a user part, a query or a fragment is refused.
func TestRegisterRemote(t *testing.T) {
	// The suffix of a program of this platform: ".exe" on Windows, else empty.
	exeOut, err := exec.Command("go", "env", "GOEXE").Output()
	if err != nil {
		t.Fatal(err)
	}
	exe := strings.TrimSpace(string(exeOut))
	work := t.TempDir()
	bin := filepath.Join(work, "bin")
	if err := os.Mkdir(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	fakeSrc := filepath.Join(work, "fake")
	if err := os.Mkdir(fakeSrc, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(fakeSrc, "main.go"), []byte(fakeClientSource), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(fakeSrc, "go.mod"), []byte("module fake\n\ngo 1.21\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	goBuild(t, fakeSrc, filepath.Join(bin, "claude"+exe), ".")
	goBuild(t, fakeSrc, filepath.Join(bin, "codex"+exe), ".")
	horus := filepath.Join(work, "horus"+exe)
	goBuild(t, repoRoot(t), horus, "./cmd/horus")

	// A token made at run time. It must never reach a client.
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		t.Fatal(err)
	}
	token := hex.EncodeToString(raw)

	run := func(record string, args ...string) (string, error) {
		cmd := exec.Command(horus, args...)
		cmd.Dir = work
		cmd.Env = append(os.Environ(),
			"PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"),
			"FAKE_RECORD="+record,
			"HORUS_API_TOKEN="+token,
			"HORUS_ROOT=")
		b, err := cmd.CombinedOutput()
		return string(b), err
	}
	recorded := func(record string) [][]string {
		b, err := os.ReadFile(record)
		if err != nil {
			return nil
		}
		var all [][]string
		for _, l := range strings.Split(strings.TrimSpace(string(b)), "\n") {
			var a []string
			if err := json.Unmarshal([]byte(l), &a); err != nil {
				t.Fatalf("record line %q: %v", l, err)
			}
			all = append(all, a)
		}
		return all
	}

	const url = "http://192.168.1.20:8191/mcp"
	want := map[string][]string{
		"claude": {"mcp", "add", "--scope", "user", "--transport", "http", "horus", url, "--header", "Authorization: Bearer ${HORUS_API_TOKEN}"},
		"codex":  {"mcp", "add", "horus", "--url", url, "--bearer-token-env-var", "HORUS_API_TOKEN"},
	}
	for _, client := range []string{"claude", "codex"} {
		record := filepath.Join(work, client+".log")
		out, err := run(record, "register", "-client", client, "-http", "-url", url)
		if err != nil {
			t.Fatalf("%s: horus register: %v\n%s", client, err, out)
		}
		calls := recorded(record)
		if len(calls) != 2 {
			t.Fatalf("%s: %d calls, want 2 (mcp get, mcp add): %v", client, len(calls), calls)
		}
		got := calls[1]
		t.Logf("%s arguments: %q", client, got)
		if strings.Join(got, "\x00") != strings.Join(want[client], "\x00") {
			t.Fatalf("%s arguments:\n%q\nwant:\n%q", client, got, want[client])
		}
		all, _ := os.ReadFile(record)
		if strings.Contains(string(all), token) || strings.Contains(string(all), "127.0.0.1") {
			t.Fatalf("%s: the record has the token or 127.0.0.1:\n%s", client, all)
		}
	}

	for name, bad := range map[string]string{
		"user part": "http://user@192.168.1.20:8191/mcp",
		"query":     "http://192.168.1.20:8191/mcp?access=" + token,
		"fragment":  "http://192.168.1.20:8191/mcp#" + token,
	} {
		record := filepath.Join(work, "bad-"+strings.ReplaceAll(name, " ", "-")+".log")
		out, err := run(record, "register", "-http", "-url", bad)
		if err == nil {
			t.Fatalf("%s: horus accepted %q:\n%s", name, bad, out)
		}
		if !strings.Contains(out, name) || strings.Contains(out, token) {
			t.Fatalf("%s: the refusal does not name the part, or shows the token:\n%s", name, out)
		}
		if calls := recorded(record); len(calls) != 0 {
			t.Fatalf("%s: a client ran after the refusal: %v", name, calls)
		}
		t.Logf("refused (%s): %s", name, strings.TrimSpace(strings.ReplaceAll(out, token, "<token>")))
	}
}
