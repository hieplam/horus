// Tests of /mcp (http.go): the 4 checks in front of the Streamable HTTP
// handler and their order, the same tools and gate over HTTP, and a client
// that goes away. The server runs on the job queue of queue_test.go. Each
// test makes its token at run time.
package mcpserver

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hieplam/horus/internal/jobdata"
	"github.com/hieplam/horus/internal/jobs"
)

// httpEnv is /mcp on 127.0.0.1 of a free port, in front of a server of the
// stack.
type httpEnv struct {
	*stackEnv
	url   string // http://127.0.0.1:<port>/mcp
	host  string // 127.0.0.1:<port>
	token string
}

// newHTTPEnv starts /mcp with the token token ("" = HORUS_API_TOKEN is not
// set).
func newHTTPEnv(t *testing.T, token string) *httpEnv {
	t.Helper()
	e := newStackEnv(t, jobs.Config{})
	srv := httptest.NewUnstartedServer(nil)
	port := srv.Listener.Addr().(*net.TCPAddr).Port
	srv.Config.Handler = NewHTTP(e.images, noFilesSetup{}, nil, e.opts, HTTPConfig{Token: token, Ports: []int{port}})
	srv.Start()
	t.Cleanup(func() {
		srv.CloseClientConnections()
		srv.Close()
	})
	return &httpEnv{stackEnv: e, url: srv.URL + "/mcp", host: srv.Listener.Addr().String(), token: token}
}

// initBody is the JSON-RPC request initialize.
var initBody = map[string]any{"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": map[string]any{
	"protocolVersion": "2025-06-18", "capabilities": map[string]any{}, "clientInfo": map[string]any{"name": "http-test", "version": "0"}}}

// post sends one JSON-RPC message to /mcp. edit changes the request before
// it goes. The caller closes the body.
func (h *httpEnv) post(t *testing.T, ctx context.Context, session string, msg any, edit func(r *http.Request)) *http.Response {
	t.Helper()
	body, err := json.Marshal(msg)
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, h.url, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("Authorization", "Bearer "+h.token)
	if session != "" {
		req.Header.Set(sessionHeader, session)
	}
	if edit != nil {
		edit(req)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

// status sends initialize with edit, and gives the status code and the body.
func (h *httpEnv) status(t *testing.T, edit func(r *http.Request)) (int, string) {
	t.Helper()
	resp := h.post(t, context.Background(), "", initBody, edit)
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

// TestHTTPGuard sends the 5 requests of the goal row http-guard: each one
// has exactly one fault, and the last has none. Then it checks the order of
// the checks: Host, Origin, token, readiness.
func TestHTTPGuard(t *testing.T) {
	h := newHTTPEnv(t, rand.Text())
	cases := []struct {
		name string
		edit func(r *http.Request)
		want int
	}{
		{"no token", func(r *http.Request) { r.Header.Del("Authorization") }, http.StatusUnauthorized},
		{"a wrong token", func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+rand.Text()) }, http.StatusUnauthorized},
		{"a wrong Host", func(r *http.Request) { r.Host = "evil.example:" + strings.Split(h.host, ":")[1] }, http.StatusForbidden},
		{"a foreign Origin", func(r *http.Request) { r.Header.Set("Origin", "http://evil.example") }, http.StatusForbidden},
		{"the right request", nil, http.StatusOK},
	}
	refused := 0
	for _, c := range cases {
		code, body := h.status(t, c.edit)
		if code != c.want {
			t.Errorf("%s: %d %s, want %d", c.name, code, body, c.want)
			continue
		}
		if code != http.StatusOK {
			refused++
		}
	}
	if refused != 4 {
		t.Errorf("bad requests refused: %d of 4", refused)
	}
	resp := h.post(t, context.Background(), "", initBody, func(r *http.Request) { r.Header.Del("Authorization") })
	resp.Body.Close()
	if !strings.HasPrefix(resp.Header.Get("WWW-Authenticate"), "Bearer") {
		t.Errorf("401 without WWW-Authenticate Bearer: %q", resp.Header.Get("WWW-Authenticate"))
	}

	// The order: a wrong Host comes before the token, the Origin before the
	// token, and the token before the readiness.
	h.down.Store(jobdata.DependencyComfyUI)
	for _, c := range []struct {
		name string
		edit func(r *http.Request)
		want int
	}{
		{"a wrong Host and no token", func(r *http.Request) { r.Host = "evil.example"; r.Header.Del("Authorization") }, http.StatusForbidden},
		{"a foreign Origin and no token", func(r *http.Request) {
			r.Header.Set("Origin", "http://evil.example")
			r.Header.Del("Authorization")
		}, http.StatusForbidden},
		{"no token while horus is not ready", func(r *http.Request) { r.Header.Del("Authorization") }, http.StatusUnauthorized},
	} {
		if code, body := h.status(t, c.edit); code != c.want {
			t.Errorf("%s: %d %s, want %d", c.name, code, body, c.want)
		}
	}
}

// TestHTTPNoToken: without HORUS_API_TOKEN, /mcp refuses each request with
// 401, also a request with a token, and says why.
func TestHTTPNoToken(t *testing.T) {
	h := newHTTPEnv(t, "")
	h.token = rand.Text()
	code, body := h.status(t, nil)
	if code != http.StatusUnauthorized || !strings.Contains(body, "HORUS_API_TOKEN is not set") {
		t.Errorf("a request without HORUS_API_TOKEN on the server: %d %s, want 401 that says HORUS_API_TOKEN is not set", code, body)
	}
	h.token = ""
	if code, body := h.status(t, nil); code != http.StatusUnauthorized {
		t.Errorf("an empty bearer token without HORUS_API_TOKEN on the server: %d %s, want 401", code, body)
	}
}

// bearer is an http.RoundTripper that adds the bearer token.
type bearer struct{ token string }

func (b bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+b.token)
	return http.DefaultTransport.RoundTrip(r)
}

