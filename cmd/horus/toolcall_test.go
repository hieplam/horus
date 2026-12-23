// Tests of the tool commands through the wiring: the command, the MCP client
// and the horus MCP server with the fake speech worker.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hieplam/horus/internal/cli"
	"github.com/hieplam/horus/internal/mcpserver"
	"github.com/hieplam/horus/internal/settings"
)

// commandEnvelope reads the one JSON document of the standard output of a
// tool command.
func commandEnvelope(t *testing.T, out string) map[string]any {
	t.Helper()
	var env map[string]any
	if err := json.Unmarshal([]byte(out), &env); err != nil || strings.Count(out, "\n") != 1 {
		t.Fatalf("the standard output is not one JSON document on one line: %v: %q", err, out)
	}
	return env
}

// TestGenerateSpeechCommand: horus generate-speech with a text file makes
// the audio file that the tool generate_speech makes, prints its envelope
// and exits 0. A voice that does not exist prints ok false with
// INVALID_ARGUMENT and exits 1. horus describe-workflow prints the voices.
func TestGenerateSpeechCommand(t *testing.T) {
	speechEnv(t, "")
	text := filepath.Join(t.TempDir(), "text.txt")
	if err := os.WriteFile(text, []byte("Xin chào các bạn.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	var out, errOut bytes.Buffer
	code := cli.GenerateSpeech(ctx, []string{"-workflow", "stand-in-speech", "-voice", "beta", "-text-file", text}, strings.NewReader(""), &out, &errOut, toolClient)
	env := commandEnvelope(t, out.String())
	r, _ := env["result"].(map[string]any)
	if code != 0 || env["ok"] != true || r["voice"] != "beta" || r["transcript"] != "Xin chào các bạn." {
		t.Fatalf("exit %d, envelope %v\n%s", code, env, errOut.String())
	}
	path, _ := r["path"].(string)
	if data, err := os.ReadFile(path); err != nil || len(data) < 4 || string(data[:4]) != "RIFF" {
		t.Fatalf("the audio file %q: %v", path, err)
	}
	if !strings.HasPrefix(out.String(), `{"ok":true,"result":{"workflow":"stand-in-speech","voice":"beta","path":`) {
		t.Errorf("the standard output does not have the key order of the tool: %s", out.String())
	}

	out.Reset()
	code = cli.GenerateSpeech(ctx, []string{"-workflow", "stand-in-speech", "-voice", "nobody", "-text-file", text}, strings.NewReader(""), &out, &errOut, toolClient)
	env = commandEnvelope(t, out.String())
	e, _ := env["error"].(map[string]any)
	if code != 1 || env["ok"] != false || e["code"] != "INVALID_ARGUMENT" || e["action_by"] != "caller" || e["next_step"] == "" {
		t.Fatalf("a voice that does not exist: exit %d, envelope %v", code, env)
	}

	out.Reset()
	code = cli.DescribeWorkflow(ctx, []string{"stand-in-speech"}, &out, &errOut, toolClient)
	env = commandEnvelope(t, out.String())
	r, _ = env["result"].(map[string]any)
	if voices, _ := r["voices"].([]any); code != 0 || r["kind"] != "speech" || len(voices) == 0 {
		t.Fatalf("describe-workflow: exit %d, envelope %v", code, env)
	}

	out.Reset()
	code = cli.ListWorkflows(ctx, nil, &out, &errOut, toolClient)
	env = commandEnvelope(t, out.String())
	r, _ = env["result"].(map[string]any)
	if flows, _ := r["workflows"].([]any); code != 0 || len(flows) != 1 {
		t.Fatalf("list-workflows: exit %d, envelope %v", code, env)
	}
}

// TestToolCallOverAServerProgram: the client of -docker talks to a program
// that serves MCP over its standard input and output. The test runs the
// program horus mcp itself in the place of docker exec. The log of the
// server goes to the error output of the command, and never to its result.
func TestToolCallOverAServerProgram(t *testing.T) {
	speechEnv(t, "")
	exe := filepath.Join(t.TempDir(), "horus-test"+exeSuffix())
	if out, err := exec.Command("go", "build", "-o", exe, ".").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	var errOut bytes.Buffer
	c := cli.ToolCall{Command: "horus generate-speech", Tool: "generate_speech", ErrOut: &errOut,
		Args: map[string]any{"workflow": "stand-in-speech", "text": "Xin chào."}}
	got, err := callOver(context.Background(), c, serverCommand(c, exe, "mcp"), false)
	if err != nil {
		t.Fatalf("%v\n%s", err, errOut.String())
	}
	var env map[string]any
	if err := json.Unmarshal(got, &env); err != nil || env["ok"] != true {
		t.Fatalf("envelope %s: %v", got, err)
	}
	if !strings.Contains(errOut.String(), "call generate_speech") {
		t.Errorf("the error output has no log line of the server: %q", errOut.String())
	}

	// A program that is no MCP server: an error, and no envelope.
	if got, err := callOver(context.Background(), c, serverCommand(c, exe, "version"), false); err == nil {
		t.Fatalf("a program that serves no MCP gave %s, want an error", got)
	}
}

// TestToolCallOverHTTP: the client of -http sends the token of
// HORUS_API_TOKEN as a bearer token to /mcp, and gives the envelope of the
// tool. A server that refuses the token gives an error, and the command
// prints the envelope NOT_READY with exit code 1.
func TestToolCallOverHTTP(t *testing.T) {
	speechEnv(t, "")
	server := mcpserver.New(nil, newSetup(cli.SetupPlace{}, seams{}), nil)
	sdk := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, nil)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer the-token" {
			http.Error(w, "no token", http.StatusUnauthorized)
			return
		}
		sdk.ServeHTTP(w, r)
	}))
	defer srv.Close()
	run := func(token string) (int, map[string]any) {
		t.Setenv("HORUS_API_TOKEN", token)
		settings.Reset()
		var out, errOut bytes.Buffer
		code := cli.DescribeWorkflow(context.Background(), []string{"stand-in-speech", "-http", "-url", srv.URL + "/mcp"}, &out, &errOut, toolClient)
		return code, commandEnvelope(t, out.String())
	}
	code, env := run("the-token")
	if r, _ := env["result"].(map[string]any); code != 0 || env["ok"] != true || r["name"] != "stand-in-speech" {
		t.Fatalf("with the token: exit %d, envelope %v", code, env)
	}
	code, env = run("another-token")
	if e, _ := env["error"].(map[string]any); code != 1 || e["code"] != "NOT_READY" || strings.Contains(fmt.Sprint(env), "another-token") {
		t.Fatalf("with a wrong token: exit %d, envelope %v", code, env)
	}
}

