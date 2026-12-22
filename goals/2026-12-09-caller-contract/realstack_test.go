//go:build goal

// The parts of the oracles that reach the real stack horus of the PC from the
// outside (the spec, "Ratified goal"): its settings in the container
// horus-api, its readiness, the LAN address of the PC, a minimal MCP client
// over Streamable HTTP, and a minimal MCP client over the stdio of docker exec
// -i horus-api horus mcp, with the standard library only. The suites of
// docs/specs/2026-12-04-speech-in-the-stack.md and docs/specs/2026-12-03-home-network.md
// have the same code: a suite is its own package, so it copies code and
// imports no other suite.
//
// The bearer token is HORUS_API_TOKEN of the container horus-api. The suite
// reads it with docker exec, and never prints it. The output of the suite
// never has the LAN address either, so that it can go into a pull request.
package goal

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// apiContainer is the container horus-api of the real stack horus, and
// dbContainer is its container horus-db.
const (
	apiContainer = "horus-api"
	dbContainer  = "horus-db"
)

// suiteDir is the repo root: go test runs the suite in goals/<spec stem>.
var suiteDir = filepath.Join("..", "..")

// runProgram runs name with args in the folder dir and the environment env
// (nil: the environment of the test). It gives the exit code and the output.
// A program that does not start ends the test.
func runProgram(t *testing.T, dir string, env []string, name string, args ...string) (int, string) {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir, cmd.Env = dir, env
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exit.ExitCode(), out.String()
	}
	if err != nil {
		t.Fatalf("%s did not start: %v", name, err)
	}
	return 0, out.String()
}

// stackSetting gives the value of the setting name in the container
// horus-api, or "" when the container has no such setting. It never logs
// the value.
func stackSetting(t *testing.T, name string) string {
	t.Helper()
	code, out := runProgram(t, suiteDir, nil, "docker", "exec", apiContainer, "printenv", name)
	switch {
	case code == 0:
		return strings.TrimSpace(out)
	case code == 1 && out == "":
		return ""
	}
	t.Fatalf("docker exec %s printenv %s: exit code %d: %s. Start Docker Desktop and the real stack: docker compose up -d --wait in the repo root (docs/setup.md#run-horus-as-a-stack)",
		apiContainer, name, code, strings.TrimSpace(out))
	return ""
}

// stackToken gives HORUS_API_TOKEN of the real stack.
func stackToken(t *testing.T) string {
	t.Helper()
	token := stackSetting(t, "HORUS_API_TOKEN")
	if token == "" {
		t.Fatal("the real stack has no HORUS_API_TOKEN: write one into the .env of the stack (docs/setup.md#run-horus-as-a-stack), then run docker compose up -d --wait")
	}
	return token
}

// portOf gives the port setting name of the real stack, or def.
func portOf(t *testing.T, name, def string) string {
	t.Helper()
	if p := stackSetting(t, name); p != "" {
		return p
	}
	return def
}

// mainURL gives the URL of /mcp of the main listener of the real stack.
func mainURL(t *testing.T) string {
	t.Helper()
	return "http://127.0.0.1:" + portOf(t, "HORUS_API_PORT", "8190") + "/mcp"
}

// lanAddress gives the LAN address of the PC: HORUS_TEST_LAN_ADDR when it is
// set, else the address of the default route. A UDP "connection" to an
// address of TEST-NET-1 (RFC 5737) sends no packet: the system only picks the
// source address of the route.
func lanAddress(t *testing.T) string {
	t.Helper()
	addr := strings.TrimSpace(os.Getenv("HORUS_TEST_LAN_ADDR"))
	if addr == "" {
		c, err := net.Dial("udp4", "192.0.2.1:9")
		if err != nil {
			t.Fatalf("the PC has no default route, so the suite has no LAN address: set HORUS_TEST_LAN_ADDR. %v", err)
		}
		addr = c.LocalAddr().(*net.UDPAddr).IP.String()
		c.Close()
	}
	ip := net.ParseIP(addr)
	if ip == nil || ip.To4() == nil || ip.IsLoopback() || ip.IsUnspecified() {
		t.Fatalf("the LAN address of the PC must be an IPv4 address that is not 127.0.0.1 or 0.0.0.0: set HORUS_TEST_LAN_ADDR")
	}
	return addr
}

