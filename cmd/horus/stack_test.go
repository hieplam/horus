// Tests of the readiness of the stack through the wiring of cmd/horus, with
// no Docker: horus worker and horus api in this process on a test database,
// and the fake ComfyUI of comfytest. The goal rows stack-starts-together and
// ready-when-four-up run the same parts in containers.
package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/hieplam/horus/internal/jobdata"
	"github.com/hieplam/horus/internal/mcpserver"
	"github.com/hieplam/horus/internal/postgres/pgtest"
	"github.com/hieplam/horus/internal/settings"
)

// freeAddr gives an address of 127.0.0.1 with a free port.
func freeAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().String()
}

// TestReadinessOnPostgres: with horus worker and horus api up, and ComfyUI
// up, the report is 4 of 4, /readyz answers 200 and /livez 200. ComfyUI
// down names comfyui. The worker stopped names horus-worker at once: its
// worker lock is gone. horus api stopped names horus-api.
func TestReadinessOnPostgres(t *testing.T) {
	pgtest.Need(t)
	url := pgtest.URL(t)
	f := imageEnv(t)
	addr := freeAddr(t)
	t.Setenv("HORUS_DATABASE_URL", url)
	t.Setenv("HORUS_API_PORT", strings.Split(addr, ":")[1])
	settings.Reset()

	wctx, stopWorker := context.WithCancel(context.Background())
	defer stopWorker()
	var wlog lockedBuffer
	workerDone := make(chan error, 1)
	go func() { workerDone <- runWorker(wctx, &wlog) }()

	actx, stopAPI := context.WithCancel(context.Background())
	defer stopAPI()
	var alog lockedBuffer
	apiDone := make(chan error, 1)
	go func() { apiDone <- runAPI(actx, addr, "", &alog) }()

	stack, done := stackOf(context.Background(), localAPI())
	defer done()
	ready := func() jobdata.Readiness { return stack.Ready(context.Background()) }
	eventually(t, "4 of 4", 15*time.Second, func() bool { return ready().Ready })

	resp, err := http.Get("http://" + addr + "/readyz")
	if err != nil {
		t.Fatal(err)
	}
	var report jobdata.Readiness
	_ = json.NewDecoder(resp.Body).Decode(&report)
	resp.Body.Close()
	if resp.StatusCode != 200 || !report.Ready || report.Up != 4 {
		t.Errorf("/readyz: %d %+v", resp.StatusCode, report)
	}

	f.SetDown(true)
	if r := ready(); r.Ready || strings.Join(r.Down, ",") != jobdata.DependencyComfyUI {
		t.Errorf("ComfyUI down: %+v", r)
	}
	resp, err = http.Get("http://" + addr + "/readyz")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Errorf("/readyz with ComfyUI down: %d, want 503", resp.StatusCode)
	}
	f.SetDown(false)

	stopWorker()
	if err := <-workerDone; err != nil {
		t.Fatalf("the worker: %v", err)
	}
	if r := ready(); r.Ready || strings.Join(r.Down, ",") != jobdata.DependencyWorker ||
		!strings.Contains(r.Checks[2].Detail, "no worker holds the worker lock") {
		t.Errorf("the worker stopped: %+v", r)
	}

	stopAPI()
	if err := <-apiDone; err != nil {
		t.Fatalf("horus api: %v", err)
	}
	if r := ready(); r.Ready || !strings.Contains(strings.Join(r.Down, ","), jobdata.DependencyAPI) {
		t.Errorf("horus api stopped: %+v", r)
	}
	if !strings.Contains(alog.String(), "horus api: serves /mcp, the Horus UI, /readyz and /livez on http://"+addr) || !strings.Contains(alog.String(), "horus api: stopped") {
		t.Errorf("the log of horus api:\n%s", alog.String())
	}
}

