// The MCP client of the tool commands (horus list-workflows,
// describe-workflow, generate-image, generate-speech; ADR 0056).
package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os/exec"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hieplam/horus/internal/cli"
	"github.com/hieplam/horus/internal/mcpserver"
	"github.com/hieplam/horus/internal/settings"
	"github.com/hieplam/horus/internal/version"
)

// toolClient is the cli.CallTool of the tool commands: it calls one tool of
// the horus MCP server of the route of c, as an MCP client, and gives the
// JSON text of the tool result. So a command prints what the tool gives to
// an agent, and a change of a tool needs no change of a command.
func toolClient(ctx context.Context, c cli.ToolCall) ([]byte, error) {
	switch {
	case c.Container != "":
		docker, err := exec.LookPath("docker")
		if err != nil {
			return nil, errors.New("the docker command was not found")
		}
		return callOver(ctx, c, serverCommand(c, docker, "exec", "-i", c.Container, "horus", "mcp"), false)
	case c.URL != "":
		tr := &mcp.StreamableClientTransport{Endpoint: c.URL, HTTPClient: &http.Client{Transport: bearer(settings.APIToken())},
			MaxRetries: -1, DisableStandaloneSSE: true}
		return callOver(ctx, c, tr, true)
	}
	server, done, err := localTools(ctx)
	if err != nil {
		return nil, err
	}
	defer done()
	st, ct := mcp.NewInMemoryTransports()
	ss, err := server.Connect(ctx, st, nil)
	if err != nil {
		return nil, err
	}
	defer ss.Close()
	return callOver(ctx, c, ct, false)
}

// serverCommand is the transport of an MCP server that is a program: its
// standard error, the log of the server, goes to c.ErrOut.
func serverCommand(c cli.ToolCall, program string, args ...string) *mcp.CommandTransport {
	cmd := exec.Command(program, args...)
	cmd.Stderr = c.ErrOut
	return &mcp.CommandTransport{Command: cmd}
}

// callOver connects a client over tr, calls the tool and closes the session.
// The client has no roots, so the server asks it for none. The log of a
// server in this process or in a container has each progress message, and it
// goes to c.ErrOut. A server over HTTP gives no log, so with progress the
// client writes each progress message there.
func callOver(ctx context.Context, c cli.ToolCall, tr mcp.Transport, progress bool) ([]byte, error) {
	opts := &mcp.ClientOptions{Capabilities: &mcp.ClientCapabilities{}}
	if progress {
		opts.ProgressNotificationHandler = func(_ context.Context, r *mcp.ProgressNotificationClientRequest) {
			fmt.Fprintln(c.ErrOut, r.Params.Message)
		}
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "horus-command", Title: c.Command, Version: version.Version}, opts).Connect(ctx, tr, nil)
	if err != nil {
		return nil, err
	}
	defer cs.Close()
	p := &mcp.CallToolParams{Name: c.Tool, Arguments: c.Args}
	p.SetProgressToken(c.Tool)
	res, err := cs.CallTool(ctx, p)
	if err != nil {
		return nil, err
	}
	for _, part := range res.Content {
		if text, ok := part.(*mcp.TextContent); ok {
			return []byte(text.Text), nil
		}
	}
	return nil, errors.New("the result of the tool has no text")
}

// localTools gives the horus MCP server of this process, as horus mcp serves
// it: the direct path, or the job queue of the stack when HORUS_DATABASE_URL
// is set. done ends the speech worker, or closes the database pool.
func localTools(ctx context.Context) (*mcp.Server, func(), error) {
	if settings.DatabaseURL() == "" {
		speech := newSpeech(ctx)
		return mcpserver.New(newImages(""), newSetup(cli.SetupPlace{}, seams{}), speech), func() { _ = speech.Close() }, nil
	}
	opts, done, err := stackMCP(ctx)
	if err != nil {
		return nil, nil, err
	}
	return mcpserver.NewWith(stackImages(), stackSetup(), stackSpeech(), opts), done, nil
}

// bearer adds the token of HORUS_API_TOKEN to each request of the client of
// /mcp. The token is in no URL, no command line and no log.
type bearer string

func (b bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+string(b))
	return http.DefaultTransport.RoundTrip(r)
}