// client connects the Go MCP client over Streamable HTTP with the token.
func (h *httpEnv) client(t *testing.T) (*mcp.ClientSession, error) {
	t.Helper()
	tr := &mcp.StreamableClientTransport{Endpoint: h.url, HTTPClient: &http.Client{Transport: bearer{h.token}}, MaxRetries: -1}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "http-test", Version: "0"}, nil).Connect(context.Background(), tr, nil)
	if err == nil {
		t.Cleanup(func() { _ = cs.Close() })
	}
	return cs, err
}

// TestHTTPSameToolsAndGate: over HTTP, a client sees the 8 tools and the
// envelope of stdio. While a dependency is down, a new session starts, and
// list_workflows answers with ready false. A call of generate_image gets
// NOT_READY with the next step for the dependency (ADR 0053).
func TestHTTPSameToolsAndGate(t *testing.T) {
	h := newHTTPEnv(t, rand.Text())
	cs, err := h.client(t)
	if err != nil {
		t.Fatal(err)
	}
	res, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tool := range res.Tools {
		names = append(names, tool.Name)
	}
	slices.Sort(names)
	if want := []string{"describe_workflow", "edit_image", "generate_image", "generate_music", "generate_speech", "install_workflow", "list_workflows", "uninstall_workflow"}; !slices.Equal(names, want) {
		t.Errorf("tools over HTTP: %v, want %v", names, want)
	}
	if env := envelopeOf(t, callTool(t, cs, "list_workflows", map[string]any{})); env["ok"] != true {
		t.Errorf("list_workflows over HTTP: %v", env)
	}

	h.down.Store(jobdata.DependencyComfyUI)
	env := envelopeOf(t, callTool(t, cs, "list_workflows", map[string]any{}))
	result, _ := env["result"].(map[string]any)
	ready, _ := result["ready"].(map[string]any)
	if env["ok"] != true || ready["ready"] != false || !slices.Contains(ready["down"].([]any), any(jobdata.DependencyComfyUI)) {
		t.Errorf("list_workflows while ComfyUI is down: %v, want ok with ready false and comfyui in down", env)
	}
	env = envelopeOf(t, callTool(t, cs, "generate_image", map[string]any{"workflow": "it-illustration", "subject": "a red cube"}))
	e, _ := env["error"].(map[string]any)
	details, _ := e["details"].(map[string]any)
	if e["code"] != "NOT_READY" || !slices.Contains(details["down"].([]any), any(jobdata.DependencyComfyUI)) ||
		!strings.Contains(fmt.Sprint(e["next_step"]), "horus start-comfyui") {
		t.Errorf("generate_image while ComfyUI is down: %v, want NOT_READY with comfyui in details.down and horus start-comfyui in next_step", env)
	}
	if env := envelopeOf(t, callTool(t, cs, "describe_workflow", map[string]any{"workflow": "it-illustration"})); env["ok"] != true {
		t.Errorf("describe_workflow while ComfyUI is down: %v, want ok", env)
	}
	if code, body := h.status(t, nil); code != http.StatusOK {
		t.Errorf("a new session while ComfyUI is down: %d %s, want 200", code, body)
	}
	if _, err := h.client(t); err != nil {
		t.Errorf("a new session while ComfyUI is down: %v", err)
	}

	h.down.Store("")
	if _, err := h.client(t); err != nil {
		t.Errorf("a new session after ComfyUI is up again: %v", err)
	}
}