// comfyDir is the folder where the suite runs horus start-comfyui and horus
// stop-comfyui: the main checkout of the repo. horus reads the .env of the
// folder where it runs, and a git worktree or a clean clone has no .env,
// because .env is not in git. The main checkout is the parent folder of the
// git common folder. In a clean clone, it is the clone itself: then the
// runner sets HORUS_COMFYUI_DIR (docs/mcp.md#the-home-network-suite). The
// suite never reads the .env: it holds the token.
func comfyDir() string {
	out, err := exec.Command("git", "-C", suiteDir, "rev-parse", "--path-format=absolute", "--git-common-dir").Output()
	if err != nil {
		return suiteDir
	}
	return filepath.Dir(strings.TrimSpace(string(out)))
}

// comfyDirHint is the text that a failure of horus start-comfyui adds.
const comfyDirHint = "The suite runs horus start-comfyui in the main checkout of the repo, which holds the .env. If this is a clean clone with no .env, set HORUS_COMFYUI_DIR to the install folder of ComfyUI for the run (docs/mcp.md#the-home-network-suite)."

// comfyStarted tells if the suite started the ComfyUI on port 8188. Then
// TestMain stops it at the end.
var (
	comfyMu      sync.Mutex
	comfyStarted bool
)

// needReady makes sure that the real stack is ready: docker exec horus-api
// horus ready exits 0. Each tool call of the stack goes through the gate of
// the readiness, which also checks ComfyUI. When only ComfyUI is down, it
// starts ComfyUI with horus start-comfyui (the spec, "Ratified goal") and
// waits until the stack is ready. Another dependency that is down ends the
// test.
func needReady(t *testing.T) {
	t.Helper()
	comfyMu.Lock()
	defer comfyMu.Unlock()
	ready := func() (int, string) {
		return runProgram(t, suiteDir, nil, "docker", "exec", apiContainer, "horus", "ready")
	}
	code, out := ready()
	if code == 0 {
		return
	}
	if strings.Count(out, "FAIL ") != 1 || !strings.Contains(out, "FAIL comfyui:") || comfyStarted {
		t.Fatalf("the real stack is not ready, and the suite starts only ComfyUI:\n%s", out)
	}
	t.Log("ComfyUI does not answer: the suite starts it with horus start-comfyui, and stops it at the end")
	if code, out := runProgram(t, comfyDir(), nil, "horus", "start-comfyui"); code != 0 {
		t.Fatalf("horus start-comfyui: exit code %d\n%s\n%s", code, out, comfyDirHint)
	}
	comfyStarted = true
	deadline := time.Now().Add(3 * time.Minute)
	for {
		if code, out = ready(); code == 0 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("the real stack is not ready 3 minutes after horus start-comfyui:\n%s", out)
		}
		time.Sleep(2 * time.Second)
	}
}

// TestMain stops the ComfyUI that the suite started, after the last row.
func TestMain(m *testing.M) {
	code := m.Run()
	if comfyStarted {
		cmd := exec.Command("horus", "stop-comfyui")
		cmd.Dir = comfyDir()
		out, err := cmd.CombinedOutput()
		fmt.Printf("horus stop-comfyui (the suite started ComfyUI): %s %v\n", strings.TrimSpace(string(out)), err)
	}
	os.Exit(code)
}

// mcpClient is one MCP session: over HTTP (mcpSession) or over stdio
// (stdioSession). callTool calls the tool name with args, waits until ctx
// ends, and gives the result of tools/call as raw JSON.
type mcpClient interface {
	callTool(ctx context.Context, name string, args map[string]any) (json.RawMessage, error)
}

// mcpSession is one MCP session over Streamable HTTP at the URL url.
type mcpSession struct {
	url, token, id string
	next           int
}

// mcpPost makes a POST of one JSON-RPC message to url, with the headers of
// Streamable HTTP, the bearer token and the session id.
func mcpPost(url, token, session string, msg any) (*http.Request, error) {
	body, err := json.Marshal(msg)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if session != "" {
		req.Header.Set("Mcp-Session-Id", session)
	}
	return req, nil
}

// initialize is the JSON-RPC request initialize.
func initialize() map[string]any {
	return map[string]any{"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": map[string]any{"protocolVersion": "2025-06-18",
		"capabilities": map[string]any{}, "clientInfo": map[string]any{"name": "goal-suite-caller-contract", "version": "0"}}}
}