// TestListWorkflowsWhenComfyUIAnswersWithAnError: horus list-workflows with a
// ComfyUI that answers GET /system_stats with HTTP 500 prints
// BACKEND_UNAVAILABLE with a next_step that says to restart ComfyUI, and
// exits 1. It does not print INTERNAL: a broken ComfyUI is no bug in horus.
func TestListWorkflowsWhenComfyUIAnswersWithAnError(t *testing.T) {
	speechEnv(t, "")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
	}))
	defer srv.Close()
	t.Setenv("HORUS_COMFYUI_URL", srv.URL)
	settings.Reset()
	var out, errOut bytes.Buffer
	code := cli.ListWorkflows(context.Background(), nil, &out, &errOut, toolClient)
	env := commandEnvelope(t, out.String())
	e, _ := env["error"].(map[string]any)
	details, _ := e["details"].(map[string]any)
	next, _ := e["next_step"].(string)
	// source: the owner, 2026-12-23: the error tells the user to restart ComfyUI, in the way of BACKEND_UNAVAILABLE.
	if code != 1 || env["ok"] != false || e["code"] != "BACKEND_UNAVAILABLE" || e["action_by"] != "human" || e["retryable"] != true ||
		!strings.Contains(next, "restart ComfyUI") || details["http_status"] != float64(500) {
		t.Fatalf("exit %d, envelope %s\n%s", code, out.String(), errOut.String())
	}
}