// TestAPIServesMCP: horus api serves /mcp with the token of HORUS_API_TOKEN.
// initialize with the token gets 200 and a session, without it 401. The log
// says that /mcp needs the token, and never has the token. Without
// HORUS_API_TOKEN, the log says why /mcp refuses each request.
func TestAPIServesMCP(t *testing.T) {
	pgtest.Need(t)
	url := pgtest.URL(t)
	imageEnv(t)
	for _, token := range []string{rand.Text(), ""} {
		addr := freeAddr(t)
		t.Setenv("HORUS_DATABASE_URL", url)
		t.Setenv("HORUS_API_PORT", strings.Split(addr, ":")[1])
		t.Setenv("HORUS_API_TOKEN", token)
		settings.Reset()
		wctx, stopWorker := context.WithCancel(context.Background())
		workerDone := make(chan error, 1)
		go func() { workerDone <- runWorker(wctx, io.Discard) }()
		actx, stopAPI := context.WithCancel(context.Background())
		var alog lockedBuffer
		apiDone := make(chan error, 1)
		go func() { apiDone <- runAPI(actx, addr, "", &alog) }()

		initialize := func(bearer string) (int, string) {
			body := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"0"}}}`
			req, err := http.NewRequest(http.MethodPost, "http://"+addr+"/mcp", strings.NewReader(body))
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Accept", "application/json, text/event-stream")
			if bearer != "" {
				req.Header.Set("Authorization", "Bearer "+bearer)
			}
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				return 0, err.Error()
			}
			defer resp.Body.Close()
			b, _ := io.ReadAll(resp.Body)
			return resp.StatusCode, resp.Header.Get("Mcp-Session-Id") + " " + string(b)
		}
		if token != "" {
			eventually(t, "/mcp answers initialize with 200", 15*time.Second, func() bool {
				code, _ := initialize(token)
				return code == http.StatusOK
			})
			if code, body := initialize(token); code != http.StatusOK || !strings.Contains(body, `"name":"horus"`) {
				t.Errorf("initialize with the token: %d %s", code, body)
			}
			if code, _ := initialize(""); code != http.StatusUnauthorized {
				t.Errorf("initialize without the token: %d, want 401", code)
			}
		} else {
			eventually(t, "horus api serves", 15*time.Second, func() bool {
				code, _ := initialize("")
				return code != 0
			})
			if code, body := initialize(rand.Text()); code != http.StatusUnauthorized || !strings.Contains(body, "HORUS_API_TOKEN is not set") {
				t.Errorf("initialize without HORUS_API_TOKEN on the server: %d %s", code, body)
			}
		}
		stopAPI()
		<-apiDone
		stopWorker()
		<-workerDone
		log := alog.String()
		wantLine := "horus api: /mcp needs the bearer token of HORUS_API_TOKEN"
		if token == "" {
			wantLine = "horus api: HORUS_API_TOKEN is not set, so /mcp refuses each request with 401"
		}
		if !strings.Contains(log, wantLine) {
			t.Errorf("the log of horus api has no line %q:\n%s", wantLine, log)
		}
		if token != "" && strings.Contains(log, token) {
			t.Error("the log of horus api has the token")
		}
	}
}

// TestReadyWithoutTheDatabase: horus ready on the host without
// HORUS_DATABASE_URL names horus-db and horus-worker, and says where to run
// it. horus api refuses to start.
func TestReadyWithoutTheDatabase(t *testing.T) {
	t.Setenv("HORUS_DATABASE_URL", "")
	settings.Reset()
	stack, done := stackOf(context.Background(), "http://127.0.0.1:1")
	defer done()
	r := stack.Ready(context.Background(), jobdata.DependencyDB, jobdata.DependencyWorker)
	if r.Checks[0].Up || !strings.Contains(r.Checks[0].Detail, "docker exec horus-api horus ready") {
		t.Errorf("no HORUS_DATABASE_URL: %+v", r.Checks)
	}
	var out bytes.Buffer
	if err := runAPI(context.Background(), "127.0.0.1:0", "", &out); err == nil || !strings.Contains(err.Error(), "HORUS_DATABASE_URL is not set") {
		t.Errorf("horus api without HORUS_DATABASE_URL: %v", err)
	}
}

// TestAPIServesLAN: with -lan-listen, horus api serves a second listener
// that has only /mcp (ADR 0045). /mcp there answers only to a listed host
// and the LAN port, with the token. Each other path gets 404, also with the
// Host header of the main listener. The main listener does not change. The
// log names the LAN listener and its listed hosts, and never has the token.
// With an empty HORUS_API_HOSTS, the LAN listener refuses each request with
// 403, and the text and the log name the setting.
func TestAPIServesLAN(t *testing.T) {
	pgtest.Need(t)
	url := pgtest.URL(t)
	imageEnv(t)
	token := rand.Text()
	for _, hosts := range []string{"192.168.1.20, horus-pc.lan", ""} {
		addr, lanAddr := freeAddr(t), freeAddr(t)
		mainPort, lanPort := strings.Split(addr, ":")[1], strings.Split(lanAddr, ":")[1]
		t.Setenv("HORUS_DATABASE_URL", url)
		t.Setenv("HORUS_API_PORT", mainPort)
		t.Setenv("HORUS_API_LAN_PORT", lanPort)
		t.Setenv("HORUS_API_HOSTS", hosts)
		t.Setenv("HORUS_API_TOKEN", token)
		settings.Reset()
		wctx, stopWorker := context.WithCancel(context.Background())
		workerDone := make(chan error, 1)
		go func() { workerDone <- runWorker(wctx, io.Discard) }()
		actx, stopAPI := context.WithCancel(context.Background())
		var alog lockedBuffer
		apiDone := make(chan error, 1)
		go func() { apiDone <- runAPI(actx, addr, lanAddr, &alog) }()

		// send makes one request to the server at server, with the Host
		// header host. A POST is initialize.
		send := func(method, server, path, host, bearer string) (int, string) {
			var body io.Reader
			if method == http.MethodPost {
				body = strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"0"}}}`)
			}
			req, err := http.NewRequest(method, "http://"+server+path, body)
			if err != nil {
				t.Fatal(err)
			}
			req.Host = host
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Accept", "application/json, text/event-stream")
			if bearer != "" {
				req.Header.Set("Authorization", "Bearer "+bearer)
			}
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				return 0, err.Error()
			}
			defer resp.Body.Close()
			b, _ := io.ReadAll(resp.Body)
			return resp.StatusCode, string(b)
		}
		listed := "192.168.1.20:" + lanPort
		if hosts != "" {
			eventually(t, "the LAN listener answers initialize with 200", 15*time.Second, func() bool {
				code, _ := send(http.MethodPost, lanAddr, "/mcp", listed, token)
				return code == http.StatusOK
			})
			for _, c := range []struct {
				name, method, path, host, bearer string
				want                             int
			}{
				{"the right request", http.MethodPost, "/mcp", listed, token, http.StatusOK},
				{"the second listed host", http.MethodPost, "/mcp", "horus-pc.lan:" + lanPort, token, http.StatusOK},
				{"no token", http.MethodPost, "/mcp", listed, "", http.StatusUnauthorized},
				{"a host that is not listed", http.MethodPost, "/mcp", "evil.example:" + lanPort, token, http.StatusForbidden},
				{"the Host of the main listener on /mcp", http.MethodPost, "/mcp", "127.0.0.1:" + mainPort, token, http.StatusForbidden},
				{"the Horus UI", http.MethodGet, "/", listed, token, http.StatusNotFound},
				{"the Horus UI with the Host of the main listener", http.MethodGet, "/", "127.0.0.1:" + mainPort, token, http.StatusNotFound},
				{"the summary of the page", http.MethodGet, "/api/summary", "127.0.0.1:" + mainPort, token, http.StatusNotFound},
				{"the events of the page", http.MethodGet, "/api/events", "127.0.0.1:" + mainPort, token, http.StatusNotFound},
				{"readyz", http.MethodGet, "/readyz", listed, token, http.StatusNotFound},
				{"livez", http.MethodGet, "/livez", listed, token, http.StatusNotFound},
				{"a path under /mcp", http.MethodPost, "/mcp/", listed, token, http.StatusNotFound},
			} {
				if code, body := send(c.method, lanAddr, c.path, c.host, c.bearer); code != c.want {
					t.Errorf("LAN listener, %s: %d %.200s, want %d", c.name, code, body, c.want)
				}
			}
			// The main listener does not change: the Horus UI, and no LAN
			// host on /mcp.
			if code, _ := send(http.MethodGet, addr, "/", "127.0.0.1:"+mainPort, ""); code != http.StatusOK {
				t.Errorf("main listener, the Horus UI: %d, want 200", code)
			}
			if code, _ := send(http.MethodPost, addr, "/mcp", "192.168.1.20:"+mainPort, token); code != http.StatusForbidden {
				t.Errorf("main listener, /mcp with a LAN host: %d, want 403", code)
			}
		} else {
			eventually(t, "the LAN listener serves", 15*time.Second, func() bool {
				code, _ := send(http.MethodPost, lanAddr, "/mcp", listed, token)
				return code != 0
			})
			for _, host := range []string{listed, "127.0.0.1:" + lanPort} {
				if code, body := send(http.MethodPost, lanAddr, "/mcp", host, token); code != http.StatusForbidden || !strings.Contains(body, "HORUS_API_HOSTS is empty") {
					t.Errorf("an empty HORUS_API_HOSTS, Host %s: %d %s, want 403 that names HORUS_API_HOSTS", host, code, body)
				}
			}
		}
		stopAPI()
		<-apiDone
		stopWorker()
		<-workerDone
		log := alog.String()
		wantLine := "horus api: the LAN listener serves only /mcp, the download route /files/<job id> and the upload route /uploads on http://" + lanAddr + ", to the Host <name>:" + lanPort +
			" for the names of HORUS_API_HOSTS: 192.168.1.20, horus-pc.lan; HORUS_API_TOKEN is set"
		if hosts == "" {
			wantLine = "horus api: the LAN listener on http://" + lanAddr + " refuses each request with 403, because HORUS_API_HOSTS is empty; HORUS_API_TOKEN is set"
		}
		if !strings.Contains(log, wantLine+"\n") {
			t.Errorf("the log of horus api has no line %q:\n%s", wantLine, log)
		}
		if strings.Contains(log, token) {
			t.Error("the log of horus api has the token")
		}
	}
}

