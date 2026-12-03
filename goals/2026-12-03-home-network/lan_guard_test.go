//go:build goal

package goal

import (
	"crypto/rand"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestLanGuard is the oracle of the row lan-guard: on the home network, only
// a client with the token and a listed host gets in, and the Horus UI is
// never served there. Without the new settings, the home network gets no
// answer.
//
// Check 1: docker compose config of the compose.yaml of this checkout,
// without HORUS_API_LAN_BIND, HORUS_API_LAN_PORT and HORUS_API_HOSTS,
// publishes the LAN port only on 127.0.0.1. Checks 2 to 8: 7 requests to the
// LAN listener of the real stack at the LAN address of the PC, each with one
// fault, and the last with none: 401, 401, 403, 403, 404, 404, 200.
func TestLanGuard(t *testing.T) {
	right := 0

	// Check 1: the published address of the LAN port without the settings.
	bind := lanBindWithoutSettings(t)
	if bind == "127.0.0.1" {
		right++
	} else {
		t.Errorf("without HORUS_API_LAN_BIND, docker compose config publishes the LAN port 8191 on %q, want 127.0.0.1 only", bind)
	}
	t.Logf("the published address of the LAN port without HORUS_API_LAN_BIND: %s", bind)

	needReady(t)
	token := stackToken(t)
	lanPort := portOf(t, "HORUS_API_LAN_PORT", "8191")
	mainPort := portOf(t, "HORUS_API_PORT", "8190")
	url := "http://" + lanAddress(t) + ":" + lanPort
	cases := []struct {
		fault        string
		method, path string
		edit         func(r *http.Request)
		want         int
	}{
		{"no token", http.MethodPost, "/mcp", func(r *http.Request) { r.Header.Del("Authorization") }, http.StatusUnauthorized},
		{"a wrong token", http.MethodPost, "/mcp", func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+rand.Text()) }, http.StatusUnauthorized},
		{"a host that is not listed", http.MethodPost, "/mcp", func(r *http.Request) { r.Host = "horus.example.com:" + lanPort }, http.StatusForbidden},
		{"a foreign Origin header", http.MethodPost, "/mcp", func(r *http.Request) { r.Header.Set("Origin", "http://horus.example.com") }, http.StatusForbidden},
		{"the Horus UI", http.MethodGet, "/", nil, http.StatusNotFound},
		{"the Horus UI with the header Host: 127.0.0.1:" + mainPort, http.MethodGet, "/", func(r *http.Request) { r.Host = "127.0.0.1:" + mainPort }, http.StatusNotFound},
		{"a right request", http.MethodPost, "/mcp", nil, http.StatusOK},
	}
	var got []string
	for _, c := range cases {
		var req *http.Request
		var err error
		if c.method == http.MethodPost {
			req, err = mcpPost(url+c.path, token, "", initialize(), c.edit)
		} else {
			req, err = http.NewRequest(c.method, url+c.path, nil)
			if err == nil {
				req.Header.Set("Authorization", "Bearer "+token)
				if c.edit != nil {
					c.edit(req)
				}
			}
		}
		if err != nil {
			t.Fatal(err)
		}
		resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
		if err != nil {
			t.Fatalf("%s: no answer from the LAN listener at the LAN address of the PC, port %s: %v. The .env of the stack needs HORUS_API_LAN_BIND=0.0.0.0 and HORUS_API_HOSTS (docs/setup.md#serve-the-home-network)", c.fault, lanPort, withoutAddress(err))
		}
		server, session := "", resp.Header.Get("Mcp-Session-Id")
		if resp.StatusCode == http.StatusOK && c.method == http.MethodPost {
			var init struct {
				ServerInfo struct {
					Name string `json:"name"`
				} `json:"serverInfo"`
			}
			if raw, err := rpcResult(resp, 1); err == nil {
				_ = json.Unmarshal(raw, &init)
			}
			server = init.ServerInfo.Name
		}
		resp.Body.Close()
		if session != "" {
			(&mcpSession{url: url + "/mcp", token: token, id: session}).close()
		}
		got = append(got, strconv.Itoa(resp.StatusCode))
		switch {
		case resp.StatusCode != c.want:
			t.Errorf("%s: HTTP %d, want %d", c.fault, resp.StatusCode, c.want)
		case c.want == http.StatusUnauthorized && !strings.HasPrefix(resp.Header.Get("WWW-Authenticate"), "Bearer"):
			t.Errorf("%s: 401 without WWW-Authenticate: Bearer", c.fault)
		case c.want == http.StatusOK && server != "horus":
			t.Errorf("%s: 200, but the answer to initialize names the server %q, want horus", c.fault, server)
		default:
			right++
		}
		t.Logf("%s: HTTP %d", c.fault, resp.StatusCode)
	}
	t.Logf("the 7 answers: %s", strings.Join(got, ", "))
	t.Logf("checks with the right result: %d of 8", right)
}

// lanBindWithoutSettings gives the host address on which docker compose
// config publishes the LAN port 8191 of horus-api, from the compose.yaml of
// this checkout, with an empty env file and without the settings of the LAN
// listener in the environment. It gives "none" when no port line publishes
// 8191, and the addresses with "," when two or more lines do.
func lanBindWithoutSettings(t *testing.T) string {
	t.Helper()
	compose, err := filepath.Abs(filepath.Join(suiteDir, "compose.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	empty := filepath.Join(t.TempDir(), "empty.env")
	if err := os.WriteFile(empty, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	var env []string
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(strings.ToUpper(name), "HORUS_") || strings.HasPrefix(strings.ToUpper(name), "COMPOSE_") {
			continue
		}
		env = append(env, kv)
	}
	// Only the standard output: docker compose writes a warning for each
	// empty setting to the standard error.
	cmd := exec.Command("docker", "compose", "-f", compose, "--env-file", empty, "config", "--format", "json")
	cmd.Dir, cmd.Env = t.TempDir(), env
	stdout, err := cmd.Output()
	if err != nil {
		var stderr []byte
		if exit, ok := err.(*exec.ExitError); ok {
			stderr = exit.Stderr
		}
		t.Fatalf("docker compose config: %v\n%s", err, stderr)
	}
	out := string(stdout)
	var cfg struct {
		Services map[string]struct {
			Ports []struct {
				HostIP    string `json:"host_ip"`
				Target    int    `json:"target"`
				Published string `json:"published"`
			} `json:"ports"`
		} `json:"services"`
	}
	if err := json.Unmarshal([]byte(out), &cfg); err != nil {
		t.Fatalf("docker compose config is not JSON: %v\n%s", err, out)
	}
	var binds []string
	for _, p := range cfg.Services["horus-api"].Ports {
		if p.Target == 8191 || p.Published == "8191" {
			binds = append(binds, p.HostIP)
		}
	}
	if len(binds) == 0 {
		return "none"
	}
	return strings.Join(binds, ",")
}