// rpcResult reads the result of the request id from a response: one JSON
// object, or a stream of Server-Sent Events whose data lines are JSON-RPC
// messages.
func rpcResult(resp *http.Response, id int) (json.RawMessage, error) {
	type message struct {
		ID     *int            `json:"id"`
		Result json.RawMessage `json:"result"`
		Error  json.RawMessage `json:"error"`
	}
	pick := func(m message) (json.RawMessage, bool, error) {
		if m.ID == nil || *m.ID != id {
			return nil, false, nil
		}
		if len(m.Error) > 0 {
			return nil, true, fmt.Errorf("JSON-RPC error %s", m.Error)
		}
		return m.Result, true, nil
	}
	if strings.HasPrefix(resp.Header.Get("Content-Type"), "application/json") {
		var m message
		if err := json.NewDecoder(resp.Body).Decode(&m); err != nil {
			return nil, err
		}
		if r, ok, err := pick(m); ok {
			return r, err
		}
		return nil, errors.New("the JSON answer has another id")
	}
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 1<<20), 16<<20)
	for sc.Scan() {
		data, ok := strings.CutPrefix(sc.Text(), "data:")
		if !ok {
			continue
		}
		var m message
		if json.Unmarshal([]byte(strings.TrimSpace(data)), &m) != nil {
			continue
		}
		if r, ok, err := pick(m); ok {
			return r, err
		}
	}
	return nil, fmt.Errorf("the stream ended with no answer to request %d: %v", id, withoutAddress(sc.Err()))
}

// openSession starts a session at url: initialize, then
// notifications/initialized.
func openSession(url, token string) (*mcpSession, error) {
	client := &http.Client{Timeout: 30 * time.Second}
	req, err := mcpPost(url, token, "", initialize())
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("no HTTP answer: %w", withoutAddress(err))
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("initialize: HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}
	if _, err := rpcResult(resp, 1); err != nil {
		return nil, fmt.Errorf("initialize: %w", err)
	}
	s := &mcpSession{url: url, token: token, id: resp.Header.Get("Mcp-Session-Id"), next: 1}
	if s.id == "" {
		return nil, errors.New("initialize: no Mcp-Session-Id header")
	}
	req, err = mcpPost(url, token, s.id, map[string]any{"jsonrpc": "2.0", "method": "notifications/initialized"})
	if err != nil {
		return nil, err
	}
	resp2, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("notifications/initialized: no HTTP answer: %w", withoutAddress(err))
	}
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusAccepted {
		return nil, fmt.Errorf("notifications/initialized: HTTP %d, want 202", resp2.StatusCode)
	}
	return s, nil
}

// callTool calls the tool name with args, with a progress token, and gives
// the result of the call. It waits until ctx ends.
func (s *mcpSession) callTool(ctx context.Context, name string, args map[string]any) (json.RawMessage, error) {
	s.next++
	params := map[string]any{"name": name, "arguments": args, "_meta": map[string]any{"progressToken": name}}
	req, err := mcpPost(s.url, s.token, s.id, map[string]any{"jsonrpc": "2.0", "id": s.next, "method": "tools/call", "params": params})
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req.WithContext(ctx))
	if err != nil {
		return nil, fmt.Errorf("tools/call %s: no HTTP answer: %w", name, withoutAddress(err))
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("tools/call %s: HTTP %d: %s", name, resp.StatusCode, strings.TrimSpace(string(b)))
	}
	return rpcResult(resp, s.next)
}

// close ends the session (DELETE).
func (s *mcpSession) close() {
	req, err := http.NewRequest(http.MethodDelete, s.url, nil)
	if err != nil {
		return
	}
	req.Header.Set("Authorization", "Bearer "+s.token)
	req.Header.Set("Mcp-Session-Id", s.id)
	if resp, err := (&http.Client{Timeout: 10 * time.Second}).Do(req); err == nil {
		resp.Body.Close()
	}
}