// openRaw starts a session with raw requests, and gives its id.
func (h *httpEnv) openRaw(t *testing.T) string {
	t.Helper()
	resp := h.post(t, context.Background(), "", initBody, nil)
	_, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	id := resp.Header.Get(sessionHeader)
	if resp.StatusCode != http.StatusOK || id == "" {
		t.Fatalf("initialize: %d, session id %q", resp.StatusCode, id)
	}
	resp = h.post(t, context.Background(), id, map[string]any{"jsonrpc": "2.0", "method": "notifications/initialized"}, nil)
	resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("notifications/initialized: %d", resp.StatusCode)
	}
	return id
}

// startCall posts generate_image with a progress token, and waits for the
// first progress message on the stream of the POST. Then ctx can end the
// POST.
func (h *httpEnv) startCall(t *testing.T, ctx context.Context, session string) {
	t.Helper()
	call := map[string]any{"jsonrpc": "2.0", "id": 2, "method": "tools/call", "params": map[string]any{
		"name": "generate_image", "arguments": map[string]any{"workflow": "it-illustration", "subject": testSubject},
		"_meta": map[string]any{"progressToken": "tok"}}}
	resp := h.post(t, ctx, session, call, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("tools/call: %d", resp.StatusCode)
	}
	sc := bufio.NewScanner(resp.Body)
	for sc.Scan() {
		if strings.HasPrefix(sc.Text(), "data:") && strings.Contains(sc.Text(), "notifications/progress") {
			return
		}
	}
	t.Fatalf("the stream of the call ended before a progress message: %v", sc.Err())
}

