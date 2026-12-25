package main

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hieplam/horus/internal/mcpserver"
)

// TestEachToolRefusesInTheEnvelope: for each tool of the server, an argument
// that the tool does not have, a missing required argument, a value of a
// wrong type and an idempotency_key over its length give the envelope with
// INVALID_ARGUMENT, and ComfyUI gets no job (ADR 0067).
func TestEachToolRefusesInTheEnvelope(t *testing.T) {
	f := imageEnv(t)
	cs := connect(t, mcpserver.New(newImages(""), nil, nil), nil)
	list, err := cs.ListTools(context.Background(), &mcp.ListToolsParams{})
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Tools) < 7 {
		t.Fatalf("the server has %d tools, want 7 or more", len(list.Tools))
	}
	refused := func(tool, what string, args map[string]any, field string) {
		t.Helper()
		res := callTool(t, cs, tool, args)
		env := envelopeOf(t, res)
		e, _ := env["error"].(map[string]any)
		details, _ := e["details"].(map[string]any)
		named := details["field"] == field
		problems, _ := details["problems"].([]any)
		for _, p := range problems {
			if m, _ := p.(map[string]any); m["field"] == field {
				named = true
			}
		}
		if !res.IsError || env["ok"] != false || e["code"] != "INVALID_ARGUMENT" || e["action_by"] != "caller" || e["next_step"] == "" || !named {
			t.Errorf("%s with %s:\n got  %v\n want INVALID_ARGUMENT in the envelope, with the field %s", tool, what, env, field)
		}
	}
	for _, tool := range list.Tools {
		var schema struct {
			Properties map[string]json.RawMessage `json:"properties"`
			Required   []string                   `json:"required"`
		}
		raw, _ := json.Marshal(tool.InputSchema)
		if err := json.Unmarshal(raw, &schema); err != nil {
			t.Fatalf("%s: inputSchema: %v", tool.Name, err)
		}
		refused(tool.Name, "an argument that the tool does not have", map[string]any{"no_such_argument": 1}, "no_such_argument")
		if len(schema.Required) > 0 {
			refused(tool.Name, "no arguments", map[string]any{}, schema.Required[0])
		}
		// An object is a wrong type for each argument of a tool but regions.
		for name := range schema.Properties {
			if name != "regions" {
				refused(tool.Name, "an object as "+name, map[string]any{name: map[string]any{"a": 1}}, name)
			}
		}
		if _, ok := schema.Properties["idempotency_key"]; ok {
			refused(tool.Name, "an idempotency_key of 201 characters", map[string]any{"idempotency_key": strings.Repeat("k", 201)}, "idempotency_key")
		}
	}
	if n := len(f.Jobs()); n != 0 {
		t.Errorf("ComfyUI got %d jobs, want 0", n)
	}
}