// withoutAddress gives the cause of a network error without the address. A
// *url.Error has the URL of the request, and a *net.OpError has the address
// of the remote host (and of the local host), so that the text of the raw
// error would put the LAN address into the output of the suite. The result
// keeps the operation and the system error ("dial: connection refused",
// "dial: i/o timeout"). Each place of the suite that prints the error of a
// request goes through this function.
func withoutAddress(err error) error {
	var u *url.Error
	if errors.As(err, &u) {
		err = fmt.Errorf("%s: %w", u.Op, u.Err)
	}
	var o *net.OpError
	if errors.As(err, &o) {
		return fmt.Errorf("%s: %w", o.Op, o.Err)
	}
	return err
}

// stdioSession is one MCP session over the stdio of docker exec -i horus-api
// horus mcp: newline-delimited JSON-RPC. Only one request of a session waits
// at a time.
type stdioSession struct {
	cmd    *exec.Cmd
	in     io.WriteCloser
	lines  chan string
	stderr *lockedBuffer
	exited chan struct{}
	exit   int
	id     int
}

// lockedBuffer is the error output of the process.
type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

// openStdio starts docker exec -i horus-api horus mcp and sends initialize,
// then notifications/initialized.
func openStdio() (*stdioSession, error) {
	s := &stdioSession{lines: make(chan string, 64), stderr: &lockedBuffer{}, exited: make(chan struct{})}
	s.cmd = exec.Command("docker", "exec", "-i", apiContainer, "horus", "mcp")
	s.cmd.Stderr = s.stderr
	in, err := s.cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	// exec copies stdout into pw, and Wait returns after the last byte, so
	// the reader below gets each line before the pipe closes.
	pr, pw := io.Pipe()
	s.cmd.Stdout = pw
	if err := s.cmd.Start(); err != nil {
		return nil, err
	}
	s.in = in
	go func() {
		sc := bufio.NewScanner(pr)
		sc.Buffer(make([]byte, 1<<20), 16<<20)
		for sc.Scan() {
			s.lines <- sc.Text()
		}
		close(s.lines)
	}()
	go func() {
		err := s.cmd.Wait()
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			s.exit = exit.ExitCode()
		}
		_ = pw.Close()
		close(s.exited)
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if _, err := s.request(ctx, "initialize", initialize()["params"]); err != nil {
		s.close()
		return nil, err
	}
	if err := s.send(map[string]any{"jsonrpc": "2.0", "method": "notifications/initialized"}); err != nil {
		s.close()
		return nil, err
	}
	return s, nil
}

func (s *stdioSession) send(msg any) error {
	b, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	_, err = s.in.Write(append(b, '\n'))
	return err
}

// ended is the error when the process ended before the answer.
func (s *stdioSession) ended() error {
	<-s.exited
	return fmt.Errorf("docker exec -i %s horus mcp ended: exit code %d: %s", apiContainer, s.exit, strings.TrimSpace(s.stderr.String()))
}

// request sends one request and waits for its answer until ctx ends.
func (s *stdioSession) request(ctx context.Context, method string, params any) (json.RawMessage, error) {
	s.id++
	id := s.id
	if err := s.send(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params}); err != nil {
		return nil, s.ended()
	}
	for {
		select {
		case line, ok := <-s.lines:
			if !ok {
				return nil, s.ended()
			}
			var m struct {
				ID     *int            `json:"id"`
				Result json.RawMessage `json:"result"`
				Error  json.RawMessage `json:"error"`
			}
			if json.Unmarshal([]byte(line), &m) != nil || m.ID == nil || *m.ID != id {
				continue // a notification, or a line that is not the answer
			}
			if len(m.Error) > 0 {
				return nil, fmt.Errorf("%s: JSON-RPC error %s", method, m.Error)
			}
			return m.Result, nil
		case <-ctx.Done():
			return nil, fmt.Errorf("%s: no answer: %w", method, ctx.Err())
		}
	}
}

// callTool calls the tool name with args, with a progress token.
func (s *stdioSession) callTool(ctx context.Context, name string, args map[string]any) (json.RawMessage, error) {
	return s.request(ctx, "tools/call", map[string]any{"name": name, "arguments": args, "_meta": map[string]any{"progressToken": name}})
}

// close ends the process: stdin closes, and horus mcp exits.
func (s *stdioSession) close() {
	go func() {
		for range s.lines { // read the rest, so that the copy of stdout ends
		}
	}()
	_ = s.in.Close()
	select {
	case <-s.exited:
	case <-time.After(5 * time.Second):
		_ = s.cmd.Process.Kill()
		<-s.exited
	}
}