// waitState waits until the one job of the job store is in state.
func (h *httpEnv) waitState(t *testing.T, state jobdata.State, why string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for h.onlyJob(t).State != state {
		if time.Now().After(deadline) {
			t.Fatalf("%s: the job is %s after 5 s, want %s", why, h.onlyJob(t).State, state)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// TestHTTPClientGoneCancelsJob: a client that closes the connection of its
// call while the job waits cancels the job, as the end of a stdio session
// does. No worker runs, so only the cancel moves the job.
func TestHTTPClientGoneCancelsJob(t *testing.T) {
	h := newHTTPEnv(t, rand.Text())
	session := h.openRaw(t)
	ctx, cancel := context.WithCancel(context.Background())
	h.startCall(t, ctx, session)
	if s := h.onlyJob(t).State; s != jobdata.Queued {
		t.Fatalf("the job is %s while its call waits, want queued", s)
	}
	cancel() // the client goes away: it closes the connection of the POST
	h.waitState(t, jobdata.Cancelled, "the client closed the connection of its call")
}

// TestHTTPSessionEndCancelsJob: a client that ends its session (DELETE)
// while a call waits cancels the job.
func TestHTTPSessionEndCancelsJob(t *testing.T) {
	h := newHTTPEnv(t, rand.Text())
	session := h.openRaw(t)
	h.startCall(t, context.Background(), session) // the POST stays open
	req, err := http.NewRequest(http.MethodDelete, h.url, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+h.token)
	req.Header.Set(sessionHeader, session)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("DELETE of the session: %d, want 204", resp.StatusCode)
	}
	h.waitState(t, jobdata.Cancelled, "the client ended its session")
}

// newLANEnv starts /mcp of the LAN listener with the token token and the
// listed hosts hosts. The port of the server is the LAN port.
func newLANEnv(t *testing.T, token string, hosts []string) *httpEnv {
	t.Helper()
	e := newStackEnv(t, jobs.Config{})
	srv := httptest.NewUnstartedServer(nil)
	port := srv.Listener.Addr().(*net.TCPAddr).Port
	srv.Config.Handler = NewHTTP(e.images, noFilesSetup{}, nil, e.opts, HTTPConfig{Token: token, LAN: &LANConfig{Hosts: hosts, Port: port}})
	srv.Start()
	t.Cleanup(func() {
		srv.CloseClientConnections()
		srv.Close()
	})
	return &httpEnv{stackEnv: e, url: srv.URL + "/mcp", host: srv.Listener.Addr().String(), token: token}
}

// TestHTTPLAN: /mcp of the LAN listener accepts only the Host header
// <listed host>:<LAN port> and the origin of the LAN listener, then runs the
// token and the readiness of /mcp, in the order of /mcp. The Host header of
// the main listener is refused. An empty HORUS_API_HOSTS refuses each
// request, and the text names the setting.
func TestHTTPLAN(t *testing.T) {
	h := newLANEnv(t, rand.Text(), []string{"192.168.1.20", "horus-pc.lan"})
	port := strings.Split(h.host, ":")[1]
	listed := func(r *http.Request) { r.Host = "192.168.1.20:" + port }
	with := func(edits ...func(r *http.Request)) func(r *http.Request) {
		return func(r *http.Request) {
			listed(r)
			for _, e := range edits {
				e(r)
			}
		}
	}
	noToken := func(r *http.Request) { r.Header.Del("Authorization") }
	for _, c := range []struct {
		name string
		edit func(r *http.Request)
		want int
	}{
		{"the right request", listed, http.StatusOK},
		{"the second listed host", func(r *http.Request) { r.Host = "horus-pc.lan:" + port }, http.StatusOK},
		{"the origin of the LAN listener", with(func(r *http.Request) { r.Header.Set("Origin", "http://192.168.1.20:"+port) }), http.StatusOK},
		{"no token", with(noToken), http.StatusUnauthorized},
		{"a wrong token", with(func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+rand.Text()) }), http.StatusUnauthorized},
		{"a host that is not listed", func(r *http.Request) { r.Host = "evil.example:" + port }, http.StatusForbidden},
		{"the Host of the main listener", func(r *http.Request) { r.Host = "127.0.0.1:" + port }, http.StatusForbidden},
		{"a listed host with another port", func(r *http.Request) { r.Host = "192.168.1.20:8190" }, http.StatusForbidden},
		{"a foreign Origin", with(func(r *http.Request) { r.Header.Set("Origin", "http://evil.example") }), http.StatusForbidden},
		{"the origin of the main listener", with(func(r *http.Request) { r.Header.Set("Origin", "http://127.0.0.1:"+port) }), http.StatusForbidden},
	} {
		if code, body := h.status(t, c.edit); code != c.want {
			t.Errorf("%s: %d %s, want %d", c.name, code, body, c.want)
		}
	}

	// The order: the Host before the token, the Origin before the token, and
	// the token before a session starts (a session starts also while horus is
	// not ready).
	h.down.Store(jobdata.DependencyComfyUI)
	for _, c := range []struct {
		name string
		edit func(r *http.Request)
		want int
	}{
		{"a host that is not listed and no token", func(r *http.Request) { r.Host = "evil.example:" + port; noToken(r) }, http.StatusForbidden},
		{"a foreign Origin and no token", with(noToken, func(r *http.Request) { r.Header.Set("Origin", "http://evil.example") }), http.StatusForbidden},
		{"no token while horus is not ready", with(noToken), http.StatusUnauthorized},
		{"the right request while horus is not ready", listed, http.StatusOK},
	} {
		if code, body := h.status(t, c.edit); code != c.want {
			t.Errorf("%s: %d %s, want %d", c.name, code, body, c.want)
		}
	}

	empty := newLANEnv(t, rand.Text(), nil)
	ePort := strings.Split(empty.host, ":")[1]
	for _, host := range []string{"192.168.1.20:" + ePort, "127.0.0.1:" + ePort, ":" + ePort} {
		code, body := empty.status(t, func(r *http.Request) { r.Host = host })
		if code != http.StatusForbidden || !strings.Contains(body, "HORUS_API_HOSTS is empty") {
			t.Errorf("an empty HORUS_API_HOSTS, Host %q: %d %s, want 403 that names HORUS_API_HOSTS", host, code, body)
		}
	}
}