// TestLANLine: the log line of the LAN listener without -lan-listen, and
// without the token. It never has the token.
func TestLANLine(t *testing.T) {
	if got := lanLine("", mcpserver.LANConfig{Hosts: []string{"192.168.1.20"}, Port: 8191}, true); got != "horus api: no LAN listener, because horus api got no -lan-listen" {
		t.Errorf("no -lan-listen: %q", got)
	}
	got := lanLine("0.0.0.0:8191", mcpserver.LANConfig{Hosts: []string{"192.168.1.20"}, Port: 8191}, false)
	if want := "horus api: the LAN listener serves only /mcp, the download route /files/<job id> and the upload route /uploads on http://0.0.0.0:8191, to the Host <name>:8191 for the names of HORUS_API_HOSTS: 192.168.1.20; HORUS_API_TOKEN is not set, so it refuses each request with 401"; got != want {
		t.Errorf("no token:\n got %q\nwant %q", got, want)
	}
}

// TestAPIServesFiles: horus api serves the download route /files/<job id>
// on the main listener and on the LAN listener (ADR 0046), behind the checks
// of its listener, and the route reads the job store: an unknown job id
// gets 404 with the text of the job store, a request without the token 401,
// and the Host of the main listener on the LAN listener 403.
func TestAPIServesFiles(t *testing.T) {
	pgtest.Need(t)
	url := pgtest.URL(t)
	imageEnv(t)
	token := rand.Text()
	addr, lanAddr := freeAddr(t), freeAddr(t)
	mainPort, lanPort := strings.Split(addr, ":")[1], strings.Split(lanAddr, ":")[1]
	t.Setenv("HORUS_DATABASE_URL", url)
	t.Setenv("HORUS_API_PORT", mainPort)
	t.Setenv("HORUS_API_LAN_PORT", lanPort)
	t.Setenv("HORUS_API_HOSTS", "192.168.1.20")
	t.Setenv("HORUS_API_TOKEN", token)
	settings.Reset()
	// The worker applies the schema horus to the test database.
	wctx, stopWorker := context.WithCancel(context.Background())
	workerDone := make(chan error, 1)
	go func() { workerDone <- runWorker(wctx, io.Discard) }()
	actx, stopAPI := context.WithCancel(context.Background())
	var alog lockedBuffer
	apiDone := make(chan error, 1)
	go func() { apiDone <- runAPI(actx, addr, lanAddr, &alog) }()
	defer func() {
		stopAPI()
		<-apiDone
		stopWorker()
		<-workerDone
	}()
	get := func(server, path, host, bearer string) (int, string) {
		req, err := http.NewRequest(http.MethodGet, "http://"+server+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Host = host
		if bearer != "" {
			req.Header.Set("Authorization", "Bearer "+bearer)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return 0, err.Error()
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}
	unknown := "/files/01a1f866-0d00-7fff-bfff-ffffffffffff"
	listed := "192.168.1.20:" + lanPort
	eventually(t, "the LAN listener reads the job store", 15*time.Second, func() bool {
		code, _ := get(lanAddr, unknown, listed, token)
		return code == http.StatusNotFound
	})
	for _, c := range []struct {
		name, server, host, bearer string
		want                       int
		text                       string
	}{
		{"main listener, an unknown job id", addr, "127.0.0.1:" + mainPort, token, http.StatusNotFound, "no job has the id"},
		{"main listener, no token", addr, "127.0.0.1:" + mainPort, "", http.StatusUnauthorized, "the download route needs the header Authorization"},
		{"main listener, a LAN host", addr, "192.168.1.20:" + mainPort, token, http.StatusForbidden, "answers only to the Host 127.0.0.1"},
		{"LAN listener, an unknown job id", lanAddr, listed, token, http.StatusNotFound, "no job has the id"},
		{"LAN listener, no token", lanAddr, listed, "", http.StatusUnauthorized, "the download route needs the header Authorization"},
		{"LAN listener, the Host of the main listener", lanAddr, "127.0.0.1:" + mainPort, token, http.StatusForbidden, "the LAN listener answers only to the Host"},
	} {
		if code, body := get(c.server, unknown, c.host, c.bearer); code != c.want || !strings.Contains(body, c.text) {
			t.Errorf("%s: %d %.200s, want %d that says %q", c.name, code, body, c.want, c.text)
		}
	}
}
