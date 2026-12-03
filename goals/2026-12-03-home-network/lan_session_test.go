//go:build goal

package goal

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// TestLanSession is the oracle of the row lan-session: an agent on another
// device uses horus at the LAN address of the PC, with the same tools and
// the same results as on the PC. The suite opens one session on the main
// listener of the real stack (127.0.0.1) and one at the LAN address, sends
// tools/list, list_workflows and describe_workflow of it-illustration to
// both, and compares the answers. The answers of the main listener must be
// real answers first: the 6 tools, and ok results that name it-illustration.
func TestLanSession(t *testing.T) {
	needReady(t)
	token := stackToken(t)
	mainURL := "http://127.0.0.1:" + portOf(t, "HORUS_API_PORT", "8190") + "/mcp"
	lanURL := "http://" + lanAddress(t) + ":" + portOf(t, "HORUS_API_LAN_PORT", "8191") + "/mcp"
	main, err := openSession(mainURL, token)
	if err != nil {
		t.Fatalf("the main listener at 127.0.0.1: %v", err)
	}
	defer main.close()
	lan, err := openSession(lanURL, token)
	if err != nil {
		t.Fatalf("the LAN listener at the LAN address of the PC gives no session: %v. The .env of the stack needs HORUS_API_LAN_BIND=0.0.0.0 and HORUS_API_HOSTS (docs/setup.md#serve-the-home-network)", err)
	}
	defer lan.close()

	requests := []struct {
		name   string
		method string
		params map[string]any
		real   func(raw json.RawMessage) string // "" when the answer of the main listener is a real answer
	}{
		{"tools/list", "tools/list", map[string]any{}, sixTools},
		{"list_workflows", "tools/call", map[string]any{"name": "list_workflows", "arguments": map[string]any{}}, okNaming("it-illustration")},
		{"describe_workflow of it-illustration", "tools/call", map[string]any{"name": "describe_workflow",
			"arguments": map[string]any{"workflow": "it-illustration"}}, okNaming("it-illustration")},
	}
	equal := 0
	for _, r := range requests {
		onMain, err := main.request(r.method, r.params)
		if err != nil {
			t.Errorf("%s on the main listener: %v", r.name, err)
			continue
		}
		if why := r.real(onMain); why != "" {
			t.Errorf("%s on the main listener is not a real answer: %s", r.name, why)
			continue
		}
		onLAN, err := lan.request(r.method, r.params)
		if err != nil {
			t.Errorf("%s at the LAN address: %v", r.name, err)
			continue
		}
		a, b := sortedJSON(t, onMain), sortedJSON(t, onLAN)
		if !bytes.Equal(a, b) {
			at := 0
			for at < min(len(a), len(b)) && a[at] == b[at] {
				at++
			}
			t.Errorf("%s: the answers are not equal: %d bytes on the main listener, %d bytes at the LAN address, the first difference at byte %d", r.name, len(a), len(b), at)
			continue
		}
		equal++
		t.Logf("%s: the answers of both listeners are equal (%d bytes)", r.name, len(a))
	}
	t.Logf("answers that are equal at the LAN address: %d of %d", equal, len(requests))
}

// sortedJSON gives raw as JSON with the keys of each object in order.
func sortedJSON(t *testing.T, raw json.RawMessage) []byte {
	t.Helper()
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		t.Fatalf("the answer is not JSON: %v", err)
	}
	out, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// sixTools checks that a result of tools/list has the 6 tools of horus.
func sixTools(raw json.RawMessage) string {
	var res struct {
		Tools []struct {
			Name string `json:"name"`
		} `json:"tools"`
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		return err.Error()
	}
	var names []string
	for _, tool := range res.Tools {
		names = append(names, tool.Name)
	}
	for _, want := range []string{"list_workflows", "describe_workflow", "generate_image", "generate_speech", "install_workflow", "uninstall_workflow"} {
		if !slices.Contains(names, want) {
			return "no tool " + want + " in " + strings.Join(names, ", ")
		}
	}
	return ""
}

// okNaming checks that a tool result has the envelope ok=true, and names
// name in its structured content.
func okNaming(name string) func(raw json.RawMessage) string {
	return func(raw json.RawMessage) string {
		var res struct {
			IsError           bool            `json:"isError"`
			StructuredContent json.RawMessage `json:"structuredContent"`
		}
		if err := json.Unmarshal(raw, &res); err != nil {
			return err.Error()
		}
		var env struct {
			OK bool `json:"ok"`
		}
		if res.IsError || json.Unmarshal(res.StructuredContent, &env) != nil || !env.OK {
			return "the envelope is not ok=true"
		}
		if !strings.Contains(string(res.StructuredContent), `"`+name+`"`) {
			return "the result does not name " + name
		}
		return ""
	}
}
